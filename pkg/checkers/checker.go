// Package checkers contains reusable service health check implementations.
package checkers

import (
	"context"
	"encoding/json"
	"time"
)

// Status is the outcome produced by a Checker.
type Status string

const (
	StatusUp       Status = "up"
	StatusDegraded Status = "degraded"
	StatusDown     Status = "down"
)

// Result is the normalized output of a network check.
type Result struct {
	Status   Status
	Latency  time.Duration
	Err      string
	Metadata map[string]any
}

// Checker validates and runs a single monitor protocol.
type Checker interface {
	Type() string
	DisplayName() string
	Description() string
	Schema() json.RawMessage
	Validate(config json.RawMessage) error
	Check(ctx context.Context, config json.RawMessage) (Result, error)
}

// Descriptor is the public, form-generation-safe description of a checker.
type Descriptor struct {
	Type        string          `json:"type"`
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Registry stores checkers by their stable monitor type.
type Registry interface {
	Register(c Checker) error
	Get(typeName string) (Checker, bool)
	Descriptors() []Descriptor
}
