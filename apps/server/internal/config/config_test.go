package config

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lookupFrom(values map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func minimal() map[string]string {
	return map[string]string{
		databaseURLKey: "postgres://user:pass@localhost:5432/statman?sslmode=disable",
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(minimal()))
	require.NoError(t, err)

	assert.Equal(t, EnvDevelopment, cfg.Env)
	assert.Equal(t, DefaultHTTPAddr, cfg.HTTPAddr)
	assert.Equal(t, DefaultPublicURL, cfg.PublicURL)
	assert.False(t, cfg.CookieSecure)
	assert.Equal(t, LogLevelInfo, cfg.LogLevel)
	assert.Equal(t, LogFormatJSON, cfg.LogFormat)
	assert.True(t, cfg.MetricsEnabled)
	assert.Empty(t, cfg.CORSAllowedOrigins)
	assert.Equal(t, DefaultSchedulerTickSeconds, cfg.SchedulerTickSeconds)
	assert.Equal(t, DefaultRetentionDays, cfg.RetentionDays)
	assert.False(t, cfg.SSRFAllowPrivate)
	assert.True(t, cfg.AutoMigrate)
	assert.Empty(t, cfg.SeedAdminEmail)
	assert.Empty(t, cfg.SeedAdminPassword)
	assert.Equal(t, RoleAllInOne, cfg.Role)
	assert.Equal(t, DefaultLoginRateLimitAttempts, cfg.LoginRateLimitAttempts)
	assert.Equal(t, DefaultLoginRateLimitWindowSecs, cfg.LoginRateLimitWindowSecs)
	assert.False(t, cfg.IsProduction())
}

func TestLoadProductionDefaults(t *testing.T) {
	values := minimal()
	values[envKey] = EnvProduction
	values[sessionSecretKey] = "0123456789abcdef0123456789abcdef"

	cfg, err := LoadFrom(lookupFrom(values))
	require.NoError(t, err)
	assert.True(t, cfg.IsProduction())
	assert.True(t, cfg.CookieSecure)
}

func TestLoadOverrides(t *testing.T) {
	values := minimal()
	values[envKey] = "production"
	values[httpAddrKey] = "127.0.0.1:9090"
	values[publicURLKey] = "https://status.example.com"
	values[sessionSecretKey] = "0123456789abcdef0123456789abcdef"
	values[cookieSecureKey] = "false"
	values[logLevelKey] = "debug"
	values[logFormatKey] = "text"
	values[metricsEnabledKey] = "false"
	values[corsAllowedOriginsKey] = "https://app.example.com, https://admin.example.com,"
	values[schedulerTickSecondsKey] = "10"
	values[retentionDaysKey] = "90"
	values[ssrfAllowPrivateKey] = "true"
	values[autoMigrateKey] = "false"
	values[roleKey] = "api"
	values[loginRateLimitAttemptsKey] = "3"
	values[loginRateLimitWindowSecsKey] = "30"

	cfg, err := LoadFrom(lookupFrom(values))
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.1:9090", cfg.HTTPAddr)
	assert.Equal(t, "https://status.example.com", cfg.PublicURL)
	assert.False(t, cfg.CookieSecure)
	assert.Equal(t, LogLevelDebug, cfg.LogLevel)
	assert.Equal(t, LogFormatText, cfg.LogFormat)
	assert.False(t, cfg.MetricsEnabled)
	assert.Equal(t, []string{"https://app.example.com", "https://admin.example.com"}, cfg.CORSAllowedOrigins)
	assert.Equal(t, 10, cfg.SchedulerTickSeconds)
	assert.Equal(t, 90, cfg.RetentionDays)
	assert.True(t, cfg.SSRFAllowPrivate)
	assert.False(t, cfg.AutoMigrate)
	assert.Equal(t, RoleAPI, cfg.Role)
	assert.Equal(t, 3, cfg.LoginRateLimitAttempts)
	assert.Equal(t, 30, cfg.LoginRateLimitWindowSecs)
}

func TestLoadSeedAdmin(t *testing.T) {
	values := minimal()
	values[seedAdminEmailKey] = "Owner@Example.com"
	values[seedAdminPasswordKey] = "supersecret"

	cfg, err := LoadFrom(lookupFrom(values))
	require.NoError(t, err)
	assert.Equal(t, "owner@example.com", cfg.SeedAdminEmail)
	assert.Equal(t, "supersecret", cfg.SeedAdminPassword)
}

func TestLoadValidationErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{name: "missing database url", mutate: func(v map[string]string) { delete(v, databaseURLKey) }},
		{name: "invalid env", mutate: func(v map[string]string) { v[envKey] = "staging" }},
		{name: "empty http addr", mutate: func(v map[string]string) { v[httpAddrKey] = " " }},
		{name: "invalid public url", mutate: func(v map[string]string) { v[publicURLKey] = "not-a-url" }},
		{name: "non http public url", mutate: func(v map[string]string) { v[publicURLKey] = "ftp://example.com" }},
		{name: "production without secret", mutate: func(v map[string]string) { v[envKey] = EnvProduction }},
		{name: "short secret", mutate: func(v map[string]string) { v[sessionSecretKey] = "short" }},
		{name: "invalid log level", mutate: func(v map[string]string) { v[logLevelKey] = "trace" }},
		{name: "invalid log format", mutate: func(v map[string]string) { v[logFormatKey] = "xml" }},
		{name: "invalid cors origin", mutate: func(v map[string]string) { v[corsAllowedOriginsKey] = "example.com" }},
		{name: "zero scheduler tick", mutate: func(v map[string]string) { v[schedulerTickSecondsKey] = "0" }},
		{name: "negative retention", mutate: func(v map[string]string) { v[retentionDaysKey] = "-1" }},
		{name: "zero login rate limit attempts", mutate: func(v map[string]string) { v[loginRateLimitAttemptsKey] = "0" }},
		{name: "negative login rate limit window", mutate: func(v map[string]string) { v[loginRateLimitWindowSecsKey] = "-1" }},
		{name: "invalid role", mutate: func(v map[string]string) { v[roleKey] = "scheduler" }},
		{name: "invalid bool", mutate: func(v map[string]string) { v[metricsEnabledKey] = "yes" }},
		{name: "invalid int", mutate: func(v map[string]string) { v[schedulerTickSecondsKey] = "five" }},
		{name: "seed password in production", mutate: func(v map[string]string) {
			v[envKey] = EnvProduction
			v[sessionSecretKey] = "0123456789abcdef0123456789abcdef"
			v[seedAdminEmailKey] = "owner@example.com"
			v[seedAdminPasswordKey] = "supersecret"
		}},
		{name: "seed password without email", mutate: func(v map[string]string) { v[seedAdminPasswordKey] = "supersecret" }},
		{name: "invalid seed email", mutate: func(v map[string]string) { v[seedAdminEmailKey] = "not-an-email" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := minimal()
			tt.mutate(values)
			_, err := LoadFrom(lookupFrom(values))
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrInvalid), "expected ErrInvalid, got %v", err)
		})
	}
}
