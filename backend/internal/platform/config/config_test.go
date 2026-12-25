package config_test

import (
	"encoding/base64"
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

	cfg, err := load(map[string]string{"DATABASE_URL": "postgres://app", "PUBLIC_URL": "https://app.example.test/"})
	require.NoError(t, err)
	assert.Equal(t, config.Config{
		HTTPAddr: ":8080", LogLevel: slog.LevelInfo, DatabaseURL: "postgres://app", PublicURL: "https://app.example.test",
	}, cfg)
}

func TestLoadRejectsIncompleteSettings(t *testing.T) {
	t.Parallel()

	for name, env := range map[string]map[string]string{
		"no database":              {},
		"migrations without owner": {"DATABASE_URL": "x", "RUN_MIGRATIONS": "true"},
		"login without password":   {"DATABASE_URL": "x", "APP_DB_USER": "app"},
		"staff login, no password": {"DATABASE_URL": "x", "OPS_DB_USER": "ops"},
		"no public address":        {"DATABASE_URL": "x"},
		"mail without a sender":    {"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost", "MAIL_PROVIDER": "smtp", "SMTP_HOST": "mail", "SMTP_PORT": "25"},
		"SMTP without a server":    {"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost", "MAIL_PROVIDER": "smtp", "MAIL_FROM_ADDRESS": "a@example.test"},
		"Mailjet without a secret": {"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost", "MAIL_PROVIDER": "mailjet", "MAIL_FROM_ADDRESS": "a@example.test", "MAILJET_API_KEY": "key"},
	} {
		_, err := load(env)
		require.ErrorIs(t, err, config.ErrMissing, name)
	}

	for _, key := range []string{"LOG_LEVEL", "RUN_MIGRATIONS"} {
		_, err := load(map[string]string{"DATABASE_URL": "x", key: "nonsense"})
		require.ErrorContains(t, err, key)
	}

	_, err := load(map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost", "MAIL_PROVIDER": "pigeon"})
	require.ErrorIs(t, err, config.ErrMailProvider)

	for _, address := range []string{"app.example.test", "ftp://app.example.test", "https://app.example.test/app"} {
		_, err := load(map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": address})
		require.ErrorIs(t, err, config.ErrPublicURL, address)
	}

	_, err = load(map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost", "OPS_URL": "admin.example.test"})
	require.ErrorIs(t, err, config.ErrOpsURL)
}

func TestStaffSettings(t *testing.T) {
	t.Parallel()

	env := map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "http://localhost"}
	cfg, err := load(env)
	require.NoError(t, err)
	require.ErrorIs(t, cfg.Require("STAFF_TOTP_KEY"), config.ErrMissing)
	require.ErrorIs(t, cfg.Require("OPS_URL"), config.ErrMissing)

	for _, key := range []string{"not base64!", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		env["STAFF_TOTP_KEY"] = key
		_, err := load(env)
		require.ErrorIs(t, err, config.ErrTOTPKey)
		require.NotContains(t, err.Error(), key)
	}

	env["STAFF_TOTP_KEY"] = base64.StdEncoding.EncodeToString(make([]byte, 32))
	env["OPS_URL"] = "https://admin.example.test/"
	env["MIGRATION_DATABASE_URL"] = "y"
	cfg, err = load(env)
	require.NoError(t, err)
	require.NoError(t, cfg.Require("STAFF_TOTP_KEY", "OPS_URL", "MIGRATION_DATABASE_URL"))
	assert.Equal(t, "https://admin.example.test", cfg.OpsURL)
}
