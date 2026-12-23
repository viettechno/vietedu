// Package config reads the server's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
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
}

// Load reads the configuration through getenv (os.Getenv in production).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:             getenv("HTTP_ADDR"),
		DatabaseURL:          getenv("DATABASE_URL"),
		MigrationDatabaseURL: getenv("MIGRATION_DATABASE_URL"),
		AppDBUser:            getenv("APP_DB_USER"),
		AppDBPassword:        getenv("APP_DB_PASSWORD"),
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

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("%w: DATABASE_URL", ErrMissing)
	}

	if cfg.RunMigrations && cfg.MigrationDatabaseURL == "" {
		return Config{}, fmt.Errorf("%w: MIGRATION_DATABASE_URL", ErrMissing)
	}

	if cfg.AppDBUser != "" && cfg.AppDBPassword == "" {
		return Config{}, fmt.Errorf("%w: APP_DB_PASSWORD", ErrMissing)
	}

	return cfg, nil
}
