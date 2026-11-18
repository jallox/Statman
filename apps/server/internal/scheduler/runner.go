// Package scheduler executes monitor checks through the registered checker plugins.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/metrics"
	"statman/apps/server/internal/status"
	"statman/pkg/checkers"
)

const localLocationID = "local"

type Deps struct {
	Monitors  domain.MonitorRepository
	States    domain.MonitorStateRepository
	Checkers  checkers.Registry
	Clock     domain.Clock
	Publisher domain.StatusChangePublisher
	Metrics   *metrics.Metrics

	Pool              *pgxpool.Pool
	TickInterval      time.Duration
	Jitter            JitterFunc
	Logger            *slog.Logger
	MaxWorkers        int
	ExtraWorkers      []WorkerRegistrar
	ExtraPeriodicJobs []*river.PeriodicJob
}

// Runner runs one monitor using the same pipeline intended for scheduled and manual checks.
type Runner struct {
	monitors  domain.MonitorRepository
	states    domain.MonitorStateRepository
	checkers  checkers.Registry
	clock     domain.Clock
	publisher domain.StatusChangePublisher
	metrics   *metrics.Metrics
}

func NewRunner(deps Deps) *Runner {
	return &Runner{monitors: deps.Monitors, states: deps.States, checkers: deps.Checkers, clock: deps.Clock, publisher: deps.Publisher, metrics: deps.Metrics}
}

// RunOnce executes and persists a monitor result without changing its schedule.
func (r *Runner) RunOnce(ctx context.Context, monitorID uuid.UUID) (domain.CheckResult, error) {
	monitor, err := r.monitors.Get(ctx, monitorID)
	if err != nil {
		return domain.CheckResult{}, fmt.Errorf("get monitor %s: %w", monitorID, err)
	}
	return r.runMonitor(ctx, monitor)
}

func (r *Runner) runMonitor(ctx context.Context, monitor *domain.Monitor) (domain.CheckResult, error) {
	if monitor == nil {
		return domain.CheckResult{}, errors.New("monitor is nil")
	}
	if !monitor.Enabled {
		return domain.CheckResult{}, nil
	}
	checker, ok := r.checkers.Get(string(monitor.Type))
	if !ok {
		return r.persist(ctx, *monitor, domain.CheckResult{Status: domain.StatusUnknown, Error: "unknown_checker"})
	}
	if err := checker.Validate(monitor.Config); err != nil {
		return r.persist(ctx, *monitor, domain.CheckResult{Status: domain.StatusUnknown, Error: "invalid_config"})
	}

	checkCtx, cancel := context.WithTimeout(ctx, time.Duration(monitor.TimeoutMS)*time.Millisecond)
	defer cancel()
	checkResult, err := checker.Check(checkCtx, monitor.Config)
	if err != nil {
		return r.persist(ctx, *monitor, domain.CheckResult{Status: domain.StatusUnknown, Error: "execution_error"})
	}
	return r.persist(ctx, *monitor, status.NormalizeResult(checkResult))
}

func (r *Runner) persist(ctx context.Context, monitor domain.Monitor, result domain.CheckResult) (domain.CheckResult, error) {
	result.MonitorID = monitor.ID
	result.LocationID = localLocationID
	result.CheckedAt = r.now()
	if result.Metadata == nil {
		result.Metadata = map[string]any{}
	}
	previous, _ := r.states.Get(ctx, monitor.ID)
	state, changed, err := r.states.ApplyResult(ctx, monitor.ID, result, monitor.FailureThreshold, monitor.RecoveryThreshold, monitor.DegradedLatencyMS)
	if err != nil {
		return domain.CheckResult{}, fmt.Errorf("apply monitor result: %w", err)
	}
	if r.metrics != nil {
		r.metrics.ChecksTotal.WithLabelValues(string(monitor.Type), string(result.Status)).Inc()
		r.metrics.CheckDuration.WithLabelValues(string(monitor.Type)).Observe(float64(result.LatencyMS) / 1000)
	}
	if changed && r.publisher != nil {
		from := domain.StatusUnknown
		if previous != nil {
			from = previous.Status
		}
		_ = r.publisher.PublishStatusChange(ctx, domain.StatusChangeEvent{MonitorID: monitor.ID, From: from, To: state.Status, At: result.CheckedAt, Result: result})
	}
	return result, nil
}

func (r *Runner) now() time.Time {
	if r.clock == nil {
		return time.Now().UTC()
	}
	return r.clock.Now().UTC()
}
