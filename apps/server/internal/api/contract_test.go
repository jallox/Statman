package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"statman/apps/server/internal/api/oapi"
)

func TestRouterCoversOpenAPIContract(t *testing.T) {
	env := newTestEnv(t)
	deps := env.deps()
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	deps.Health, deps.Ready, deps.Metrics = okHandler, okHandler, okHandler
	handler, err := NewRouter(deps)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	routes, ok := handler.(chi.Routes)
	if !ok {
		t.Fatalf("router does not expose chi routes")
	}

	actual := map[string]struct{}{}
	if err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		actual[strings.ToUpper(method)+" "+route] = struct{}{}
		return nil
	}); err != nil {
		t.Fatalf("walk routes: %v", err)
	}

	swagger, err := oapi.GetSwagger()
	if err != nil {
		t.Fatalf("load embedded spec: %v", err)
	}
	expected := map[string]struct{}{}
	for path, item := range swagger.Paths.Map() {
		for method := range item.Operations() {
			expected[strings.ToUpper(method)+" "+path] = struct{}{}
		}
	}

	for route := range expected {
		if _, ok := actual[route]; !ok {
			t.Errorf("contract route is not registered: %s", route)
		}
	}

	legacyAuthTokens := map[string]struct{}{
		"GET /api/v1/auth/api-tokens":         {},
		"POST /api/v1/auth/api-tokens":        {},
		"DELETE /api/v1/auth/api-tokens/{id}": {},
	}
	for route := range actual {
		if _, ok := expected[route]; ok {
			continue
		}
		if _, ok := legacyAuthTokens[route]; ok {
			continue
		}
		if strings.Contains(route, " /status/") || strings.Contains(route, " /api/public/status-pages/") {
			continue
		}
		if strings.HasSuffix(route, " /status") || strings.HasSuffix(route, " /status.json") || route == "GET /" {
			continue
		}
		t.Errorf("registered route is missing from the contract: %s", route)
	}
}
