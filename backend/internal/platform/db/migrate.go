package db

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/viettechno/vietedu/backend/migrations"
)

// ErrMigration reports a statement of a migration that PostgreSQL refused.
var ErrMigration = errors.New("PostgreSQL refused the migration")

// MigrateUp applies every pending migration as the schema owner. A database
// that is already ahead is left as it is, so that an older release still starts
// after a rollback.
func MigrateUp(url string) error {
	return runMigrate(url, func(m *migrate.Migrate) error {
		newest, err := newestMigration()
		if err != nil {
			return err
		}

		current, dirty, err := m.Version()
		if err == nil && !dirty && current > newest {
			slog.Warn("database is newer than this release", "database_version", current, "release_version", newest)

			return nil
		}

		if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
			return err
		}

		return m.Up()
	})
}

func newestMigration() (uint, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return 0, err
	}

	var newest uint

	for _, entry := range entries {
		migration, err := source.Parse(entry.Name())
		if err != nil {
			return 0, fmt.Errorf("%s: %w", entry.Name(), err)
		}

		newest = max(newest, migration.Version)
	}

	return newest, nil
}

// MigrateDown rolls every migration back and so deletes all data. Tests only.
func MigrateDown(url string) error { return runMigrate(url, (*migrate.Migrate).Down) }

func runMigrate(url string, run func(*migrate.Migrate) error) (err error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse migration database URL: %w", err)
	}

	files, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	conn := stdlib.OpenDB(*cfg)

	driver, err := pgxmigrate.WithInstance(conn, &pgxmigrate.Config{})
	if err != nil {
		return errors.Join(fmt.Errorf("connect for migrations: %w", err), conn.Close())
	}

	m, err := migrate.NewWithInstance("iofs", files, "pgx5", driver)
	if err != nil {
		return errors.Join(fmt.Errorf("prepare migrations: %w", err), conn.Close())
	}

	defer func() {
		sourceErr, dbErr := m.Close()
		err = errors.Join(err, sourceErr, dbErr)
	}()

	if err := run(m); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", withoutData(err))
	}

	return nil
}

// withoutData drops what golang-migrate and PostgreSQL add to an error besides
// the message: the SQL and the offending row, which can hold personal data.
func withoutData(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		var migrateErr database.Error
		if !errors.As(err, &migrateErr) {
			return err
		}

		if pgErr, ok = errors.AsType[*pgconn.PgError](migrateErr.OrigErr); !ok {
			return migrateErr.OrigErr
		}
	}

	return fmt.Errorf("%w: SQLSTATE %s, table %q, constraint %q",
		ErrMigration, pgErr.Code, pgErr.TableName, pgErr.ConstraintName)
}
