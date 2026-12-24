// Command server runs the VietEdu backend.
//
//	server           serve the API (applies migrations first when RUN_MIGRATIONS=true)
//	server migrate   apply migrations, then exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/notify"
	"github.com/viettechno/vietedu/backend/internal/platform/config"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	readHeaderTimeout = 5 * time.Second
	requestTimeout    = 30 * time.Second
	idleTimeout       = 2 * time.Minute
	// docker-compose.yml waits longer than these two together.
	shutdownTimeout = requestTimeout + 5*time.Second
	tasksTimeout    = 15 * time.Second
)

var errUsage = errors.New("usage: server [migrate]")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])

	stop()

	if err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	migrateOnly := len(args) == 1 && args[0] == "migrate"
	if len(args) > 0 && !migrateOnly {
		return errUsage
	}

	cfg, err := config.Load(func(key string) string {
		if key == "RUN_MIGRATIONS" && migrateOnly {
			return "true"
		}

		return os.Getenv(key)
	})
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	if cfg.RunMigrations {
		if err := migrate(ctx, cfg); err != nil {
			return err
		}

		logger.InfoContext(ctx, "migrations applied")
	}

	if migrateOnly {
		return nil
	}

	return serve(ctx, cfg, logger)
}

func migrate(ctx context.Context, cfg config.Config) error {
	if err := db.MigrateUp(cfg.MigrationDatabaseURL); err != nil {
		return err
	}

	if cfg.AppDBUser == "" {
		return nil
	}

	return db.EnsureAppLogin(ctx, cfg.MigrationDatabaseURL, cfg.AppDBUser, cfg.AppDBPassword)
}

func mailer(ctx context.Context, cfg config.Config, logger *slog.Logger) notify.Mailer {
	from := mail.Address{Name: cfg.MailFromName, Address: cfg.MailFromAddress}

	switch cfg.MailProvider {
	case config.MailSMTP:
		return notify.SMTP{
			Addr:     net.JoinHostPort(cfg.SMTPHost, cfg.SMTPPort),
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: from,
		}
	case config.MailMailjet:
		return notify.Mailjet{APIKey: cfg.MailjetAPIKey, SecretKey: cfg.MailjetSecretKey, From: from}
	default:
		logger.WarnContext(ctx, "MAIL_PROVIDER is not set: no email will be sent, and passwords cannot be reset")

		return nil
	}
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	accounts, err := identity.New(ctx, identity.Options{
		DB: database, Logger: logger, Mailer: mailer(ctx, cfg, logger), PublicURL: cfg.PublicURL,
	})
	if err != nil {
		return err
	}
	// Runs before the database closes: emails of the last requests still need it.
	defer func() {
		waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tasksTimeout)
		defer cancel()

		if !accounts.Wait(waitCtx) {
			logger.WarnContext(waitCtx, "stopped before every email was sent")
		}
	}()

	money := finance.New(finance.Options{DB: database, Logger: logger, Accounts: accounts})
	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts, Billing: money})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.New(logger, database, accounts.Register, classes.Register, money.Register),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       requestTimeout,
		WriteTimeout:      requestTimeout,
		IdleTimeout:       idleTimeout,
	}

	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	logger.InfoContext(ctx, "listening", "addr", cfg.HTTPAddr)

	select {
	case err := <-failed:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	// The signal already cancelled ctx; requests in flight get their own deadline.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}
