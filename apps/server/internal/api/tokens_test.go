package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAPITokenCreateListAndRevoke(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)
	token, csrf := env.login(t, "owner@example.com")

	recorder := env.doRequest(t, handler, http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name": "CI", "scopes": []string{"monitor:read"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusCreated)
	created := decodeResponse[map[string]any](t, recorder)
	raw, _ := created["token"].(string)
	if raw == "" {
		t.Fatal("expected raw token in create response")
	}
	if strings.Contains(recorder.Body.String(), "token_hash") {
		t.Fatalf("token response leaked token_hash: %s", recorder.Body.String())
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/api-tokens", nil, token, "")
	requireStatus(t, recorder, http.StatusOK)
	list := decodeResponse[map[string]any](t, recorder)
	items, _ := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one token, got %d", len(items))
	}
	if strings.Contains(recorder.Body.String(), "token_hash") {
		t.Fatalf("token list leaked token_hash: %s", recorder.Body.String())
	}

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name": "Bad", "scopes": []string{"not:a:permission"},
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name": "Expired", "expires_at": env.now.Add(-time.Hour).Format(time.RFC3339),
	}, token, csrf)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = env.doRequest(t, handler, http.MethodDelete, "/api/v1/api-tokens/"+created["id"].(string), nil, token, csrf)
	requireStatus(t, recorder, http.StatusNoContent)

	recorder = env.doRequest(t, handler, http.MethodDelete, "/api/v1/api-tokens/"+created["id"].(string), nil, token, csrf)
	requireStatus(t, recorder, http.StatusNotFound)
}
