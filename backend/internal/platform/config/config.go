// Package config reads the server's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

// ErrPublicURL reports a PUBLIC_URL that links and cookies cannot be built on.
var ErrPublicURL = errors.New("PUBLIC_URL must look like https://app.example.vn, without a path")

// ErrMissing reports a required variable that is not set.
var ErrMissing = errors.New("missing environment variable")

// Config is everything the server needs to start.
type Config struct {
	HTTPAddr string
	LogLevel slog.Level

	// DatabaseURL is the application's connection. Its login must be a member of
	// vietedu_app, so that row-level security applies.
	DatabaseURL string

	// RunMigrations applies pending migrations on startup.
	RunMigrations bool
	// MigrationDatabaseURL is the schema owner's connection.
	MigrationDatabaseURL string
	// AppDBUser and AppDBPassword, when set, are the login that is created or
	// updated right after the migrations.
	AppDBUser     string
	AppDBPassword string

	// PublicURL is the address people open, used in links and to decide whether
	// cookies are HTTPS-only. It has no trailing slash.
	PublicURL string

	// SMTPAddr (host:port) is empty while there is no email provider: the server
	// then sends no email.
	SMTPAddr     string
	SMTPUsername string
	SMTPPassword string
	MailFrom     string
}

// Load reads the configuration through getenv (os.Getenv in production).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:             getenv("HTTP_ADDR"),
		DatabaseURL:          getenv("DATABASE_URL"),
		MigrationDatabaseURL: getenv("MIGRATION_DATABASE_URL"),
		AppDBUser:            getenv("APP_DB_USER"),
		AppDBPassword:        getenv("APP_DB_PASSWORD"),
		PublicURL:            strings.TrimSuffix(getenv("PUBLIC_URL"), "/"),
		SMTPAddr:             getenv("SMTP_ADDR"),
		SMTPUsername:         getenv("SMTP_USERNAME"),
		SMTPPassword:         getenv("SMTP_PASSWORD"),
		MailFrom:             getenv("MAIL_FROM"),
	}

	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}

	if value := getenv("LOG_LEVEL"); value != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(value)); err != nil {
			return Config{}, fmt.Errorf("LOG_LEVEL: %w", err)
		}
	}

	if value := getenv("RUN_MIGRATIONS"); value != "" {
		run, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("RUN_MIGRATIONS: %w", err)
		}

		cfg.RunMigrations = run
	}

	return cfg, cfg.check()
}

func (cfg Config) check() error {
	for _, required := range []struct {
		name    string
		missing bool
	}{
		{"DATABASE_URL", cfg.DatabaseURL == ""},
		{"MIGRATION_DATABASE_URL", cfg.RunMigrations && cfg.MigrationDatabaseURL == ""},
		{"APP_DB_PASSWORD", cfg.AppDBUser != "" && cfg.AppDBPassword == ""},
		{"PUBLIC_URL", cfg.PublicURL == ""},
		{"MAIL_FROM", cfg.SMTPAddr != "" && cfg.MailFrom == ""},
	} {
		if required.missing {
			return fmt.Errorf("%w: %s", ErrMissing, required.name)
		}
	}

	public, err := url.Parse(cfg.PublicURL)
	if err != nil || (public.Scheme != "https" && public.Scheme != "http") || public.Host == "" ||
		cfg.PublicURL != public.Scheme+"://"+public.Host {
		return ErrPublicURL
	}

	return nil
}
