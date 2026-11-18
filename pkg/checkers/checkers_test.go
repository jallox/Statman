package checkers

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

type fakeChecker struct{ typeName string }

func (c fakeChecker) Type() string                                         { return c.typeName }
func (fakeChecker) DisplayName() string                                    { return "Fake" }
func (fakeChecker) Description() string                                    { return "Fake checker" }
func (fakeChecker) Schema() json.RawMessage                                { return json.RawMessage(`{"type":"object"}`) }
func (fakeChecker) Validate(json.RawMessage) error                         { return nil }
func (fakeChecker) Check(context.Context, json.RawMessage) (Result, error) { return Result{}, nil }

func TestRegistryRegistersBuiltInsInStableOrder(t *testing.T) {
	registry := NewRegistry()
	descriptors := registry.Descriptors()
	if len(descriptors) != 3 {
		t.Fatalf("descriptor count = %d, want 3", len(descriptors))
	}
	wantTypes := []string{"http", "icmp", "tcp"}
	for index, descriptor := range descriptors {
		if descriptor.Type != wantTypes[index] {
			t.Errorf("descriptor %d type = %q, want %q", index, descriptor.Type, wantTypes[index])
		}
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource(descriptor.Type+".json", strings.NewReader(string(descriptor.Schema))); err != nil {
			t.Fatalf("add %s schema: %v", descriptor.Type, err)
		}
		if _, err := compiler.Compile(descriptor.Type + ".json"); err != nil {
			t.Errorf("compile %s schema: %v", descriptor.Type, err)
		}
	}
}

func TestRegistryRejectsInvalidAndDuplicateCheckers(t *testing.T) {
	registry := &registry{checkers: make(map[string]Checker)}
	if err := registry.Register(nil); err == nil {
		t.Fatal("Register(nil) error = nil")
	}
	if err := registry.Register(fakeChecker{}); err == nil {
		t.Fatal("Register(empty type) error = nil")
	}
	if err := registry.Register(fakeChecker{typeName: "fake"}); err != nil {
		t.Fatalf("first Register() error = %v", err)
	}
	if err := registry.Register(fakeChecker{typeName: "fake"}); err == nil {
		t.Fatal("duplicate Register() error = nil")
	}
}

type staticResolver struct {
	addresses []net.IPAddr
	err       error
}

func (r staticResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return r.addresses, r.err
}

func TestGuardBlocksUnsafeAddresses(t *testing.T) {
	guard := NewGuard(false)
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "::1", "224.0.0.1", "0.0.0.0"} {
		if err := guard.CheckIP(net.ParseIP(address)); err == nil {
			t.Errorf("CheckIP(%s) error = nil", address)
		}
	}
	if err := guard.CheckIP(net.ParseIP("1.1.1.1")); err != nil {
		t.Errorf("CheckIP(public) error = %v", err)
	}
	guard.Resolver = staticResolver{addresses: []net.IPAddr{{IP: net.ParseIP("10.0.0.1")}}}
	if err := guard.CheckHost(context.Background(), "internal.example"); err == nil {
		t.Fatal("CheckHost(private result) error = nil")
	}
	guard.AllowPrivate = true
	if err := guard.CheckHost(context.Background(), "internal.example"); err != nil {
		t.Errorf("CheckHost(private result with opt-in) error = %v", err)
	}
	guard.Resolver = staticResolver{err: errors.New("dns unavailable")}
	if err := guard.CheckHost(context.Background(), "missing.example"); err == nil {
		t.Fatal("CheckHost(resolver error) error = nil")
	}
}

func TestValidationRejectsInvalidConfiguration(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		checker Checker
		config  string
	}{
		{"http bad scheme", NewHTTPChecker(nil), `{"url":"ftp://example.com"}`},
		{"http bad regex", NewHTTPChecker(nil), `{"url":"https://example.com","body_regex":"["}`},
		{"tcp bad port", NewTCPChecker(nil), `{"host":"example.com","port":0}`},
		{"icmp bad count", NewICMPChecker(), `{"host":"example.com","count":11}`},
		{"unknown field", NewTCPChecker(nil), `{"host":"example.com","port":443,"extra":true}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if err := testCase.checker.Validate(json.RawMessage(testCase.config)); err == nil {
				t.Fatal("Validate() error = nil")
			}
		})
	}
}

func TestICMPReturnsDownForResolutionFailure(t *testing.T) {
	checker := NewICMPChecker()
	checker.resolver = staticResolver{err: &net.DNSError{IsNotFound: true}}
	result, err := checker.Check(context.Background(), json.RawMessage(`{"host":"missing.example"}`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "dns_error" {
		t.Errorf("result = %#v, want down dns_error", result)
	}
}

func TestClassifyNetworkError(t *testing.T) {
	if got := classifyNetworkError(context.DeadlineExceeded); got != "timeout" {
		t.Errorf("deadline classification = %q", got)
	}
	if got := classifyNetworkError(&net.DNSError{IsNotFound: true}); got != "dns_error" {
		t.Errorf("DNS classification = %q", got)
	}
	if got := classifyNetworkError(&net.OpError{Err: errors.New("other")}); got != "connection_error" {
		t.Errorf("fallback classification = %q", got)
	}
	if deadline := deadlineFromContext(context.Background()); deadline.Before(time.Now()) {
		t.Error("background deadline is in the past")
	}
}
