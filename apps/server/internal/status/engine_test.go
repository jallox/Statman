package status

import (
	"testing"
	"time"

	"statman/apps/server/internal/domain"
	"statman/pkg/checkers"
)

func TestDecideTransitions(t *testing.T) {
	threshold := 100
	monitor := domain.Monitor{FailureThreshold: 2, RecoveryThreshold: 2, DegradedLatencyMS: &threshold}
	tests := []struct {
		name    string
		current domain.MonitorState
		result  domain.CheckResult
		want    domain.MonitorStatus
		changed bool
	}{
		{"unknown stays unknown before recovery", domain.MonitorState{Status: domain.StatusUnknown}, domain.CheckResult{Status: domain.StatusUp}, domain.StatusUnknown, false},
		{"unknown becomes up after recovery", domain.MonitorState{Status: domain.StatusUnknown, ConsecutiveSuccess: 1}, domain.CheckResult{Status: domain.StatusUp}, domain.StatusUp, true},
		{"up becomes degraded", domain.MonitorState{Status: domain.StatusUp, ConsecutiveSuccess: 1}, domain.CheckResult{Status: domain.StatusUp, LatencyMS: 100}, domain.StatusDegraded, true},
		{"up stays up before failure threshold", domain.MonitorState{Status: domain.StatusUp}, domain.CheckResult{Status: domain.StatusDown}, domain.StatusUp, false},
		{"up becomes down at failure threshold", domain.MonitorState{Status: domain.StatusUp, ConsecutiveFailures: 1}, domain.CheckResult{Status: domain.StatusDown}, domain.StatusDown, true},
		{"down stays down before recovery", domain.MonitorState{Status: domain.StatusDown}, domain.CheckResult{Status: domain.StatusUp}, domain.StatusDown, false},
		{"down recovers", domain.MonitorState{Status: domain.StatusDown, ConsecutiveSuccess: 1}, domain.CheckResult{Status: domain.StatusUp}, domain.StatusUp, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, changed := Decide(test.current, test.result, monitor)
			if got != test.want || changed != test.changed {
				t.Errorf("Decide() = %q, %t; want %q, %t", got, changed, test.want, test.changed)
			}
		})
	}
}

func TestNormalizeResult(t *testing.T) {
	result := NormalizeResult(checkers.Result{Status: checkers.StatusUp, Latency: 1250 * time.Microsecond})
	if result.Status != domain.StatusUp || result.LatencyMS != 1 || result.Metadata == nil {
		t.Errorf("NormalizeResult() = %#v", result)
	}
}
