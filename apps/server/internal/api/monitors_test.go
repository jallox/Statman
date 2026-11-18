package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

func TestMonitorLifecycleAndPagination(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	created := env.createMonitor(t, handler, token, csrf, "API")
	if created["interval_seconds"] != float64(60) || created["timeout_ms"] != float64(10000) {
		t.Fatalf("unexpected defaults: %#v", created)
	}
	if created["failure_threshold"] != float64(3) || created["recovery_threshold"] != float64(1) {
		t.Fatalf("unexpected threshold defaults: %#v", created)
	}
	if created["enabled"] != true {
		t.Fatalf("expected monitor enabled by default: %#v", created)
	}
	if tags, ok := created["tags"].([]any); !ok || len(tags) != 0 {
		t.Fatalf("expected empty tags array: %#v", created["tags"])
	}

	env.createMonitor(t, handler, token, csrf, "Database")
	env.createMonitor(t, handler, token, csrf, "Search")

	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors?limit=1", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	firstPage := decodeResponse[map[string]any](t, recorder)
	items, _ := firstPage["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one item, got %d", len(items))
	}
	cursor, _ := firstPage["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("expected a next cursor")
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors?limit=1&cursor="+cursor, nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	secondPage := decodeResponse[map[string]any](t, recorder)
	secondItems, _ := secondPage["items"].([]any)
	if len(secondItems) != 1 {
		t.Fatalf("expected one item on second page, got %d", len(secondItems))
	}
	if secondItems[0].(map[string]any)["id"] == items[0].(map[string]any)["id"] {
		t.Fatal("second page repeated the first item")
	}
}

func TestMonitorValidationAndErrors(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": "Bad", "type": "http", "config": map[string]any{},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": "Bad", "type": "unknown", "config": map[string]any{"url": "https://example.com"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors/"+uuid.NewString(), nil, token, "")
	requireStatus(t, recorder, http.StatusNotFound)
}

func TestManualCheckAndResultsWindow(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	created := env.createMonitor(t, handler, token, csrf, "API")
	monitorID := uuid.MustParse(created["id"].(string))
	env.runner.result = domain.CheckResult{
		MonitorID: monitorID, Status: domain.StatusUp, LatencyMS: 12, CheckedAt: env.now, Metadata: map[string]any{"status_code": 200},
	}

	recorder := env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors/"+monitorID.String()+"/check", nil, token, csrf)
	requireStatus(t, recorder, http.StatusOK)
	result := decodeResponse[map[string]any](t, recorder)
	if result["status"] != "up" || result["latency_ms"] != float64(12) {
		t.Fatalf("unexpected check result: %#v", result)
	}
	if env.runner.calls != 1 || env.runner.lastID != monitorID {
		t.Fatalf("runner calls=%d id=%s", env.runner.calls, env.runner.lastID)
	}

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/monitors/"+monitorID.String(), map[string]any{"enabled": false}, token, csrf)
	requireStatus(t, recorder, http.StatusOK)
	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors/"+monitorID.String()+"/check", nil, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)
	if env.runner.calls != 1 {
		t.Fatalf("runner should not run disabled monitors, calls=%d", env.runner.calls)
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors/"+monitorID.String()+"/results", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	if env.results.lastLimit != defaultPageLimit {
		t.Fatalf("expected default limit %d, got %d", defaultPageLimit, env.results.lastLimit)
	}
	if !env.results.lastTo.Equal(env.now) {
		t.Fatalf("expected to=%s, got %s", env.now, env.results.lastTo)
	}
	if !env.results.lastFrom.Equal(env.now.Add(-24 * time.Hour)) {
		t.Fatalf("expected from=%s, got %s", env.now.Add(-24*time.Hour), env.results.lastFrom)
	}

	recorder = env.doRequest(t, handler, http.MethodGet,
		"/api/v1/monitors/"+monitorID.String()+"/results?from=2026-01-03T00:00:00Z&to=2026-01-02T00:00:00Z", nil, token, "")
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors/"+monitorID.String()+"/results?to=not-a-time", nil, token, "")
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors/"+monitorID.String()+"/uptime?days=0", nil, token, "")
	requireStatus(t, recorder, http.StatusUnprocessableEntity)
}

func (e *testEnv) createMonitor(t *testing.T, handler http.Handler, token, csrf, name string) map[string]any {
	t.Helper()
	recorder := e.doRequest(t, handler, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": name, "type": "http", "config": map[string]any{"url": "https://example.com"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	return decodeResponse[map[string]any](t, recorder)
}
