// Package status provides the deterministic monitor state transition rules.
package status

import (
	"time"

	"statman/apps/server/internal/domain"
	"statman/pkg/checkers"
)

// Decide returns the new visible monitor status and whether it differs from current.
func Decide(current domain.MonitorState, result domain.CheckResult, monitor domain.Monitor) (domain.MonitorStatus, bool) {
	currentStatus := current.Status
	if currentStatus == "" {
		currentStatus = domain.StatusUnknown
	}
	candidate := result.Status
	if candidate == domain.StatusUp && monitor.DegradedLatencyMS != nil && result.LatencyMS >= *monitor.DegradedLatencyMS {
		candidate = domain.StatusDegraded
	}

	var next domain.MonitorStatus
	switch candidate {
	case domain.StatusUp, domain.StatusDegraded:
		if current.ConsecutiveSuccess+1 >= monitor.RecoveryThreshold {
			next = candidate
		} else {
			next = currentStatus
		}
	case domain.StatusDown:
		if current.ConsecutiveFailures+1 >= monitor.FailureThreshold {
			next = domain.StatusDown
		} else {
			next = currentStatus
		}
	default:
		next = currentStatus
	}
	return next, next != currentStatus
}

// NormalizeResult converts a checker output into the persistence domain shape.
func NormalizeResult(result checkers.Result) domain.CheckResult {
	status := domain.StatusUnknown
	switch result.Status {
	case checkers.StatusUp:
		status = domain.StatusUp
	case checkers.StatusDegraded:
		status = domain.StatusDegraded
	case checkers.StatusDown:
		status = domain.StatusDown
	}
	metadata := result.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	latency := int(result.Latency.Round(time.Millisecond).Milliseconds())
	if latency < 0 {
		latency = 0
	}
	return domain.CheckResult{Status: status, LatencyMS: latency, Error: result.Err, Metadata: metadata}
}
