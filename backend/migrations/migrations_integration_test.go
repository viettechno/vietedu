//go:build integration

package migrations_test

import (
	_ "embed"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/migrations"
)

//go:embed testdata/schema_checks.sql
var schemaChecks []byte

//go:embed testdata/consent_rollback_seed.sql
var consentRollbackSeed []byte

//go:embed testdata/parents_rollback_seed.sql
var parentsRollbackSeed []byte

//go:embed testdata/staff_rollback_seed.sql
var staffRollbackSeed []byte

//go:embed testdata/plans_rollback_seed.sql
var plansRollbackSeed []byte

//go:embed testdata/erase_rollback_seed.sql
var eraseRollbackSeed []byte

//go:embed testdata/internal_staff_checks.sql
var internalStaffChecks []byte

// The PRD cases the database itself guarantees: ORG-01, PAR-02, PKG-01 to
// PKG-04, PAY-05, PAY-07, the append-only ledgers, and for VietClass staff ADM-01,
// ADM-03, ADM-05 and ADM-06.
func TestSchemaChecks(t *testing.T) {
	t.Parallel()

	pg := pgtest.StartMigrated(t)
	pg.Psql(t, schemaChecks)
	pg.Psql(t, internalStaffChecks)
}

func TestMigrationsAreReversible(t *testing.T) {
	t.Parallel()

	pg := pgtest.StartMigrated(t)
	require.NoError(t, db.MigrateUp(pg.OwnerURL()), "nothing pending is not an error")
	require.NoError(t, db.MigrateDown(pg.OwnerURL()))
	require.NoError(t, db.MigrateUp(pg.OwnerURL()))
}

// rollBackAndForth fills a database with seed, then takes a migration back and
// runs it again as a schema owner that row-level security applies to.
func rollBackAndForth(t *testing.T, seed []byte, migration string) *pgx.Conn {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	conn := pg.Owner(t)

	pg.Psql(t, seed)

	down, err := migrations.FS.ReadFile(migration + ".down.sql")
	require.NoError(t, err)
	up, err := migrations.FS.ReadFile(migration + ".up.sql")
	require.NoError(t, err)

	for _, sql := range []string{`SET ROLE plain_owner`, string(down), string(up), `RESET ROLE`} {
		_, err := conn.Exec(t.Context(), sql)
		require.NoError(t, err)
	}

	return conn
}

// Rolling migration 4 back and forth must work with consents already recorded.
func TestConsentsSurviveARollback(t *testing.T) {
	t.Parallel()

	conn := rollBackAndForth(t, consentRollbackSeed, "000004_students")

	var name, relation string

	require.NoError(t, conn.QueryRow(t.Context(), `SELECT guardian_name, relation FROM learning.consent_records`).
		Scan(&name, &relation))
	assert.Equal(t, "Hoa MOTHER", name+" "+relation)
}

// Rolling migration 9 back withdraws the links that wait, which siblings may
// share, and keeps the access that parents have.
func TestParentsSurviveARollback(t *testing.T) {
	t.Parallel()

	conn := rollBackAndForth(t, parentsRollbackSeed, "000009_parents")

	rows, err := conn.Query(t.Context(),
		`SELECT access_status || CASE WHEN access_revoked_at IS NULL THEN '' ELSE ' at' END FROM learning.guardian_links ORDER BY id`)
	require.NoError(t, err)

	access, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t, []string{"NONE", "REVOKED at", "ACTIVE"}, access)
}

// Rolling migration 11 back keeps the staff who have a password. The others have
// nothing to sign in with, but what they did stays in the log.
func TestStaffSurviveARollback(t *testing.T) {
	t.Parallel()

	conn := rollBackAndForth(t, staffRollbackSeed, "000011_staff_accounts")

	rows, err := conn.Query(t.Context(), `SELECT email || ' ' || (password_hash = 'x') FROM ops.staff_users ORDER BY email`)
	require.NoError(t, err)

	staff, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t, []string{"cho@example.test false", "da@example.test true"}, staff)
}

// Organizations that exist when migration 14 runs get three months each, though
// their owner has only one trial.
func TestPlansForExistingOrganizations(t *testing.T) {
	t.Parallel()

	conn := rollBackAndForth(t, plansRollbackSeed, "000014_plans")

	rows, err := conn.Query(t.Context(), `
		SELECT o.name || ' ' || p.kind || ' ' || (p.ends_at > now() + interval '89 days')
		FROM identity.organizations o JOIN subscription.periods p ON p.organization_id = o.id ORDER BY o.id`)
	require.NoError(t, err)

	periods, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t, []string{"Dau TRIAL true", "Sau GRANT true", "Khong chu GRANT true"}, periods)
}

// Rolling migration 17 back leaves erased students archived, and drops their
// consents, which no longer tell who answered.
func TestErasedStudentsSurviveARollback(t *testing.T) {
	t.Parallel()

	conn := rollBackAndForth(t, eraseRollbackSeed, "000017_erase_students")

	var (
		archived int
		consents string
	)

	require.NoError(t, conn.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM learning.students WHERE archived_at IS NOT NULL),
			(SELECT string_agg(guardian_name, ' ') FROM learning.consent_records)`).Scan(&archived, &consents))
	assert.Equal(t, 1, archived)
	assert.Equal(t, "Hoa", consents)
}

// A policy open to every role would also apply to vietedu_ops, which could then
// read an organization by setting app.org_id instead of opening a support access.
func TestEveryPolicyNamesItsRole(t *testing.T) {
	t.Parallel()

	conn := pgtest.StartMigrated(t).Owner(t)
	rows, err := conn.Query(t.Context(),
		`SELECT schemaname || '.' || tablename || ': ' || policyname FROM pg_policies WHERE 'public' = ANY (roles)`)
	require.NoError(t, err)

	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Empty(t, open)
}

// A new table must be isolated by organization, or be listed here on purpose.
func TestEveryTableHasRowLevelSecurity(t *testing.T) {
	t.Parallel()

	global := []string{
		"identity.auth_sessions", "identity.email_tokens", "identity.role_permissions", "identity.users", "ops.permissions",
		"subscription.features", "subscription.plan_features", "subscription.plans",
	}

	conn := pgtest.StartMigrated(t).Owner(t)
	rows, err := conn.Query(t.Context(), `
		SELECT n.nspname || '.' || c.relname
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND n.nspname NOT LIKE 'pg\_%'
		  AND n.nspname NOT IN ('information_schema', 'public')
		  AND NOT (c.relrowsecurity
		           -- The owner's SECURITY DEFINER functions read ops past its policies.
		           AND (c.relforcerowsecurity OR n.nspname = 'ops')
		           AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid))
		ORDER BY 1`)
	require.NoError(t, err)

	unprotected, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t, global, unprotected)
}
