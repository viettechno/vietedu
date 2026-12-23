package config_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/config"
)

func load(env map[string]string) (config.Config, error) {
	return config.Load(func(key string) string { return env[key] })
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := load(map[string]string{"DATABASE_URL": "postgres://app"})
	require.NoError(t, err)
	assert.Equal(t, config.Config{HTTPAddr: ":8080", LogLevel: slog.LevelInfo, DatabaseURL: "postgres://app"}, cfg)
}

func TestLoadRejectsIncompleteSettings(t *testing.T) {
	t.Parallel()

	for name, env := range map[string]map[string]string{
		"no database":              {},
		"migrations without owner": {"DATABASE_URL": "x", "RUN_MIGRATIONS": "true"},
		"login without password":   {"DATABASE_URL": "x", "APP_DB_USER": "app"},
	} {
		_, err := load(env)
		require.ErrorIs(t, err, config.ErrMissing, name)
	}

	for _, key := range []string{"LOG_LEVEL", "RUN_MIGRATIONS"} {
		_, err := load(map[string]string{"DATABASE_URL": "x", key: "nonsense"})
		require.ErrorContains(t, err, key)
	}
}
