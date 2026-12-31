// Command server runs the VietEdu backend.
//
//	server           serve the API (applies migrations first when RUN_MIGRATIONS=true)
//	server migrate   apply migrations, then exit
//	server ops       serve VietClass's internal admin site, with a login of its own
//	server create-admin EMAIL NAME
//	                 make someone an administrator of that site, and print the link
//	                 to set up their account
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
	"github.com/viettechno/vietedu/backend/internal/ops"
	"github.com/viettechno/vietedu/backend/internal/platform/config"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

const (
	readHeaderTimeout = 5 * time.Second
	requestTimeout    = 30 * time.Second
	idleTimeout       = 2 * time.Minute
	// docker-compose.yml waits longer than these two together.
	shutdownTimeout = requestTimeout + 5*time.Second
	tasksTimeout    = 15 * time.Second
)

const (
	commandServe       = ""
	commandMigrate     = "migrate"
	commandOps         = "ops"
	commandCreateAdmin = "create-admin"
)

var errUsage = errors.New("usage: server [migrate | ops | create-admin EMAIL NAME]")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])

	stop()

	if err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func readCommand(args []string) (string, error) {
	switch {
	case len(args) == 0:
		return commandServe, nil
	case len(args) == 1 && (args[0] == commandMigrate || args[0] == commandOps),
		len(args) == 3 && args[0] == commandCreateAdmin:
		return args[0], nil
	default:
		return "", errUsage
	}
}

func run(ctx context.Context, args []string) error {
	command, err := readCommand(args)
	if err != nil {
		return err
	}

	cfg, err := config.Load(func(key string) string {
		if key == "RUN_MIGRATIONS" && command == commandMigrate {
			return "true"
		}

		return os.Getenv(key)
	})
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	switch command {
	case commandOps:
		return serveOps(ctx, cfg, logger)
	case commandCreateAdmin:
		return createAdmin(ctx, cfg, args[1], args[2])
	}

	if cfg.RunMigrations {
		if err := migrate(ctx, cfg); err != nil {
			return err
		}

		logger.InfoContext(ctx, "migrations applied")
	}

	if command == commandMigrate {
		return nil
	}

	return serve(ctx, cfg, logger)
}

func createAdmin(ctx context.Context, cfg config.Config, email, name string) error {
	if err := cfg.Require("MIGRATION_DATABASE_URL", "OPS_URL"); err != nil {
		return err
	}

	link, err := ops.CreateAdmin(ctx, cfg.MigrationDatabaseURL, cfg.OpsURL, email, name)
	if err != nil {
		return err
	}

	// Not through the log: the link is a secret, and logs are kept.
	_, err = fmt.Fprintf(os.Stdout, "Link thiết lập tài khoản, dùng một lần trong 3 ngày:\n%s\n", link)

	return err
}

func migrate(ctx context.Context, cfg config.Config) error {
	if err := db.MigrateUp(cfg.MigrationDatabaseURL); err != nil {
		return err
	}

	if cfg.AppDBUser != "" {
		if err := db.EnsureAppLogin(ctx, cfg.MigrationDatabaseURL, cfg.AppDBUser, cfg.AppDBPassword); err != nil {
			return err
		}
	}

	if cfg.OpsDBUser == "" {
		return nil
	}

	return db.EnsureOpsLogin(ctx, cfg.MigrationDatabaseURL, cfg.OpsDBUser, cfg.OpsDBPassword)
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

	rules := subscription.NewRules(nil)

	accounts, err := identity.New(ctx, identity.Options{
		DB: database, Logger: logger, Mailer: mailer(ctx, cfg, logger), Plans: rules, PublicURL: cfg.PublicURL,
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
	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts, Billing: money, Plans: rules})
	plans := subscription.New(subscription.Options{DB: database, Logger: logger, Accounts: accounts, Rules: rules})

	return listen(ctx, cfg, logger,
		httpapi.New(logger, database, accounts.Register, classes.Register, money.Register, plans.Register))
}

// serveOps runs the internal admin site. It is a process of its own, so that the
// server that everyone can reach holds no way into the staff's tables.
func serveOps(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := cfg.Require("STAFF_TOTP_KEY"); err != nil {
		return err
	}

	database, err := db.OpenOps(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	service, err := ops.New(ctx, ops.Options{
		DB: database, Logger: logger, Finance: finance.New(finance.Options{DB: database, Logger: logger}),
		PublicURL: cfg.PublicURL, TOTPKey: cfg.StaffTOTPKey,
	})
	if err != nil {
		return err
	}

	return listen(ctx, cfg, logger, httpapi.New(logger, database, service.Register))
}

// listen serves handler until ctx ends, then lets requests in flight finish.
func listen(ctx context.Context, cfg config.Config, logger *slog.Logger, handler http.Handler) error {
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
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
