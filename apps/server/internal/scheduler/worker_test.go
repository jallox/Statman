package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"statman/apps/server/internal/domain"
	"statman/pkg/checkers"
)

type workerMonitorRepo struct {
	monitor *domain.Monitor
	err     error
}

func (*workerMonitorRepo) Create(context.Context, *domain.Monitor) error { return nil }
func (*workerMonitorRepo) Update(context.Context, *domain.Monitor) error { return nil }
func (*workerMonitorRepo) Delete(context.Context, uuid.UUID) error       { return nil }
func (r *workerMonitorRepo) Get(context.Context, uuid.UUID) (*domain.Monitor, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.monitor, nil
}
func (*workerMonitorRepo) List(context.Context, domain.MonitorFilter) ([]domain.Monitor, error) {
	return nil, nil
}
func (*workerMonitorRepo) ListDue(context.Context, time.Time, int) ([]domain.Monitor, error) {
	return nil, nil
}
func (*workerMonitorRepo) UpdateNextRun(context.Context, uuid.UUID, time.Time) error { return nil }

type fakeLocker struct {
	acquired bool
	err      error
	calls    int
	released bool
}

func (l *fakeLocker) TryLock(context.Context, uuid.UUID) (func(), bool, error) {
	l.calls++
	if l.err != nil {
		return nil, false, l.err
	}
	return func() { l.released = true }, l.acquired, nil
}

type failingStateRepo struct{}

func (*failingStateRepo) Get(context.Context, uuid.UUID) (*domain.MonitorState, error) {
	return nil, domain.ErrNotFound
}
func (*failingStateRepo) ApplyResult(context.Context, uuid.UUID, domain.CheckResult, int, int, *int) (domain.MonitorState, bool, error) {
	return domain.MonitorState{}, false, errors.New("write failed")
}

func enabledMonitor(checkerType string) *domain.Monitor {
	return &domain.Monitor{
		ID:                uuid.New(),
		Type:              domain.MonitorType(checkerType),
		Config:            json.RawMessage(`{}`),
		Enabled:           true,
		TimeoutMS:         1000,
		IntervalSeconds:   60,
		FailureThreshold:  1,
		RecoveryThreshold: 1,
	}
}

func runCheckWorker(t *testing.T, monitor *domain.Monitor, checker checkers.Checker, states domain.MonitorStateRepository, locker MonitorLocker) error {
	t.Helper()
	runner := NewRunner(Deps{
		Monitors: &workerMonitorRepo{monitor: monitor},
		States:   states,
		Checkers: &testRegistry{checker: checker},
	})
	worker := &checkMonitorWorker{
		monitors: &workerMonitorRepo{monitor: monitor},
		runner:   runner,
		lock:     locker,
	}
	return worker.Work(context.Background(), &river.Job[CheckMonitorArgs]{Args: CheckMonitorArgs{MonitorID: monitor.ID}})
}

func TestCheckMonitorWorkerSkipsDisabledMonitor(t *testing.T) {
	monitor := enabledMonitor("test")
	monitor.Enabled = false
	states := &testStateRepo{}
	locker := &fakeLocker{acquired: true}

	if err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusUp}}, states, locker); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.MonitorID != uuid.Nil {
		t.Fatalf("disabled monitor was persisted: %#v", states.result)
	}
	if locker.calls != 0 {
		t.Fatalf("locker was called for a disabled monitor")
	}
}

func TestCheckMonitorWorkerSkipsWhenLockNotAcquired(t *testing.T) {
	monitor := enabledMonitor("test")
	states := &testStateRepo{}
	locker := &fakeLocker{acquired: false}

	if err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusUp}}, states, locker); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.MonitorID != uuid.Nil {
		t.Fatalf("result persisted without lock: %#v", states.result)
	}
	if locker.released {
		t.Fatalf("release called without acquiring the lock")
	}
}

func TestCheckMonitorWorkerSkipsMissingMonitor(t *testing.T) {
	monitor := enabledMonitor("test")
	worker := &checkMonitorWorker{
		monitors: &workerMonitorRepo{err: domain.ErrNotFound},
		runner:   NewRunner(Deps{States: &testStateRepo{}, Checkers: &testRegistry{}}),
		lock:     &fakeLocker{acquired: true},
	}
	if err := worker.Work(context.Background(), &river.Job[CheckMonitorArgs]{Args: CheckMonitorArgs{MonitorID: monitor.ID}}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
}

func TestCheckMonitorWorkerReturnsLoadError(t *testing.T) {
	monitor := enabledMonitor("test")
	worker := &checkMonitorWorker{
		monitors: &workerMonitorRepo{err: errors.New("database down")},
		runner:   NewRunner(Deps{States: &testStateRepo{}, Checkers: &testRegistry{}}),
		lock:     &fakeLocker{acquired: true},
	}
	if err := worker.Work(context.Background(), &river.Job[CheckMonitorArgs]{Args: CheckMonitorArgs{MonitorID: monitor.ID}}); err == nil {
		t.Fatal("Work() error = nil, want error")
	}
}

func TestCheckMonitorWorkerPersistsUnknownOnInvalidConfig(t *testing.T) {
	monitor := enabledMonitor("test")
	states := &testStateRepo{}

	if err := runCheckWorker(t, monitor, testChecker{validateErr: errors.New("bad config")}, states, &fakeLocker{acquired: true}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.Status != domain.StatusUnknown || states.result.Error != "invalid_config" {
		t.Fatalf("persisted result = %#v", states.result)
	}
}

func TestCheckMonitorWorkerPersistsUnknownOnExecutionError(t *testing.T) {
	monitor := enabledMonitor("test")
	states := &testStateRepo{}

	if err := runCheckWorker(t, monitor, testChecker{err: errors.New("socket unavailable")}, states, &fakeLocker{acquired: true}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.Status != domain.StatusUnknown || states.result.Error != "execution_error" {
		t.Fatalf("persisted result = %#v", states.result)
	}
}

func TestCheckMonitorWorkerPersistsSuccessAndReleasesLock(t *testing.T) {
	monitor := enabledMonitor("test")
	states := &testStateRepo{}
	locker := &fakeLocker{acquired: true}

	err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusUp, Latency: 5 * time.Millisecond}}, states, locker)
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.Status != domain.StatusUp || states.result.LocationID != localLocationID {
		t.Fatalf("persisted result = %#v", states.result)
	}
	if !locker.released {
		t.Fatal("lock was not released")
	}
}

func TestCheckMonitorWorkerPersistsLegitimateDownResult(t *testing.T) {
	monitor := enabledMonitor("test")
	states := &testStateRepo{}

	err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusDown, Err: "timeout"}}, states, &fakeLocker{acquired: true})
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if states.result.Status != domain.StatusDown {
		t.Fatalf("persisted result = %#v", states.result)
	}
}

func TestCheckMonitorWorkerReturnsPersistenceErrorAndReleasesLock(t *testing.T) {
	monitor := enabledMonitor("test")
	locker := &fakeLocker{acquired: true}

	err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusUp}}, &failingStateRepo{}, locker)
	if err == nil {
		t.Fatal("Work() error = nil, want error")
	}
	if !locker.released {
		t.Fatal("lock was not released")
	}
}

func TestCheckMonitorWorkerReturnsLockError(t *testing.T) {
	monitor := enabledMonitor("test")
	locker := &fakeLocker{err: errors.New("lock backend down")}

	err := runCheckWorker(t, monitor, testChecker{result: checkers.Result{Status: checkers.StatusUp}}, &testStateRepo{}, locker)
	if err == nil {
		t.Fatal("Work() error = nil, want error")
	}
}
