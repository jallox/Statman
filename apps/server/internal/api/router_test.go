package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"statman/apps/server/internal/domain"
)

func TestProtectedRoutesRequireAuthentication(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)

	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors", nil, "", "")
	requireStatus(t, recorder, http.StatusUnauthorized)
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Fatalf("expected problem+json, got %q", got)
	}
	problem := decodeResponse[map[string]any](t, recorder)
	if problem["status"] != float64(http.StatusUnauthorized) {
		t.Fatalf("unexpected problem status: %v", problem["status"])
	}
}

func TestRBACAndCSRF(t *testing.T) {
	env := newTestEnv(t)
	handler := env.router(t)

	viewerToken, _ := env.login(t, "viewer@example.com")
	recorder := env.doRequest(t, handler, http.MethodGet, "/api/v1/monitors", nil, viewerToken, "")
	requireStatus(t, recorder, http.StatusOK)

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/users", nil, viewerToken, "")
	requireStatus(t, recorder, http.StatusForbidden)

	ownerToken, ownerCSRF := env.login(t, "owner@example.com")
	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": "API", "type": "http", "config": map[string]any{"url": "https://example.com"},
	}, ownerToken, "")
	requireStatus(t, recorder, http.StatusForbidden)

	recorder = env.doRequest(t, handler, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": "API", "type": "http", "config": map[string]any{},
	}, ownerToken, ownerCSRF)
	requireStatus(t, recorder, http.StatusUnprocessableEntity)
}

func TestOptionalPlatformHandlers(t *testing.T) {
	env := newTestEnv(t)
	deps := env.deps()
	deps.Health = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	deps.Ready = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	deps.Metrics = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("metric 1\n"))
	})
	handler, err := NewRouter(deps)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}

	for path, status := range map[string]int{"/healthz": http.StatusOK, "/readyz": http.StatusServiceUnavailable, "/metrics": http.StatusOK} {
		recorder := env.doRequest(t, handler, http.MethodGet, path, nil, "", "")
		requireStatus(t, recorder, status)
	}
}

func TestSPAFallbackAndPublicStatusMount(t *testing.T) {
	env := newTestEnv(t)
	env.webFS = fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<html>dashboard</html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok')")},
	}
	handler := env.router(t)

	recorder := env.doRequest(t, handler, http.MethodGet, "/monitors/123", nil, "", "")
	requireStatus(t, recorder, http.StatusOK)
	if !strings.Contains(recorder.Body.String(), "dashboard") {
		t.Fatalf("expected SPA index, got %q", recorder.Body.String())
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/assets/app.js", nil, "", "")
	requireStatus(t, recorder, http.StatusOK)
	if !strings.Contains(recorder.Body.String(), "console.log") {
		t.Fatalf("expected embedded asset, got %q", recorder.Body.String())
	}

	request := httptest.NewRequest(http.MethodGet, "/monitors/123", nil)
	request.Header.Set("Accept", "application/json")
	jsonRecorder := httptest.NewRecorder()
	handler.ServeHTTP(jsonRecorder, request)
	requireStatus(t, jsonRecorder, http.StatusNotFound)
	if got := jsonRecorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Fatalf("expected problem+json for API accept header, got %q", got)
	}

	ownerToken, _ := env.login(t, "owner@example.com")
	recorder = env.doRequest(t, handler, http.MethodGet, "/api/v1/does-not-exist", nil, ownerToken, "")
	requireStatus(t, recorder, http.StatusNotFound)

	recorder = env.doRequest(t, handler, http.MethodGet, "/status/missing", nil, "", "")
	requireStatus(t, recorder, http.StatusNotFound)
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("expected public status HTML, got %q", got)
	}

	recorder = env.doRequest(t, handler, http.MethodGet, "/api/public/status-pages/missing", nil, "", "")
	requireStatus(t, recorder, http.StatusNotFound)
}

func TestRootServesDefaultStatusPageWhenUnauthenticated(t *testing.T) {
	env := newTestEnv(t)
	env.webFS = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>dashboard</html>")},
	}
	page := &domain.StatusPage{
		Name:     "Acme Status",
		Slug:     "acme",
		IsPublic: true,
		Config: domain.StatusPageConfig{
			Title:        "Acme Status",
			Description:  "Live status of Acme services.",
			PrimaryColor: "#2563eb",
			ShowUptime:   true,
			UptimeDays:   7,
		},
	}
	if err := env.statusPages.Create(context.Background(), page); err != nil {
		t.Fatalf("create status page: %v", err)
	}
	env.workspace.settings.Branding["default_status_page_slug"] = "acme"
	handler := env.router(t)

	recorder := env.doRequest(t, handler, http.MethodGet, "/", nil, "", "")
	requireStatus(t, recorder, http.StatusOK)
	if !strings.Contains(recorder.Body.String(), "Acme Status") {
		t.Fatalf("expected default status page, got %q", recorder.Body.String())
	}

	ownerToken, _ := env.login(t, "owner@example.com")
	recorder = env.doRequest(t, handler, http.MethodGet, "/", nil, ownerToken, "")
	requireStatus(t, recorder, http.StatusOK)
	if !strings.Contains(recorder.Body.String(), "dashboard") {
		t.Fatalf("expected dashboard for authenticated root, got %q", recorder.Body.String())
	}
}
