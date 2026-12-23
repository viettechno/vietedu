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
)

//go:embed testdata/schema_checks.sql
var schemaChecks []byte

// The PRD cases the database itself guarantees: ORG-01, PAR-02, PKG-01 to
// PKG-04, PAY-05, PAY-07 and the append-only ledgers.
func TestSchemaChecks(t *testing.T) {
	t.Parallel()
	pgtest.StartMigrated(t).Psql(t, schemaChecks)
}

func TestMigrationsAreReversible(t *testing.T) {
	t.Parallel()

	pg := pgtest.StartMigrated(t)
	require.NoError(t, db.MigrateUp(pg.OwnerURL()), "nothing pending is not an error")
	require.NoError(t, db.MigrateDown(pg.OwnerURL()))
	require.NoError(t, db.MigrateUp(pg.OwnerURL()))
}

// A new table must be isolated by organization, or be listed here on purpose.
func TestEveryTableHasRowLevelSecurity(t *testing.T) {
	t.Parallel()

	global := []string{"identity.auth_sessions", "identity.role_permissions", "identity.users"}

	conn := pgtest.StartMigrated(t).Owner(t)
	rows, err := conn.Query(t.Context(), `
		SELECT n.nspname || '.' || c.relname
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND n.nspname NOT LIKE 'pg\_%'
		  AND n.nspname NOT IN ('information_schema', 'public')
		  AND NOT (c.relrowsecurity AND c.relforcerowsecurity
		           AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid))
		ORDER BY 1`)
	require.NoError(t, err)

	unprotected, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t, global, unprotected)
}
