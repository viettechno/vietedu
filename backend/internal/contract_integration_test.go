//go:build integration

package internal_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/ops"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

type contract struct {
	Paths      map[string]map[string]any
	Components struct {
		Schemas map[string]struct{ Enum []string }
	}
}

func readContract(t *testing.T, path string) contract {
	t.Helper()

	text, err := os.ReadFile(path) //nolint:gosec // G304: the tests name the files.
	require.NoError(t, err)

	var found contract

	require.NoError(t, yaml.Unmarshal(text, &found))

	return found
}

// served checks that mux has every operation under /v1 of the contract.
func (c contract) served(t *testing.T, mux *http.ServeMux) {
	t.Helper()

	parameter := regexp.MustCompile(`\{\w+\}`)

	for path, operations := range c.Paths {
		if !strings.HasPrefix(path, "/v1/") {
			continue
		}

		for method := range operations {
			if method == "parameters" {
				continue
			}

			want := strings.ToUpper(method) + " " + path
			_, pattern := mux.Handler(httptest.NewRequestWithContext(t.Context(), strings.ToUpper(method),
				parameter.ReplaceAllString(path, uuid.NewString()), nil))
			assert.Equal(t, want, pattern)
		}
	}
}

func (c contract) sameValues(t *testing.T, schema string, database *pgx.Conn, sql string) {
	t.Helper()

	rows, err := database.Query(t.Context(), sql)
	require.NoError(t, err)

	stored, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.ElementsMatch(t, c.Components.Schemas[schema].Enum, stored)
}

// The web app's types come from api/openapi.yaml, and those of VietClass's admin
// site from api/ops.yaml, so the servers and the database must agree with them.
func TestContract(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	accounts, err := identity.New(t.Context(), identity.Options{Logger: logger})
	require.NoError(t, err)

	money := finance.New(finance.Options{Logger: logger, Accounts: accounts})
	centers := http.NewServeMux()
	accounts.Register(centers)
	money.Register(centers)
	learning.New(learning.Options{Logger: logger, Accounts: accounts}).Register(centers)
	subscription.New(subscription.Options{Logger: logger, Accounts: accounts}).Register(centers)

	staff, err := ops.New(t.Context(), ops.Options{Logger: logger, Finance: money, TOTPKey: make([]byte, 32)})
	require.NoError(t, err)

	internal := http.NewServeMux()
	staff.Register(internal)

	database := pgtest.StartMigrated(t).Owner(t)

	app := readContract(t, "../../api/openapi.yaml")
	app.served(t, centers)
	app.sameValues(t, "Permission", database, `SELECT DISTINCT permission FROM identity.role_permissions`)
	app.sameValues(t, "PlanFeature", database, `SELECT code FROM subscription.features`)

	site := readContract(t, "../../api/ops.yaml")
	site.served(t, internal)
	site.sameValues(t, "Permission", database, `SELECT code FROM ops.permissions`)
}
