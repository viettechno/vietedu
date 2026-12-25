// Package pgtest starts a disposable PostgreSQL for integration tests.
package pgtest

import (
	"context"
	"io"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/viettechno/vietedu/backend/internal/platform/db"
)

// Image must be the image in docker-compose.yml; a test compares the two.
const Image = "postgres:19.0"

const (
	owner          = "postgres"
	database       = "vietedu_test"
	appLogin       = "app_test"
	opsLogin       = "ops_test"
	startupTimeout = 2 * time.Minute

	// Characters that would break out of a badly quoted statement.
	appPassword = `it's a "test" $$ password` //nolint:gosec // G101: throwaway container.
)

// Postgres is a running database.
type Postgres struct {
	container testcontainers.Container
	address   string
}

// Start boots an empty PostgreSQL that is removed when the test ends.
func Start(tb testing.TB) *Postgres {
	tb.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Image:        Image,
		ExposedPorts: []string{"5432/tcp"},
		Env:          map[string]string{"POSTGRES_PASSWORD": owner, "POSTGRES_DB": database},
		// The entrypoint starts a temporary server first; the second line is the real one.
		WaitingFor: wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(startupTimeout),
		Started: true,
	})
	if container != nil {
		tb.Cleanup(func() { _ = container.Terminate(context.Background()) })
	}

	if err != nil {
		tb.Fatalf("pgtest: start %s: %v", Image, err)
	}

	address, err := container.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		tb.Fatalf("pgtest: address: %v", err)
	}

	return &Postgres{container: container, address: address}
}

// StartMigrated boots PostgreSQL and applies every migration.
func StartMigrated(tb testing.TB) *Postgres {
	tb.Helper()

	pg := Start(tb)
	if err := db.MigrateUp(pg.OwnerURL()); err != nil {
		tb.Fatalf("pgtest: %v", err)
	}

	return pg
}

// OwnerURL connects as the superuser, which bypasses row-level security.
func (p *Postgres) OwnerURL() string { return p.URL(owner, owner) }

// URL connects as user.
func (p *Postgres) URL(user, password string) string {
	return (&url.URL{
		Scheme: "postgres", User: url.UserPassword(user, password),
		Host: p.address, Path: database, RawQuery: "sslmode=disable",
	}).String()
}

// Owner opens a superuser connection, to seed and inspect past row-level security.
func (p *Postgres) Owner(tb testing.TB) *pgx.Conn {
	tb.Helper()

	conn, err := pgx.Connect(context.Background(), p.OwnerURL())
	if err != nil {
		tb.Fatalf("pgtest: connect: %v", err)
	}

	tb.Cleanup(func() { _ = conn.Close(context.Background()) })

	return conn
}

// App opens the database the way the server does, with row-level security applied.
func (p *Postgres) App(tb testing.TB) *db.DB {
	tb.Helper()

	if err := db.EnsureAppLogin(context.Background(), p.OwnerURL(), appLogin, appPassword); err != nil {
		tb.Fatalf("pgtest: %v", err)
	}

	return opened(tb, db.Open, p.URL(appLogin, appPassword))
}

// Ops opens the database the way VietClass's admin site does.
func (p *Postgres) Ops(tb testing.TB) *db.DB {
	tb.Helper()

	if err := db.EnsureOpsLogin(context.Background(), p.OwnerURL(), opsLogin, appPassword); err != nil {
		tb.Fatalf("pgtest: %v", err)
	}

	return opened(tb, db.OpenOps, p.URL(opsLogin, appPassword))
}

func opened(tb testing.TB, open func(context.Context, string) (*db.DB, error), url string) *db.DB {
	tb.Helper()

	database, err := open(context.Background(), url)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}

	tb.Cleanup(database.Close)

	return database
}

// Psql runs an SQL script with psql as the superuser and fails the test on the
// first error.
func (p *Postgres) Psql(tb testing.TB, script []byte) {
	tb.Helper()

	const path = "/tmp/script.sql"

	ctx := context.Background()
	if err := p.container.CopyToContainer(ctx, script, path, 0o644); err != nil {
		tb.Fatalf("pgtest: copy script: %v", err)
	}

	code, output, err := p.container.Exec(ctx, []string{
		"psql", "-U", owner, "-d", database, "-v", "ON_ERROR_STOP=1", "-At", "-f", path,
	}, exec.Multiplexed())
	if err != nil {
		tb.Fatalf("pgtest: run psql: %v", err)
	}

	text, err := io.ReadAll(output)
	if err != nil {
		tb.Fatalf("pgtest: read psql output: %v", err)
	}

	tb.Logf("psql:\n%s", text)

	if code != 0 {
		tb.Fatalf("pgtest: psql exited with %d", code)
	}
}
