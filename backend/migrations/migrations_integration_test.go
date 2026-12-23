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

// Rolling migration 4 back and forth must work with consents already recorded.
func TestConsentsSurviveARollback(t *testing.T) {
	t.Parallel()

	pg := pgtest.StartMigrated(t)
	conn := pg.Owner(t)
	run := func(sql string) {
		t.Helper()

		_, err := conn.Exec(t.Context(), sql)
		require.NoError(t, err)
	}
	script := func(name string) string {
		t.Helper()

		text, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)

		return string(text)
	}

	pg.Psql(t, consentRollbackSeed)
	run(`SET ROLE plain_owner`)
	run(script("000004_students.down.sql"))
	run(script("000004_students.up.sql"))
	run(`RESET ROLE`)

	var name, relation string

	require.NoError(t, conn.QueryRow(t.Context(), `SELECT guardian_name, relation FROM learning.consent_records`).
		Scan(&name, &relation))
	assert.Equal(t, "Hoa MOTHER", name+" "+relation)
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

	global := []string{"identity.auth_sessions", "identity.email_tokens", "identity.role_permissions", "identity.users", "ops.permissions"}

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
