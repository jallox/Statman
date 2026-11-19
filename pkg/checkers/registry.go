package checkers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type registry struct {
	mu       sync.RWMutex
	checkers map[string]Checker
}

// NewEmptyRegistry returns a registry without built-in checkers.
func NewEmptyRegistry() Registry {
	return &registry{checkers: make(map[string]Checker)}
}

// NewRegistry returns a registry with every built-in checker registered and the
// SSRF guard enabled.
func NewRegistry() Registry {
	return NewRegistryWithGuard(false)
}

// NewRegistryWithGuard returns a registry with every built-in checker
// registered. allowPrivate lets trusted deployments reach private networks.
func NewRegistryWithGuard(allowPrivate bool) Registry {
	r := &registry{checkers: make(map[string]Checker)}
	guard := NewGuard(allowPrivate)
	for _, checker := range []Checker{
		NewHTTPChecker(guard),
		NewTCPChecker(guard),
		NewICMPChecker(),
	} {
		if err := r.Register(checker); err != nil {
			panic(fmt.Sprintf("register built-in checker: %v", err))
		}
	}
	return r
}

func (r *registry) Register(checker Checker) error {
	if checker == nil {
		return fmt.Errorf("checker is required")
	}
	typeName := strings.TrimSpace(checker.Type())
	if typeName == "" {
		return fmt.Errorf("checker type is required")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.checkers[typeName]; exists {
		return fmt.Errorf("checker type %q is already registered", typeName)
	}
	r.checkers[typeName] = checker
	return nil
}

func (r *registry) Get(typeName string) (Checker, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	checker, ok := r.checkers[typeName]
	return checker, ok
}

func (r *registry) Descriptors() []Descriptor {
	r.mu.RLock()
	descriptors := make([]Descriptor, 0, len(r.checkers))
	for _, checker := range r.checkers {
		descriptors = append(descriptors, Descriptor{
			Type:        checker.Type(),
			DisplayName: checker.DisplayName(),
			Description: checker.Description(),
			Schema:      append(json.RawMessage(nil), checker.Schema()...),
		})
	}
	r.mu.RUnlock()

	sort.Slice(descriptors, func(i, j int) bool { return descriptors[i].Type < descriptors[j].Type })
	return descriptors
}
