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

// ErrMailProvider reports a MAIL_PROVIDER the server does not know.
var ErrMailProvider = errors.New("MAIL_PROVIDER must be smtp, mailjet or empty")

// The values of MAIL_PROVIDER.
const (
	MailSMTP    = "smtp"
	MailMailjet = "mailjet"
)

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

	// MailProvider is MailSMTP (Mailpit on a developer's machine), MailMailjet
	// (real delivery), or empty: the server then sends no email.
	MailProvider     string
	MailFromAddress  string
	MailFromName     string
	SMTPHost         string
	SMTPPort         string
	SMTPUsername     string
	SMTPPassword     string
	MailjetAPIKey    string
	MailjetSecretKey string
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
		MailProvider:         getenv("MAIL_PROVIDER"),
		MailFromAddress:      getenv("MAIL_FROM_ADDRESS"),
		MailFromName:         getenv("MAIL_FROM_NAME"),
		SMTPHost:             getenv("SMTP_HOST"),
		SMTPPort:             getenv("SMTP_PORT"),
		SMTPUsername:         getenv("SMTP_USERNAME"),
		SMTPPassword:         getenv("SMTP_PASSWORD"),
		MailjetAPIKey:        getenv("MAILJET_API_KEY"),
		MailjetSecretKey:     getenv("MAILJET_SECRET_KEY"),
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

// setting is a required variable and whether it is missing.
type setting struct {
	name    string
	missing bool
}

func (cfg Config) check() error {
	mail, err := cfg.mailSettings()
	if err != nil {
		return err
	}

	for _, required := range append([]setting{
		{"DATABASE_URL", cfg.DatabaseURL == ""},
		{"MIGRATION_DATABASE_URL", cfg.RunMigrations && cfg.MigrationDatabaseURL == ""},
		{"APP_DB_PASSWORD", cfg.AppDBUser != "" && cfg.AppDBPassword == ""},
		{"PUBLIC_URL", cfg.PublicURL == ""},
	}, mail...) {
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

func (cfg Config) mailSettings() ([]setting, error) {
	from := setting{"MAIL_FROM_ADDRESS", cfg.MailFromAddress == ""}

	switch cfg.MailProvider {
	case "":
		return nil, nil
	case MailSMTP:
		return []setting{from, {"SMTP_HOST", cfg.SMTPHost == ""}, {"SMTP_PORT", cfg.SMTPPort == ""}}, nil
	case MailMailjet:
		return []setting{
			from,
			{"MAILJET_API_KEY", cfg.MailjetAPIKey == ""},
			{"MAILJET_SECRET_KEY", cfg.MailjetSecretKey == ""},
		}, nil
	default:
		return nil, ErrMailProvider
	}
}
