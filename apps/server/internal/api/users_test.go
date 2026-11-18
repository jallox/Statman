package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestUserCRUDAndLastOwnerGuard(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/users", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	if strings.Contains(recorder.Body.String(), "password_hash") {
		t.Fatalf("user response leaked password_hash: %s", recorder.Body.String())
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/users", map[string]any{
		"email": "NEW@Example.COM", "name": "New User", "password": "password123", "role_id": env.viewerRole.ID.String(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	created := decodeResponse[map[string]any](t, recorder)
	if created["email"] != "new@example.com" {
		t.Fatalf("expected normalized email, got %v", created["email"])
	}
	if strings.Contains(recorder.Body.String(), "password_hash") {
		t.Fatalf("created user leaked password_hash: %s", recorder.Body.String())
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/users", map[string]any{
		"email": "new@example.com", "name": "Duplicate", "password": "password123", "role_id": env.viewerRole.ID.String(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/users", map[string]any{
		"email": "invalid", "name": "Invalid", "password": "password123", "role_id": env.viewerRole.ID.String(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/users", map[string]any{
		"email": "other@example.com", "name": "Other", "password": "password123", "role_id": "00000000-0000-0000-0000-000000000000",
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/users", map[string]any{
		"email": "short@example.com", "name": "Short", "password": "short", "role_id": env.viewerRole.ID.String(),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodDelete, "/api/v1/users/"+env.owner.ID.String(), nil, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/users/"+env.owner.ID.String(), map[string]any{"is_active": false}, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)

	recorder = env.doRequest(t, handler, http.MethodPatch, "/api/v1/users/"+env.owner.ID.String(), map[string]any{"role_id": env.viewerRole.ID.String()}, token, csrf)
	requireStatus(t, recorder, http.StatusConflict)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/roles", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	roles := decodeResponse[map[string]any](t, recorder)
	if items, _ := roles["items"].([]any); len(items) != 2 {
		t.Fatalf("expected two roles, got %d", len(items))
	}
}
