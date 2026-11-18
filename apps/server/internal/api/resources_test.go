package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestMonitorGroupsCRUD(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodPost, "/api/v1/monitor-groups", map[string]any{
		"name": "Core", "description": "Primary services", "sort_order": 5,
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	group := decodeResponse[map[string]any](t, recorder)
	groupID := group["id"].(string)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitor-groups", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	list := decodeResponse[map[string]any](t, recorder)
	if items, _ := list["items"].([]any); len(items) != 1 {
		t.Fatalf("expected one group, got %d", len(items))
	}

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/monitor-groups/"+groupID, map[string]any{"name": "Core Services"}, token, csrf)
	requireStatus(t, recorder, http.StatusOK)
	updated := decodeResponse[map[string]any](t, recorder)
	if updated["name"] != "Core Services" {
		t.Fatalf("unexpected group name: %v", updated["name"])
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/monitor-groups", map[string]any{"name": " "}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodDelete, "/api/v1/monitor-groups/"+groupID, nil, token, csrf)
	requireStatus(t, recorder, http.StatusNoContent)
	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/monitor-groups/"+groupID, nil, token, "")
	requireStatus(t, recorder, http.StatusNotFound)
}

func TestStatusPagesAndComponents(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages", map[string]any{
		"name": "Acme Status", "slug": "acme", "is_public": true,
		"config": map[string]any{"primary_color": "#123abc"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	page := decodeResponse[map[string]any](t, recorder)
	pageID := page["id"].(string)
	config := page["config"].(map[string]any)
	if config["title"] != "Acme Status" || config["primary_color"] != "#123abc" {
		t.Fatalf("unexpected config defaults: %#v", config)
	}
	if config["show_uptime"] != true || config["uptime_days"] != float64(90) {
		t.Fatalf("unexpected uptime defaults: %#v", config)
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages", map[string]any{
		"name": "Duplicate", "slug": "acme",
	}, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages", map[string]any{
		"name": "Bad", "slug": "bad", "config": map[string]any{"primary_color": "blue"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages", map[string]any{
		"name": "Bad", "slug": "bad", "config": map[string]any{"uptime_days": 0},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	monitor := env.createMonitor(t, handler, token, csrf, "API")
	monitorID := monitor["id"].(string)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages/"+pageID+"/components", map[string]any{
		"name": "API", "monitor_id": monitorID,
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	component := decodeResponse[map[string]any](t, recorder)
	if component["show_uptime"] != true {
		t.Fatalf("expected component uptime default: %#v", component)
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages/"+pageID+"/components", map[string]any{
		"name": "Both", "monitor_id": monitorID, "monitor_group_id": uuid.NewString(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/status-pages/"+pageID+"/components", map[string]any{
		"name": "Missing", "monitor_id": uuid.NewString(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/status-pages/"+pageID+"/components", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	components := decodeResponse[map[string]any](t, recorder)
	if items, _ := components["items"].([]any); len(items) != 1 {
		t.Fatalf("expected one component, got %d", len(items))
	}
}

func TestSettingsAndAudit(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/settings", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	settings := decodeResponse[map[string]any](t, recorder)
	if settings["name"] != "Statman" {
		t.Fatalf("unexpected settings: %#v", settings)
	}

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/settings", map[string]any{
		"name": "Acme", "public_url": "https://status.example.com", "branding": map[string]any{"logo": "acme"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusOK)
	updated := decodeResponse[map[string]any](t, recorder)
	if updated["name"] != "Acme" || updated["public_url"] != "https://status.example.com" {
		t.Fatalf("unexpected updated settings: %#v", updated)
	}

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/settings", map[string]any{"public_url": "not-a-url"}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	viewerToken, _ := env.login(t, "viewer@example.com")
	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/settings", nil, viewerToken, "")
	requireStatus(t, recorder, http.StatusForbidden)

	for i := 0; i < 3; i++ {
		env.createMonitor(t, handler, token, csrf, "monitor-"+string(rune('a'+i)))
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/audit-logs?limit=2", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	audit := decodeResponse[map[string]any](t, recorder)
	items, _ := audit["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two audit entries, got %d", len(items))
	}
	cursor, _ := audit["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("expected audit next cursor")
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/audit-logs?limit=2&cursor="+cursor, nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	second := decodeResponse[map[string]any](t, recorder)
	secondItems, _ := second["items"].([]any)
	if len(secondItems) == 0 {
		t.Fatal("expected more audit entries")
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/audit-logs", nil, viewerToken, "")
	requireStatus(t, recorder, http.StatusForbidden)
}

func TestMonitorTypesAndEventsFallback(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, _ := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/monitor-types", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	types := decodeResponse[map[string]any](t, recorder)
	items, _ := types["items"].([]any)
	if len(items) == 0 {
		t.Fatal("expected monitor type descriptors")
	}
	first := items[0].(map[string]any)
	if first["type"] == "" || first["display_name"] == "" || first["schema"] == nil {
		t.Fatalf("incomplete monitor type descriptor: %#v", first)
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/events", nil, token, "")
	requireStatus(t, recorder, http.StatusNotImplemented)
	if !strings.Contains(recorder.Body.String(), "not-implemented") {
		t.Fatalf("unexpected events problem: %s", recorder.Body.String())
	}
}
