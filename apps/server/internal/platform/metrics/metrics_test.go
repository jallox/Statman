package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMetricsExposeStatmonSeries(t *testing.T) {
	m := New()
	m.ChecksTotal.WithLabelValues("http", "up").Inc()
	m.CheckDuration.WithLabelValues("http").Observe(0.12)
	m.Monitors.Set(3)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "statman_checks_total")
	assert.Contains(t, body, "statman_check_duration_seconds")
	assert.Contains(t, body, "statman_monitors")
	assert.True(t, strings.Contains(body, `type="http"`))
}
