package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/viettechno/vietedu/backend/migrations"
)

// MigrateUp applies every pending migration as the schema owner.
func MigrateUp(url string) error { return runMigrate(url, (*migrate.Migrate).Up) }

// MigrateDown rolls every migration back and so deletes all data. Tests only.
func MigrateDown(url string) error { return runMigrate(url, (*migrate.Migrate).Down) }

func runMigrate(url string, run func(*migrate.Migrate) error) (err error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse migration database URL: %w", err)
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	conn := stdlib.OpenDB(*cfg)

	driver, err := pgxmigrate.WithInstance(conn, &pgxmigrate.Config{})
	if err != nil {
		return errors.Join(fmt.Errorf("connect for migrations: %w", err), conn.Close())
	}

	m, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		return errors.Join(fmt.Errorf("prepare migrations: %w", err), conn.Close())
	}

	defer func() {
		sourceErr, dbErr := m.Close()
		err = errors.Join(err, sourceErr, dbErr)
	}()

	if err := run(m); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}

	return nil
}

// EnsureAppLogin creates the login the application connects as, or updates its
// password, and makes it a member of vietedu_app. ownerURL must be allowed to
// create roles.
func EnsureAppLogin(ctx context.Context, ownerURL, user, password string) error {
	conn, err := pgx.Connect(ctx, ownerURL)
	if err != nil {
		return fmt.Errorf("connect to create the application login: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// DDL takes no parameters: hand the values over as settings and let
		// format() quote them.
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.login', $1, true), set_config('app.login_password', $2, true)`,
			user, password); err != nil {
			return err
		}

		_, err := tx.Exec(ctx, `DO $$
DECLARE
  login text := current_setting('app.login');
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = login) THEN
    EXECUTE format('CREATE ROLE %I', login);
  END IF;
  EXECUTE format('ALTER ROLE %I LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L',
    login, current_setting('app.login_password'));
  EXECUTE format('GRANT vietedu_app TO %I', login);
END $$`)

		return err
	})
	if err != nil {
		return fmt.Errorf("ensure application login: %w", err)
	}

	return nil
}
