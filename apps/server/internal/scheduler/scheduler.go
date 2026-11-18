package scheduler

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
)

const (
	DefaultTickInterval = 5 * time.Second
	DefaultMaxWorkers   = 10

	dueMonitorsLimit = 500
	tickJobID        = "statman_schedule_tick"
)

type JitterFunc func(interval time.Duration) time.Duration

type WorkerRegistrar func(workers *river.Workers) error

type Enqueuer interface {
	Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Scheduler owns the River client that enqueues and executes monitor checks.
type Scheduler struct {
	client *river.Client[pgx.Tx]

	monitors domain.MonitorRepository
	enqueuer Enqueuer
	clock    domain.Clock
	tick     time.Duration
	jitter   JitterFunc
	logger   *slog.Logger
}

// New builds the River client and registers the check and tick workers.
func New(deps Deps) (*Scheduler, error) {
	if deps.Pool == nil {
		return nil, errors.New("scheduler: database pool is required")
	}
	if deps.Monitors == nil {
		return nil, errors.New("scheduler: monitor repository is required")
	}
	if deps.States == nil {
		return nil, errors.New("scheduler: monitor state repository is required")
	}
	if deps.Checkers == nil {
		return nil, errors.New("scheduler: checker registry is required")
	}

	tick := deps.TickInterval
	if tick <= 0 {
		tick = DefaultTickInterval
	}
	maxWorkers := deps.MaxWorkers
	if maxWorkers <= 0 {
		maxWorkers = DefaultMaxWorkers
	}
	schedulerClock := deps.Clock
	if schedulerClock == nil {
		schedulerClock = clock.SystemClock{}
	}
	jitter := deps.Jitter
	if jitter == nil {
		jitter = randomJitter
	}

	s := &Scheduler{
		monitors: deps.Monitors,
		clock:    schedulerClock,
		tick:     tick,
		jitter:   jitter,
		logger:   deps.Logger,
	}

	workers := river.NewWorkers()
	checkWorker := &checkMonitorWorker{monitors: deps.Monitors, runner: NewRunner(deps), lock: newAdvisoryLocker(deps.Pool)}
	if err := river.AddWorkerSafely(workers, checkWorker); err != nil {
		return nil, fmt.Errorf("register check monitor worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &scheduleTickWorker{scheduler: s}); err != nil {
		return nil, fmt.Errorf("register schedule tick worker: %w", err)
	}
	for _, register := range deps.ExtraWorkers {
		if register == nil {
			continue
		}
		if err := register(workers); err != nil {
			return nil, fmt.Errorf("register additional worker: %w", err)
		}
	}

	periodicJobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(tick),
			func() (river.JobArgs, *river.InsertOpts) { return ScheduleTickArgs{}, nil },
			&river.PeriodicJobOpts{ID: tickJobID, RunOnStart: true},
		),
	}
	periodicJobs = append(periodicJobs, deps.ExtraPeriodicJobs...)

	client, err := river.NewClient[pgx.Tx](riverpgxv5.New(deps.Pool), &river.Config{
		Logger:       deps.Logger,
		Queues:       map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}},
		Workers:      workers,
		PeriodicJobs: periodicJobs,
		MaxAttempts:  maxJobAttempts,
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	s.client = client
	s.enqueuer = client
	return s, nil
}

// Start starts the River client and the periodic scheduling loop.
func (s *Scheduler) Start(ctx context.Context) error {
	if s == nil || s.client == nil {
		return nil
	}
	if err := s.client.Start(ctx); err != nil {
		return fmt.Errorf("start scheduler: %w", err)
	}
	return nil
}

// Stop gracefully shuts down the River client.
func (s *Scheduler) Stop(ctx context.Context) error {
	if s == nil || s.client == nil {
		return nil
	}
	if err := s.client.Stop(ctx); err != nil {
		return fmt.Errorf("stop scheduler: %w", err)
	}
	return nil
}

func (s *Scheduler) Client() *river.Client[pgx.Tx] {
	if s == nil {
		return nil
	}
	return s.client
}

func (s *Scheduler) scheduleOnce(ctx context.Context) error {
	now := s.clock.Now().UTC()
	monitors, err := s.monitors.ListDue(ctx, now, dueMonitorsLimit)
	if err != nil {
		return fmt.Errorf("list due monitors: %w", err)
	}

	for _, monitor := range monitors {
		if !monitor.Enabled {
			continue
		}
		args := CheckMonitorArgs{MonitorID: monitor.ID, ScheduledAt: now}
		if _, err := s.enqueuer.Insert(ctx, args, nil); err != nil {
			s.warn("failed to enqueue monitor check", monitor.ID, err)
			continue
		}

		interval := s.interval(monitor)
		next := now.Add(interval).Add(s.addJitter(interval))
		if err := s.monitors.UpdateNextRun(ctx, monitor.ID, next); err != nil {
			s.warn("failed to update monitor next run", monitor.ID, err)
		}
	}
	return nil
}

func (s *Scheduler) interval(monitor domain.Monitor) time.Duration {
	interval := time.Duration(monitor.IntervalSeconds) * time.Second
	if interval <= 0 {
		return s.tick
	}
	return interval
}

func (s *Scheduler) addJitter(interval time.Duration) time.Duration {
	if s.jitter == nil {
		return 0
	}
	return s.jitter(interval)
}

func (s *Scheduler) warn(message string, monitorID any, err error) {
	if s.logger == nil {
		return
	}
	s.logger.Warn(message, slog.String("monitor_id", fmt.Sprint(monitorID)), slog.String("error", err.Error()))
}

func randomJitter(interval time.Duration) time.Duration {
	maximum := interval / 10
	if maximum <= 0 {
		return 0
	}
	value, err := rand.Int(rand.Reader, big.NewInt(int64(maximum)+1))
	if err != nil {
		return 0
	}
	return time.Duration(value.Int64())
}
