package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"statman/apps/server/internal/domain"
)

const (
	SweepKind = "retention_sweep"

	ScopeCheckResults = "check_results"

	DefaultBatchSize = 10_000
	SweepInterval    = 24 * time.Hour
	sweepJobID       = "statman_retention_sweep"
	maxSweepAttempts = 3
)

// PolicyRepository provides per-scope retention days when a store adapter is available.
type PolicyRepository interface {
	RetentionDays(ctx context.Context, scope string) (days int, found bool, err error)
}

// BatchDeleter optionally lets the store delete old results in bounded batches.
type BatchDeleter interface {
	DeleteOlderThanLimit(ctx context.Context, cutoff time.Time, limit int) (int64, error)
}

type Deps struct {
	Results       domain.CheckResultRepository
	Sessions      domain.SessionRepository
	Policies      PolicyRepository
	Clock         domain.Clock
	RetentionDays int
	BatchSize     int
	Logger        *slog.Logger
}

type SweepResult struct {
	RetentionDays       int
	Cutoff              time.Time
	CheckResultsDeleted int64
	SessionsDeleted     int64
	Duration            time.Duration
}

type Job struct {
	results       domain.CheckResultRepository
	sessions      domain.SessionRepository
	policies      PolicyRepository
	clock         domain.Clock
	retentionDays int
	batchSize     int
	logger        *slog.Logger
}

// New builds a retention sweep that callers can run directly or register as a River job.
func New(deps Deps) (*Job, error) {
	if deps.Results == nil {
		return nil, errors.New("retention: result repository is required")
	}
	if deps.Sessions == nil {
		return nil, errors.New("retention: session repository is required")
	}
	if deps.RetentionDays <= 0 {
		return nil, errors.New("retention: retention days must be positive")
	}

	batchSize := deps.BatchSize
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	clock := deps.Clock
	if clock == nil {
		clock = systemClock{}
	}

	return &Job{
		results:       deps.Results,
		sessions:      deps.Sessions,
		policies:      deps.Policies,
		clock:         clock,
		retentionDays: deps.RetentionDays,
		batchSize:     batchSize,
		logger:        deps.Logger,
	}, nil
}

// Run deletes expired check results and sessions once.
func (j *Job) Run(ctx context.Context) (SweepResult, error) {
	started := j.clock.Now().UTC()
	days := j.retentionDays
	if j.policies != nil {
		policyDays, found, err := j.policies.RetentionDays(ctx, ScopeCheckResults)
		if err != nil {
			j.warn("failed to load retention policy; using configured days", err)
		} else if found && policyDays > 0 {
			days = policyDays
		}
	}

	cutoff := started.AddDate(0, 0, -days)
	result := SweepResult{RetentionDays: days, Cutoff: cutoff}

	deleted, err := j.deleteResults(ctx, cutoff)
	result.CheckResultsDeleted = deleted
	if err != nil {
		result.Duration = j.clock.Now().UTC().Sub(started)
		return result, fmt.Errorf("delete expired check results: %w", err)
	}

	sessions, err := j.sessions.DeleteExpired(ctx, started)
	result.SessionsDeleted = sessions
	result.Duration = j.clock.Now().UTC().Sub(started)
	if err != nil {
		return result, fmt.Errorf("delete expired sessions: %w", err)
	}

	j.info("retention sweep completed", result)
	return result, nil
}

func (j *Job) deleteResults(ctx context.Context, cutoff time.Time) (int64, error) {
	batcher, ok := j.results.(BatchDeleter)
	if !ok {
		return j.results.DeleteOlderThan(ctx, cutoff)
	}

	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		deleted, err := batcher.DeleteOlderThanLimit(ctx, cutoff, j.batchSize)
		total += deleted
		if err != nil {
			return total, err
		}
		if deleted < int64(j.batchSize) {
			return total, nil
		}
	}
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return SweepKind }

func (SweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: maxSweepAttempts}
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]

	job *Job
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.job.Run(ctx)
	return err
}

func (j *Job) Worker() river.Worker[SweepArgs] {
	return &sweepWorker{job: j}
}

func (j *Job) PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(SweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: sweepJobID},
	)
}

func (j *Job) warn(message string, err error) {
	if j.logger == nil {
		return
	}
	j.logger.Warn(message, slog.String("error", err.Error()))
}

func (j *Job) info(message string, result SweepResult) {
	if j.logger == nil {
		return
	}
	j.logger.Info(message,
		slog.Int("retention_days", result.RetentionDays),
		slog.Int64("check_results_deleted", result.CheckResultsDeleted),
		slog.Int64("sessions_deleted", result.SessionsDeleted),
		slog.Duration("duration", result.Duration),
	)
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }
