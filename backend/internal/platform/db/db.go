// Package db opens the PostgreSQL pool and runs transactions scoped to an
// organization, which row-level security relies on.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoScope reports a transaction opened without the organization or user it
// must be limited to.
var ErrNoScope = errors.New("transaction scope is missing")

// DB is the application's connection pool.
type DB struct {
	pool *pgxpool.Pool
}

// Open creates the pool. Connections are made on first use; call Ping to check.
// Every connection fails with ErrUnsafeLogin if url's login escapes row-level
// security.
func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}

	cfg.AfterConnect = refuseUnsafeLogin

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	return &DB{pool: pool}, nil
}

// Close releases every connection.
func (d *DB) Close() { d.pool.Close() }

// Ping checks that the database answers.
func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// InOrg runs fn in one transaction that sees only organization orgID.
// userID is who acts; the database exposes it to policies too.
func (d *DB) InOrg(ctx context.Context, orgID, userID uuid.UUID, fn func(pgx.Tx) error) error {
	if orgID == uuid.Nil || userID == uuid.Nil {
		return ErrNoScope
	}

	return d.inTx(ctx, orgID.String(), userID.String(), fn)
}

// InUser runs fn in one transaction without an organization: it sees only what
// userID may see across organizations, for example the list to choose from.
func (d *DB) InUser(ctx context.Context, userID uuid.UUID, fn func(pgx.Tx) error) error {
	if userID == uuid.Nil {
		return ErrNoScope
	}

	return d.inTx(ctx, "", userID.String(), fn)
}

// Unscoped runs fn in one transaction without an organization or a user, for
// what happens before anyone is known, such as signing in. Row-level security
// leaves it only the system-wide tables.
func (d *DB) Unscoped(ctx context.Context, fn func(pgx.Tx) error) error {
	return d.inTx(ctx, "", "", fn)
}

func (d *DB) inTx(ctx context.Context, orgID, userID string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		// true = local to this transaction, so a pooled connection never carries
		// one organization's scope into the next request.
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.org_id', $1, true), set_config('app.user_id', $2, true)`,
			orgID, userID); err != nil {
			return fmt.Errorf("set transaction scope: %w", err)
		}

		return fn(tx)
	})
}
