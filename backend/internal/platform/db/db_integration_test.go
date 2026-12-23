//go:build integration

package db_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
)

func countOrgs(ctx context.Context, count *int) func(pgx.Tx) error {
	return func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM identity.organizations`).Scan(count)
	}
}

func TestTransactionScope(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	pg := pgtest.StartMigrated(t)
	owner := pg.Owner(t)
	app := pg.App(t)

	user, stranger := uuid.New(), uuid.New()
	orgs := []uuid.UUID{uuid.New(), uuid.New()}

	_, err := owner.Exec(ctx, `INSERT INTO identity.users (id, email, display_name) VALUES ($1, 'a@example.test', 'A')`, user)
	require.NoError(t, err)

	for _, org := range orgs {
		_, err = owner.Exec(ctx, `INSERT INTO identity.organizations (id, kind, name) VALUES ($1, 'CENTER', 'T')`, org)
		require.NoError(t, err)
		_, err = owner.Exec(ctx,
			`INSERT INTO identity.memberships (organization_id, user_id, role) VALUES ($1, $2, 'OWNER')`, org, user)
		require.NoError(t, err)
	}

	var count int

	require.NoError(t, app.InUser(ctx, user, countOrgs(ctx, &count)))
	assert.Equal(t, 2, count, "a user sees every organization they belong to")

	require.NoError(t, app.InOrg(ctx, orgs[0], stranger, countOrgs(ctx, &count)))
	assert.Equal(t, 1, count, "an organization's transaction sees only itself")

	require.NoError(t, app.InUser(ctx, stranger, countOrgs(ctx, &count)))
	assert.Zero(t, count, "the previous scope does not leak through the pool")

	require.ErrorIs(t, app.InOrg(ctx, uuid.Nil, user, countOrgs(ctx, &count)), db.ErrNoScope)
	require.ErrorIs(t, app.InUser(ctx, uuid.Nil, countOrgs(ctx, &count)), db.ErrNoScope)
}

func TestFailedTransactionRollsBack(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	app := pgtest.StartMigrated(t).App(t)
	org, user := uuid.New(), uuid.New()

	err := app.InOrg(ctx, org, user, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO identity.organizations (id, kind, name) VALUES ($1, 'CENTER', 'T')`, org); err != nil {
			return err
		}

		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)

	var count int

	require.NoError(t, app.InOrg(ctx, org, user, countOrgs(ctx, &count)))
	assert.Zero(t, count)
}
