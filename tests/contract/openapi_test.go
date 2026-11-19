package contract

import (
	"encoding/json"
	"strings"
	"testing"

	"statman/apps/server/qa"
)

type endpoint struct {
	path   string
	method string
}

func TestOpenAPIPathsCoverTheFrozenContract(t *testing.T) {
	document := loadDocument(t)
	expected := frozenEndpoints()

	for _, want := range expected {
		operation := operationFor(t, document, want.path, want.method)
		if operation == nil {
			t.Errorf("missing OpenAPI operation %s %s", strings.ToUpper(want.method), want.path)
			continue
		}
		permission, ok := operation["x-permission"].(string)
		if !ok || permission == "" {
			t.Errorf("%s %s must declare x-permission metadata", strings.ToUpper(want.method), want.path)
			continue
		}
		security, ok := operation["security"].([]any)
		if !ok {
			t.Errorf("%s %s must declare security metadata", strings.ToUpper(want.method), want.path)
			continue
		}
		if permission == "public" {
			if len(security) != 0 {
				t.Errorf("%s %s is public but declares security schemes", strings.ToUpper(want.method), want.path)
			}
		} else if len(security) == 0 {
			t.Errorf("%s %s requires %q but has no security requirement", strings.ToUpper(want.method), want.path, permission)
		}
	}
}

func TestOpenAPIHasNoUnlistedOperations(t *testing.T) {
	document := loadDocument(t)
	listed := make(map[endpoint]bool, len(frozenEndpoints()))
	for _, item := range frozenEndpoints() {
		listed[item] = true
	}
	paths, ok := document["paths"].(map[string]any)
	if !ok {
		t.Fatal("paths must be an object")
	}
	for path, raw := range paths {
		item, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("path %s must be an object", path)
		}
		for method := range item {
			if !isHTTPMethod(method) {
				continue
			}
			if !listed[endpoint{path: path, method: method}] {
				t.Errorf("undocumented endpoint %s %s must be added to the frozen contract", strings.ToUpper(method), path)
			}
		}
	}
}

func isHTTPMethod(method string) bool {
	switch method {
	case "get", "post", "put", "patch", "delete", "head", "options", "trace":
		return true
	default:
		return false
	}
}

func frozenEndpoints() []endpoint {
	return []endpoint{
		{"/api/v1/auth/login", "post"},
		{"/api/v1/auth/logout", "post"},
		{"/api/v1/auth/me", "get"},
		{"/api/v1/auth/change-password", "post"},

		{"/api/v1/monitors", "get"},
		{"/api/v1/monitors", "post"},
		{"/api/v1/monitors/{id}", "get"},
		{"/api/v1/monitors/{id}", "patch"},
		{"/api/v1/monitors/{id}", "delete"},
		{"/api/v1/monitors/{id}/check", "post"},
		{"/api/v1/monitors/{id}/results", "get"},
		{"/api/v1/monitors/{id}/uptime", "get"},
		{"/api/v1/monitor-types", "get"},

		{"/api/v1/monitor-groups", "get"},
		{"/api/v1/monitor-groups", "post"},
		{"/api/v1/monitor-groups/{id}", "get"},
		{"/api/v1/monitor-groups/{id}", "patch"},
		{"/api/v1/monitor-groups/{id}", "delete"},

		{"/api/v1/status-pages", "get"},
		{"/api/v1/status-pages", "post"},
		{"/api/v1/status-pages/{id}", "get"},
		{"/api/v1/status-pages/{id}", "patch"},
		{"/api/v1/status-pages/{id}", "delete"},
		{"/api/v1/status-pages/{id}/components", "get"},
		{"/api/v1/status-pages/{id}/components", "post"},
		{"/api/v1/status-pages/{id}/components/{componentId}", "patch"},
		{"/api/v1/status-pages/{id}/components/{componentId}", "delete"},

		{"/api/v1/users", "get"},
		{"/api/v1/users", "post"},
		{"/api/v1/users/{id}", "get"},
		{"/api/v1/users/{id}", "patch"},
		{"/api/v1/users/{id}", "delete"},
		{"/api/v1/roles", "get"},
		{"/api/v1/api-tokens", "get"},
		{"/api/v1/api-tokens", "post"},
		{"/api/v1/api-tokens/{id}", "delete"},
		{"/api/v1/audit-logs", "get"},
		{"/api/v1/settings", "get"},
		{"/api/v1/settings", "patch"},
		{"/api/v1/events", "get"},

		{"/status/{slug}", "get"},
		{"/status/{slug}.json", "get"},
		{"/api/public/status-pages/{slug}", "get"},
		{"/healthz", "get"},
		{"/readyz", "get"},
		{"/metrics", "get"},
	}
}

func TestOpenAPIAuthSchemesAreDeclared(t *testing.T) {
	document := loadDocument(t)
	components, ok := document["components"].(map[string]any)
	if !ok {
		t.Fatal("components must be an object")
	}
	schemes, ok := components["securitySchemes"].(map[string]any)
	if !ok {
		t.Fatal("components.securitySchemes must be an object")
	}
	cookie, ok := schemes["sessionCookie"].(map[string]any)
	if !ok {
		t.Fatal("sessionCookie security scheme is required")
	}
	if cookie["type"] != "apiKey" || cookie["in"] != "cookie" || cookie["name"] != "statman_session" {
		t.Errorf("sessionCookie must be an apiKey cookie named statman_session, got %#v", cookie)
	}
	bearer, ok := schemes["bearerAuth"].(map[string]any)
	if !ok {
		t.Fatal("bearerAuth security scheme is required")
	}
	if bearer["type"] != "http" || bearer["scheme"] != "bearer" {
		t.Errorf("bearerAuth must be an http bearer scheme, got %#v", bearer)
	}
}

func TestOpenAPISchemasNeverExposeCredentialHashes(t *testing.T) {
	document := loadDocument(t)
	components, ok := document["components"].(map[string]any)
	if !ok {
		t.Fatal("components must be an object")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		t.Fatal("components.schemas must be an object")
	}
	encoded, err := json.Marshal(schemas)
	if err != nil {
		t.Fatalf("marshal schemas: %v", err)
	}
	for _, forbidden := range []string{"password_hash", "token_hash", "csrf_hash"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Errorf("schema definitions must not expose %q", forbidden)
		}
	}
}

func loadDocument(t *testing.T) map[string]any {
	t.Helper()
	document, err := qa.OpenAPIDocument()
	if err != nil {
		t.Fatalf("load generated OpenAPI document: %v", err)
	}
	return document
}

func operationFor(t *testing.T, document map[string]any, path, method string) map[string]any {
	t.Helper()
	paths, ok := document["paths"].(map[string]any)
	if !ok {
		t.Fatal("paths must be an object")
	}
	item, ok := paths[path].(map[string]any)
	if !ok {
		return nil
	}
	operation, _ := item[method].(map[string]any)
	return operation
}
