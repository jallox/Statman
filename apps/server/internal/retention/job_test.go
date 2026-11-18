package retention

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
)

type batchResults struct {
	remaining int64
	cutoff    time.Time
	calls     []int
	err       error
}

func (*batchResults) Insert(context.Context, *domain.CheckResult) error { return nil }
func (*batchResults) ListByMonitor(context.Context, uuid.UUID, time.Time, time.Time, int, string) ([]domain.CheckResult, string, error) {
	return nil, "", nil
}
func (*batchResults) DailyUptime(context.Context, uuid.UUID, int, time.Time) ([]domain.UptimeDay, error) {
	return nil, nil
}
func (*batchResults) DeleteOlderThan(context.Context, time.Time) (int64, error) {
	return 0, errors.New("batched delete should be used")
}
func (r *batchResults) DeleteOlderThanLimit(_ context.Context, cutoff time.Time, limit int) (int64, error) {
	r.cutoff = cutoff
	r.calls = append(r.calls, limit)
	if r.err != nil {
		return 0, r.err
	}
	deleted := int64(limit)
	if r.remaining < deleted {
		deleted = r.remaining
	}
	r.remaining -= deleted
	return deleted, nil
}

type singleResults struct {
	deleted int64
	cutoff  time.Time
	calls   int
	err     error
}

func (*singleResults) Insert(context.Context, *domain.CheckResult) error { return nil }
func (*singleResults) ListByMonitor(context.Context, uuid.UUID, time.Time, time.Time, int, string) ([]domain.CheckResult, string, error) {
	return nil, "", nil
}
func (*singleResults) DailyUptime(context.Context, uuid.UUID, int, time.Time) ([]domain.UptimeDay, error) {
	return nil, nil
}
func (r *singleResults) DeleteOlderThan(_ context.Context, cutoff time.Time) (int64, error) {
	r.calls++
	r.cutoff = cutoff
	return r.deleted, r.err
}

type fakeSessions struct {
	now     time.Time
	deleted int64
	calls   int
	err     error
}

func (*fakeSessions) Create(context.Context, *domain.Session) error { return nil }
func (*fakeSessions) GetByTokenHash(context.Context, string) (*domain.Session, error) {
	return nil, domain.ErrNotFound
}
func (*fakeSessions) Delete(context.Context, uuid.UUID) error { return nil }
func (r *fakeSessions) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	r.calls++
	r.now = now
	return r.deleted, r.err
}

type fakePolicies struct {
	days  int
	found bool
	err   error
	scope string
}

func (p *fakePolicies) RetentionDays(_ context.Context, scope string) (int, bool, error) {
	p.scope = scope
	return p.days, p.found, p.err
}

func TestRunDeletesResultsInBatchesAndExpiredSessions(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	results := &batchResults{remaining: 25}
	sessions := &fakeSessions{deleted: 4}
	job, err := New(Deps{
		Results:       results,
		Sessions:      sessions,
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
		BatchSize:     10,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sweep, err := job.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if sweep.RetentionDays != 30 || !sweep.Cutoff.Equal(now.AddDate(0, 0, -30)) {
		t.Fatalf("sweep = %#v", sweep)
	}
	if sweep.CheckResultsDeleted != 25 || sweep.SessionsDeleted != 4 {
		t.Fatalf("sweep = %#v", sweep)
	}
	if len(results.calls) != 3 {
		t.Fatalf("batch calls = %v, want 3", results.calls)
	}
	for _, limit := range results.calls {
		if limit != 10 {
			t.Fatalf("batch limit = %d, want 10", limit)
		}
	}
	if !results.cutoff.Equal(sweep.Cutoff) {
		t.Fatalf("results cutoff = %v, want %v", results.cutoff, sweep.Cutoff)
	}
	if sessions.calls != 1 || !sessions.now.Equal(now) {
		t.Fatalf("sessions calls = %d at %v", sessions.calls, sessions.now)
	}
}

func TestRunUsesPolicyOverride(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	results := &batchResults{}
	sessions := &fakeSessions{}
	policies := &fakePolicies{days: 7, found: true}
	job, err := New(Deps{
		Results:       results,
		Sessions:      sessions,
		Policies:      policies,
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sweep, err := job.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if policies.scope != ScopeCheckResults {
		t.Fatalf("policy scope = %q", policies.scope)
	}
	if sweep.RetentionDays != 7 || !sweep.Cutoff.Equal(now.AddDate(0, 0, -7)) {
		t.Fatalf("sweep = %#v", sweep)
	}
}

func TestRunFallsBackToConfiguredDays(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		policies *fakePolicies
	}{
		{"policy missing", &fakePolicies{found: false}},
		{"policy invalid", &fakePolicies{days: 0, found: true}},
		{"policy error", &fakePolicies{err: errors.New("repository unavailable")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			job, err := New(Deps{
				Results:       &batchResults{},
				Sessions:      &fakeSessions{},
				Policies:      test.policies,
				Clock:         clock.NewFakeClock(now),
				RetentionDays: 30,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			sweep, err := job.Run(context.Background())
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if sweep.RetentionDays != 30 {
				t.Fatalf("RetentionDays = %d, want 30", sweep.RetentionDays)
			}
		})
	}
}

func TestRunUsesSingleDeleteWhenBatchingUnavailable(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	results := &singleResults{deleted: 12}
	job, err := New(Deps{
		Results:       results,
		Sessions:      &fakeSessions{},
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sweep, err := job.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if results.calls != 1 || sweep.CheckResultsDeleted != 12 {
		t.Fatalf("calls = %d, sweep = %#v", results.calls, sweep)
	}
}

func TestRunReturnsResultDeleteError(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	results := &singleResults{err: errors.New("delete failed")}
	sessions := &fakeSessions{}
	job, err := New(Deps{
		Results:       results,
		Sessions:      sessions,
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := job.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want error")
	}
	if sessions.calls != 0 {
		t.Fatalf("sessions were deleted after result failure")
	}
}

func TestRunReturnsSessionDeleteError(t *testing.T) {
	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	sessions := &fakeSessions{err: errors.New("delete failed")}
	job, err := New(Deps{
		Results:       &batchResults{},
		Sessions:      sessions,
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := job.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want error")
	}
}

func TestNewValidatesDependencies(t *testing.T) {
	if _, err := New(Deps{}); err == nil {
		t.Fatal("New() without repositories error = nil")
	}
	if _, err := New(Deps{Results: &batchResults{}}); err == nil {
		t.Fatal("New() without sessions error = nil")
	}
	if _, err := New(Deps{Results: &batchResults{}, Sessions: &fakeSessions{}}); err == nil {
		t.Fatal("New() without retention days error = nil")
	}
}

func TestSweepArgsAndWorker(t *testing.T) {
	args := SweepArgs{}
	if args.Kind() != SweepKind || args.InsertOpts().MaxAttempts != maxSweepAttempts {
		t.Fatalf("args = %#v", args)
	}

	now := time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)
	results := &batchResults{}
	job, err := New(Deps{
		Results:       results,
		Sessions:      &fakeSessions{},
		Clock:         clock.NewFakeClock(now),
		RetentionDays: 30,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if job.PeriodicJob() == nil {
		t.Fatal("PeriodicJob() = nil")
	}
	if err := job.Worker().Work(context.Background(), &river.Job[SweepArgs]{Args: args}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if len(results.calls) == 0 {
		t.Fatal("worker did not run the sweep")
	}
}
