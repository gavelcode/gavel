package config_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/platform/config"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("GAVEL_DATA_DIR", t.TempDir())
	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, ":8080", cfg.Addr)
	assert.Equal(t, "postgres://localhost:5432/gavel?sslmode=disable", cfg.DatabaseURL)
	assert.False(t, cfg.SecureCookies)
	assert.Equal(t, "gavel_session", cfg.SessionCookie)
	assert.Equal(t, "gav_", cfg.APITokenPrefix)
}

func TestLoadCustomEnvVars(t *testing.T) {
	t.Setenv("GAVEL_DATA_DIR", t.TempDir())
	t.Setenv("GAVEL_ADDR", ":9090")
	t.Setenv("GAVEL_DATABASE_URL", "postgres://custom:5432/db")
	t.Setenv("GAVEL_SESSION_TTL_HOURS", "24")
	t.Setenv("GAVEL_SECURE_COOKIES", "true")

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, ":9090", cfg.Addr)
	assert.Equal(t, "postgres://custom:5432/db", cfg.DatabaseURL)
	assert.True(t, cfg.SecureCookies)
}

func TestLoadFailsWhenDataDirNotCreatable(t *testing.T) {
	t.Setenv("GAVEL_DATA_DIR", "/dev/null/invalid")

	_, err := config.Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create data dir")
}

func TestLoadFailsWhenSarifDirNotCreatable(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVEL_DATA_DIR", tmp)

	require.NoError(t, os.WriteFile(tmp+"/analyses", []byte("block"), 0o644))

	_, err := config.Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create sarif dir")
}

func TestLoadRefusesASettingItCannotReadAndNamesIt(t *testing.T) {
	tests := []struct {
		name, variable, value string
	}{
		{"ttl not a number", "GAVEL_SESSION_TTL_HOURS", "a week"},
		{"ttl zero", "GAVEL_SESSION_TTL_HOURS", "0"},
		{"ttl negative", "GAVEL_SESSION_TTL_HOURS", "-3"},
		{"ttl beyond a year", "GAVEL_SESSION_TTL_HOURS", "8761"},
		{"ttl that overflows", "GAVEL_SESSION_TTL_HOURS", "9999999999"},
		{"cookies not a boolean", "GAVEL_SECURE_COOKIES", "of course"},
	}
	for _, setting := range tests {
		t.Run(setting.name, func(t *testing.T) {
			t.Setenv("GAVEL_DATA_DIR", t.TempDir())
			t.Setenv(setting.variable, setting.value)

			_, err := config.Load()

			require.Error(t, err)
			assert.Contains(t, err.Error(), setting.variable)
			assert.Contains(t, err.Error(), `"`+setting.value+`"`)
		})
	}
}

func TestLoadNamesTheBoundOfTheSessionTTL(t *testing.T) {
	t.Setenv("GAVEL_DATA_DIR", t.TempDir())
	t.Setenv("GAVEL_SESSION_TTL_HOURS", "8761")

	_, err := config.Load()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "8760")
}

func TestLoadAcceptsASessionOfOneYear(t *testing.T) {
	t.Setenv("GAVEL_DATA_DIR", t.TempDir())
	t.Setenv("GAVEL_SESSION_TTL_HOURS", "8760")

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Equal(t, 8760*time.Hour, cfg.SessionTTL)
}

func TestLoadAcceptsTheUsualWaysToWriteABoolean(t *testing.T) {
	for _, value := range []string{"1", "t", "TRUE", "true", "0", "false"} {
		t.Setenv("GAVEL_DATA_DIR", t.TempDir())
		t.Setenv("GAVEL_SECURE_COOKIES", value)

		_, err := config.Load()

		require.NoError(t, err, value)
	}
}
