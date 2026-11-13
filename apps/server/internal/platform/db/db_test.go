package db

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig("postgres://localhost/statman")
	assert.Equal(t, "postgres://localhost/statman", cfg.URL)
	assert.Equal(t, DefaultMaxConns, cfg.MaxConns)
	assert.Equal(t, DefaultMinConns, cfg.MinConns)
	assert.Equal(t, DefaultConnectTimeout, cfg.ConnectTimeout)
	assert.Equal(t, DefaultMaxConnLifetime, cfg.MaxConnLifetime)
	assert.Equal(t, DefaultMaxConnIdleTime, cfg.MaxConnIdleTime)
	assert.Equal(t, DefaultHealthCheckPeriod, cfg.HealthCheckPeriod)
	assert.Positive(t, cfg.ConnectTimeout)
	assert.Less(t, cfg.HealthCheckPeriod, 24*time.Hour)
}
