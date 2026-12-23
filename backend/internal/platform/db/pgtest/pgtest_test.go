package pgtest_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
)

func TestImageMatchesCompose(t *testing.T) {
	t.Parallel()

	compose, err := os.ReadFile("../../../../../docker-compose.yml")
	require.NoError(t, err)
	assert.Contains(t, string(compose), "image: "+pgtest.Image+"\n")
}
