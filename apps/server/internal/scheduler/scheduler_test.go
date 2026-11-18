package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
)

type dueMonitorRepo struct {
	monitors  []domain.Monitor
	listErr   error
	updateErr error
	dueNow    time.Time
	dueLimit  int
	updates   map[uuid.UUID]time.Time
}

func (*dueMonitorRepo) Create(context.Context, *domain.Monitor) error { return nil }
func (*dueMonitorRepo) Update(context.Context, *domain.Monitor) error { return nil }
func (*dueMonitorRepo) Delete(context.Context, uuid.UUID) error       { return nil }
func (*dueMonitorRepo) Get(context.Context, uuid.UUID) (*domain.Monitor, error) {
	return nil, domain.ErrNotFound
}
func (*dueMonitorRepo) List(context.Context, domain.MonitorFilter) ([]domain.Monitor, error) {
	return nil, nil
}
func (r *dueMonitorRepo) ListDue(_ context.Context, now time.Time, limit int) ([]domain.Monitor, error) {
	r.dueNow = now
	r.dueLimit = limit
	return r.monitors, r.listErr
}
func (r *dueMonitorRepo) UpdateNextRun(_ context.Context, id uuid.UUID, next time.Time) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	if r.updates == nil {
		r.updates = map[uuid.UUID]time.Time{}
	}
	r.updates[id] = next
	return nil
}

type insertedJob struct {
	args river.JobArgs
	opts *river.InsertOpts
}

type fakeEnqueuer struct {
	inserted []insertedJob
	failFor  map[uuid.UUID]error
}

func (e *fakeEnqueuer) Insert(_ context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	if checkArgs, ok := args.(CheckMonitorArgs); ok {
		if err := e.failFor[checkArgs.MonitorID]; err != nil {
			return nil, err
		}
	}
	e.inserted = append(e.inserted, insertedJob{args: args, opts: opts})
	return &rivertype.JobInsertResult{}, nil
}

func TestScheduleOnceEnqueuesDueMonitorsAndSchedulesNextRun(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	firstID, secondID, disabledID := uuid.New(), uuid.New(), uuid.New()
	repo := &dueMonitorRepo{monitors: []domain.Monitor{
		{ID: firstID, Enabled: true, IntervalSeconds: 60},
		{ID: secondID, Enabled: true, IntervalSeconds: 30},
		{ID: disabledID, Enabled: false, IntervalSeconds: 15},
	}}
	enqueuer := &fakeEnqueuer{}
	scheduler := &Scheduler{
		monitors: repo,
		enqueuer: enqueuer,
		clock:    clock.NewFakeClock(now),
		tick:     5 * time.Second,
		jitter:   func(interval time.Duration) time.Duration { return interval / 10 },
	}

	if err := scheduler.scheduleOnce(context.Background()); err != nil {
		t.Fatalf("scheduleOnce() error = %v", err)
	}
	if !repo.dueNow.Equal(now) || repo.dueLimit != dueMonitorsLimit {
		t.Fatalf("ListDue(now=%v, limit=%d)", repo.dueNow, repo.dueLimit)
	}
	if len(enqueuer.inserted) != 2 {
		t.Fatalf("enqueued %d jobs, want 2", len(enqueuer.inserted))
	}
	for _, inserted := range enqueuer.inserted {
		args, ok := inserted.args.(CheckMonitorArgs)
		if !ok {
			t.Fatalf("unexpected args type %T", inserted.args)
		}
		if !args.ScheduledAt.Equal(now) {
			t.Fatalf("ScheduledAt = %v, want %v", args.ScheduledAt, now)
		}
		if args.MonitorID == disabledID {
			t.Fatalf("disabled monitor was enqueued")
		}
	}
	if got := repo.updates[firstID]; !got.Equal(now.Add(66 * time.Second)) {
		t.Fatalf("first next run = %v", got)
	}
	if got := repo.updates[secondID]; !got.Equal(now.Add(33 * time.Second)) {
		t.Fatalf("second next run = %v", got)
	}
	if _, ok := repo.updates[disabledID]; ok {
		t.Fatalf("disabled monitor next run was updated")
	}
}

func TestScheduleOnceContinuesAfterEnqueueFailure(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	failingID, workingID := uuid.New(), uuid.New()
	repo := &dueMonitorRepo{monitors: []domain.Monitor{
		{ID: failingID, Enabled: true, IntervalSeconds: 60},
		{ID: workingID, Enabled: true, IntervalSeconds: 60},
	}}
	enqueuer := &fakeEnqueuer{failFor: map[uuid.UUID]error{failingID: errors.New("queue unavailable")}}
	scheduler := &Scheduler{
		monitors: repo,
		enqueuer: enqueuer,
		clock:    clock.NewFakeClock(now),
		tick:     5 * time.Second,
		jitter:   func(time.Duration) time.Duration { return 0 },
	}

	if err := scheduler.scheduleOnce(context.Background()); err != nil {
		t.Fatalf("scheduleOnce() error = %v", err)
	}
	if len(enqueuer.inserted) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(enqueuer.inserted))
	}
	if _, ok := repo.updates[failingID]; ok {
		t.Fatalf("next run was updated after enqueue failure")
	}
	if got := repo.updates[workingID]; !got.Equal(now.Add(60 * time.Second)) {
		t.Fatalf("working next run = %v", got)
	}
}

func TestScheduleOnceReturnsListError(t *testing.T) {
	repo := &dueMonitorRepo{listErr: errors.New("database down")}
	scheduler := &Scheduler{
		monitors: repo,
		enqueuer: &fakeEnqueuer{},
		clock:    clock.NewFakeClock(time.Now()),
		tick:     5 * time.Second,
	}
	if err := scheduler.scheduleOnce(context.Background()); err == nil {
		t.Fatal("scheduleOnce() error = nil, want error")
	}
}

func TestScheduleOnceKeepsGoingWhenNextRunUpdateFails(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &dueMonitorRepo{
		monitors:  []domain.Monitor{{ID: uuid.New(), Enabled: true, IntervalSeconds: 60}},
		updateErr: errors.New("write failed"),
	}
	enqueuer := &fakeEnqueuer{}
	scheduler := &Scheduler{
		monitors: repo,
		enqueuer: enqueuer,
		clock:    clock.NewFakeClock(now),
		tick:     5 * time.Second,
		jitter:   func(time.Duration) time.Duration { return 0 },
	}
	if err := scheduler.scheduleOnce(context.Background()); err != nil {
		t.Fatalf("scheduleOnce() error = %v", err)
	}
	if len(enqueuer.inserted) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(enqueuer.inserted))
	}
}

func TestRandomJitterIsWithinTenPercent(t *testing.T) {
	interval := time.Second
	maximum := interval / 10
	for i := 0; i < 200; i++ {
		value := randomJitter(interval)
		if value < 0 || value > maximum {
			t.Fatalf("randomJitter(%v) = %v, want [0, %v]", interval, value, maximum)
		}
	}
	if got := randomJitter(0); got != 0 {
		t.Fatalf("randomJitter(0) = %v, want 0", got)
	}
}

func TestNewRequiresPool(t *testing.T) {
	if _, err := New(Deps{}); err == nil {
		t.Fatal("New() error = nil, want error")
	}
}
