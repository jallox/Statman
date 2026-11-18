package checkers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPCheckerChecksStatusBodyRedirectAndRequest(t *testing.T) {
	var requestValidated bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/redirect":
			http.Redirect(writer, request, "/ok", http.StatusTemporaryRedirect)
		case "/ok":
			if request.Method == http.MethodPost && request.Header.Get("X-Monitor") == "statman" {
				requestValidated = true
			}
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/failure":
			writer.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	checker := NewHTTPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), json.RawMessage(`{
    "url":"`+server.URL+`/redirect", "method":"POST", "headers":{"X-Monitor":"statman"},
    "body":"payload", "expected_status":[200], "body_contains":"status", "body_regex":"ok", "follow_redirects":true
  }`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusUp || result.Metadata["redirects"] != 1 {
		t.Errorf("result = %#v, want successful redirected check", result)
	}
	if !requestValidated {
		t.Error("redirected request did not preserve method and configured header")
	}

	result, err = checker.Check(context.Background(), json.RawMessage(`{"url":"`+server.URL+`/failure","expected_status":[200]}`))
	if err != nil {
		t.Fatalf("Check(failure) error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "unexpected_status" {
		t.Errorf("failure result = %#v", result)
	}

	result, err = checker.Check(context.Background(), json.RawMessage(`{"url":"`+server.URL+`/ok","body_contains":"missing"}`))
	if err != nil {
		t.Fatalf("Check(body mismatch) error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "body_mismatch" {
		t.Errorf("body mismatch result = %#v", result)
	}
}

func TestHTTPCheckerDoesNotFollowRedirectWhenDisabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "/ok", http.StatusFound)
	}))
	defer server.Close()

	checker := NewHTTPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), json.RawMessage(`{"url":"`+server.URL+`","expected_status":[302],"follow_redirects":false}`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusUp || result.Metadata["redirects"] != 0 {
		t.Errorf("result = %#v, want successful non-followed redirect", result)
	}
}

func TestHTTPCheckerSupportsConfiguredTLSAndTimeout(t *testing.T) {
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer tlsServer.Close()

	checker := NewHTTPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), json.RawMessage(`{"url":"`+tlsServer.URL+`","skip_tls_verify":true}`))
	if err != nil {
		t.Fatalf("TLS Check() error = %v", err)
	}
	if result.Status != StatusUp {
		t.Errorf("TLS result = %#v", result)
	}
	if _, ok := result.Metadata["tls_expiry_days"]; !ok {
		t.Error("TLS result does not include tls_expiry_days")
	}

	timeoutServer := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	defer timeoutServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	result, err = checker.Check(ctx, json.RawMessage(`{"url":"`+timeoutServer.URL+`"}`))
	if err != nil {
		t.Fatalf("timeout Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "timeout" {
		t.Errorf("timeout result = %#v", result)
	}
}

func TestHTTPCheckerRejectsPrivateAddressesByDefault(t *testing.T) {
	checker := NewHTTPChecker(nil)
	result, err := checker.Check(context.Background(), json.RawMessage(`{"url":"http://127.0.0.1:8080"}`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "blocked_address" {
		t.Errorf("result = %#v", result)
	}
}

func TestHTTPCheckerTLSVerificationRemainsEnabledByDefault(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	checker := NewHTTPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), json.RawMessage(`{"url":"`+server.URL+`"}`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "tls_error" {
		t.Errorf("result = %#v", result)
	}
}
