package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
	"statman/pkg/checkers"
)

type testMonitorRepo struct{ monitor *domain.Monitor }

func (*testMonitorRepo) Create(context.Context, *domain.Monitor) error { return nil }
func (*testMonitorRepo) Update(context.Context, *domain.Monitor) error { return nil }
func (*testMonitorRepo) Delete(context.Context, uuid.UUID) error       { return nil }
func (r *testMonitorRepo) Get(context.Context, uuid.UUID) (*domain.Monitor, error) {
	return r.monitor, nil
}
func (*testMonitorRepo) List(context.Context, domain.MonitorFilter) ([]domain.Monitor, error) {
	return nil, nil
}
func (*testMonitorRepo) ListDue(context.Context, time.Time, int) ([]domain.Monitor, error) {
	return nil, nil
}
func (*testMonitorRepo) UpdateNextRun(context.Context, uuid.UUID, time.Time) error { return nil }

type testStateRepo struct{ result domain.CheckResult }

func (*testStateRepo) Get(context.Context, uuid.UUID) (*domain.MonitorState, error) {
	return nil, domain.ErrNotFound
}
func (r *testStateRepo) ApplyResult(_ context.Context, _ uuid.UUID, result domain.CheckResult, _, _ int, _ *int) (domain.MonitorState, bool, error) {
	r.result = result
	return domain.MonitorState{Status: result.Status}, true, nil
}

type testChecker struct {
	result      checkers.Result
	err         error
	validateErr error
}

func (testChecker) Type() string                     { return "test" }
func (testChecker) DisplayName() string              { return "Test" }
func (testChecker) Description() string              { return "Test checker" }
func (testChecker) Schema() json.RawMessage          { return json.RawMessage(`{"type":"object"}`) }
func (c testChecker) Validate(json.RawMessage) error { return c.validateErr }
func (c testChecker) Check(context.Context, json.RawMessage) (checkers.Result, error) {
	return c.result, c.err
}

type testRegistry struct{ checker checkers.Checker }

func (*testRegistry) Register(checkers.Checker) error       { return nil }
func (r *testRegistry) Get(string) (checkers.Checker, bool) { return r.checker, r.checker != nil }
func (*testRegistry) Descriptors() []checkers.Descriptor    { return nil }

func TestRunOncePersistsNormalizedAndExecutionFailureResults(t *testing.T) {
	monitor := &domain.Monitor{ID: uuid.New(), Type: "test", Config: json.RawMessage(`{}`), Enabled: true, TimeoutMS: 1000, FailureThreshold: 1, RecoveryThreshold: 1}
	states := &testStateRepo{}
	runner := NewRunner(Deps{Monitors: &testMonitorRepo{monitor: monitor}, States: states, Checkers: &testRegistry{checker: testChecker{result: checkers.Result{Status: checkers.StatusUp, Latency: 3 * time.Millisecond}}}})
	result, err := runner.RunOnce(context.Background(), monitor.ID)
	if err != nil || result.Status != domain.StatusUp || states.result.LocationID != localLocationID {
		t.Fatalf("RunOnce() = %#v, %v; persisted %#v", result, err, states.result)
	}

	runner.checkers = &testRegistry{checker: testChecker{err: errors.New("socket unavailable")}}
	result, err = runner.RunOnce(context.Background(), monitor.ID)
	if err != nil || result.Status != domain.StatusUnknown || result.Error != "execution_error" {
		t.Fatalf("execution failure = %#v, %v", result, err)
	}
}

func TestRunOnceSkipsDisabledMonitor(t *testing.T) {
	monitor := &domain.Monitor{ID: uuid.New(), Enabled: false}
	runner := NewRunner(Deps{Monitors: &testMonitorRepo{monitor: monitor}, States: &testStateRepo{}, Checkers: &testRegistry{}})
	result, err := runner.RunOnce(context.Background(), monitor.ID)
	if err != nil || result.MonitorID != uuid.Nil || result.Status != "" {
		t.Fatalf("RunOnce() = %#v, %v", result, err)
	}
}
