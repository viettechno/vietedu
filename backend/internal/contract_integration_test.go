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
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
)

// The web app's types come from api/openapi.yaml, so the server and the
// database must agree with it.
func TestContract(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile("../../api/openapi.yaml")
	require.NoError(t, err)

	var contract struct {
		Paths      map[string]map[string]any
		Components struct {
			Schemas map[string]struct{ Enum []string }
		}
	}

	require.NoError(t, yaml.Unmarshal(text, &contract))

	logger := slog.New(slog.DiscardHandler)
	accounts, err := identity.New(t.Context(), identity.Options{Logger: logger})
	require.NoError(t, err)

	mux := http.NewServeMux()
	accounts.Register(mux)
	finance.New(finance.Options{Logger: logger, Accounts: accounts}).Register(mux)
	learning.New(learning.Options{Logger: logger, Accounts: accounts}).Register(mux)

	parameter := regexp.MustCompile(`\{\w+\}`)

	for path, operations := range contract.Paths {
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

	rows, err := pgtest.StartMigrated(t).Owner(t).Query(t.Context(), `SELECT DISTINCT permission FROM identity.role_permissions`)
	require.NoError(t, err)

	stored, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.ElementsMatch(t, contract.Components.Schemas["Permission"].Enum, stored)
}
