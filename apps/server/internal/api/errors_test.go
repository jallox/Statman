package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"statman/apps/server/internal/domain"
)

func TestWriteProblemMapping(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		title  string
	}{
		{"validation", fmt.Errorf("%w: bad field", domain.ErrValidation), http.StatusUnprocessableEntity, "Validation failed"},
		{"unauthorized", domain.ErrUnauthorized, http.StatusUnauthorized, "Unauthorized"},
		{"forbidden", domain.ErrForbidden, http.StatusForbidden, "Forbidden"},
		{"not found", domain.ErrNotFound, http.StatusNotFound, "Not found"},
		{"conflict", domain.ErrConflict, http.StatusConflict, "Conflict"},
		{"rate limited", domain.ErrRateLimited, http.StatusTooManyRequests, "Too many requests"},
		{"internal", errors.New("secret database failure"), http.StatusInternalServerError, "Internal server error"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
			WriteProblem(recorder, request, testCase.err)

			requireStatus(t, recorder, testCase.status)
			if got := recorder.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Fatalf("unexpected content type %q", got)
			}
			problem := decodeResponse[map[string]any](t, recorder)
			if problem["title"] != testCase.title {
				t.Fatalf("unexpected title %v", problem["title"])
			}
			if problem["instance"] != "/api/v1/test" {
				t.Fatalf("unexpected instance %v", problem["instance"])
			}
			if testCase.status == http.StatusUnprocessableEntity && problem["detail"] != "bad field" {
				t.Fatalf("unexpected detail %v", problem["detail"])
			}
			if testCase.status == http.StatusInternalServerError && strings.Contains(recorder.Body.String(), "secret") {
				t.Fatalf("internal error leaked: %s", recorder.Body.String())
			}
			if testCase.status == http.StatusTooManyRequests && recorder.Header().Get("Retry-After") != "60" {
				t.Fatalf("missing Retry-After header")
			}
		})
	}
}

func TestDecodeJSONIsStrict(t *testing.T) {
	var target struct {
		Name string `json:"name"`
	}

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok","unknown":true}`))
	err := DecodeJSON(request, &target)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error for unknown field, got %v", err)
	}

	request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok"} {"name":"again"}`))
	err = DecodeJSON(request, &target)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error for trailing value, got %v", err)
	}

	request = httptest.NewRequest(http.MethodPost, "/", io.NopCloser(strings.NewReader(strings.Repeat("x", maxBodyBytes+1))))
	err = DecodeJSON(request, &target)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error for oversized body, got %v", err)
	}
}

func TestNewRouterValidatesDependencies(t *testing.T) {
	if _, err := NewRouter(Deps{}); err == nil {
		t.Fatal("expected error for empty deps")
	}
}
