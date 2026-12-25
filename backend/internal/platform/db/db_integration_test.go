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
		_, err = owner.Exec(ctx, `
			WITH branch AS (
				INSERT INTO identity.branches (organization_id, name) VALUES ($1, 'B') RETURNING id
			), student AS (
				INSERT INTO learning.students (organization_id, home_branch_id, code, full_name)
				SELECT $1, id, 'HS1', 'S' FROM branch RETURNING id
			), guardian AS (
				INSERT INTO learning.guardians (organization_id, full_name, phone) VALUES ($1, 'G', '09') RETURNING id
			)
			INSERT INTO learning.guardian_links
				(organization_id, student_id, guardian_id, relation, user_id, access_status)
			SELECT $1, student.id, guardian.id, 'parent', $2, 'ACTIVE' FROM student, guardian`, org, user)
		require.NoError(t, err)
	}

	var count int

	require.NoError(t, app.InUser(ctx, user, countOrgs(ctx, &count)))
	assert.Equal(t, 2, count, "a user sees every organization they belong to")

	// The same member, whose own rows in the other organization must stay hidden too.
	require.NoError(t, app.InOrg(ctx, orgs[0], user, func(tx pgx.Tx) error {
		for _, table := range []string{"identity.organizations", "identity.memberships", "learning.guardian_links"} {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil {
				return err
			}

			assert.Equal(t, 1, count, "an organization's transaction sees only its own %s", table)
		}

		return nil
	}))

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

// Production's schema owner need not be a superuser.
func TestEnsureAppLogin(t *testing.T) {
	t.Parallel()

	const password = `p'ass$$`

	ctx := t.Context()
	pg := pgtest.Start(t)
	_, err := pg.Owner(t).Exec(ctx, `
		CREATE ROLE deployer LOGIN CREATEROLE PASSWORD 'deployer';
		CREATE ROLE too_strong LOGIN BYPASSRLS;
		GRANT CREATE ON DATABASE vietedu_test TO deployer;
		GRANT CREATE ON SCHEMA public TO deployer`)
	require.NoError(t, err)

	deployer := pg.URL("deployer", "deployer")
	require.NoError(t, db.MigrateUp(deployer))
	require.NoError(t, db.EnsureAppLogin(ctx, deployer, "app", "first"))
	require.NoError(t, db.EnsureAppLogin(ctx, deployer, "app", password), "a second start updates the password")

	app, err := db.Open(ctx, pg.URL("app", password))
	require.NoError(t, err)

	defer app.Close()

	require.NoError(t, app.Ping(ctx))

	require.ErrorIs(t, db.EnsureAppLogin(ctx, deployer, "too_strong", "x"), db.ErrUnsafeLogin)
	require.ErrorIs(t, db.EnsureAppLogin(ctx, deployer, "deployer", "x"), db.ErrUnsafeLogin, "the schema owner")
	_, err = pg.Owner(t).Exec(ctx, `CREATE ROLE admin_site LOGIN IN ROLE vietedu_ops`)
	require.NoError(t, err)
	require.ErrorIs(t, db.EnsureAppLogin(ctx, deployer, "admin_site", "x"), db.ErrUnsafeLogin, "the internal admin site")
	require.ErrorIs(t, db.EnsureAppLogin(ctx, deployer, "app", "mật khẩu"), db.ErrPasswordCharacters)
}

// The servers for centers and for VietClass's staff must not swap logins.
func TestLoginsAreApart(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	pg := pgtest.StartMigrated(t)
	require.NoError(t, db.EnsureAppLogin(ctx, pg.OwnerURL(), "app", "x"))
	require.NoError(t, db.EnsureOpsLogin(ctx, pg.OwnerURL(), "ops", "x"))
	require.ErrorIs(t, db.EnsureOpsLogin(ctx, pg.OwnerURL(), "app", "x"), db.ErrUnsafeLogin)
	require.ErrorIs(t, db.EnsureAppLogin(ctx, pg.OwnerURL(), "ops", "x"), db.ErrUnsafeLogin)

	for _, test := range []struct {
		open  func(context.Context, string) (*db.DB, error)
		login string
		safe  bool
	}{
		{db.Open, "app", true},
		{db.Open, "ops", false},
		{db.OpenOps, "ops", true},
		{db.OpenOps, "app", false},
		{db.OpenOps, "postgres", false},
	} {
		password := "x"
		if test.login == "postgres" {
			password = "postgres"
		}

		database, err := test.open(ctx, pg.URL(test.login, password))
		require.NoError(t, err)

		if test.safe {
			require.NoError(t, database.Ping(ctx), test.login)
		} else {
			require.ErrorIs(t, database.Ping(ctx), db.ErrUnsafeLogin, test.login)
		}

		database.Close()
	}
}

// A connection goes back to the pool without the staff it worked for.
func TestStaffScope(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	internal := pgtest.StartMigrated(t).Ops(t)
	staff := uuid.New()

	var current *uuid.UUID

	read := func(tx pgx.Tx) error { return tx.QueryRow(ctx, `SELECT ops.current_staff()`).Scan(&current) }

	require.NoError(t, internal.InStaff(ctx, staff, read))
	assert.Equal(t, &staff, current)
	require.NoError(t, internal.Unscoped(ctx, read))
	assert.Nil(t, current)
	require.ErrorIs(t, internal.InStaff(ctx, uuid.Nil, read), db.ErrNoScope)
}

// The server must not serve requests with a login that skips the isolation.
func TestOpenRefusesUnsafeLogin(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	pg := pgtest.Start(t)
	_, err := pg.Owner(t).Exec(ctx, `
		CREATE ROLE deployer LOGIN CREATEROLE PASSWORD 'x';
		CREATE ROLE deputy LOGIN PASSWORD 'x' IN ROLE deployer;
		GRANT CREATE ON DATABASE vietedu_test TO deployer;
		GRANT CREATE ON SCHEMA public TO deployer`)
	require.NoError(t, err)
	require.NoError(t, db.MigrateUp(pg.URL("deployer", "x")))

	for name, url := range map[string]string{
		"superuser": pg.OwnerURL(), "schema owner": pg.URL("deployer", "x"), "member of the owner": pg.URL("deputy", "x"),
	} {
		database, err := db.Open(ctx, url)
		require.NoError(t, err)
		require.ErrorIs(t, database.Ping(ctx), db.ErrUnsafeLogin, name)
		database.Close()
	}
}

func TestEnsureAppLoginRunsConcurrently(t *testing.T) {
	t.Parallel()

	const servers = 8

	pg := pgtest.StartMigrated(t)
	results := make(chan error, servers)

	for range servers {
		go func() { results <- db.EnsureAppLogin(t.Context(), pg.OwnerURL(), "app", "x") }()
	}

	for range servers {
		assert.NoError(t, <-results)
	}
}

// Rolling the backend back must not need the database rolled back.
func TestMigrateUpAcceptsNewerDatabase(t *testing.T) {
	t.Parallel()

	pg := pgtest.StartMigrated(t)
	owner := pg.Owner(t)

	_, err := owner.Exec(t.Context(), `UPDATE schema_migrations SET version = 999999`)
	require.NoError(t, err)
	require.NoError(t, db.MigrateUp(pg.OwnerURL()))

	_, err = owner.Exec(t.Context(), `UPDATE schema_migrations SET dirty = true`)
	require.NoError(t, err)
	require.Error(t, db.MigrateUp(pg.OwnerURL()), "a half-applied migration needs a person")
}
