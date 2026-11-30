package scheduler

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"statman/apps/server/internal/domain"
)

const unlockTimeout = 5 * time.Second

type MonitorLocker interface {
	TryLock(ctx context.Context, monitorID uuid.UUID) (release func(), acquired bool, err error)
}

type checkMonitorWorker struct {
	river.WorkerDefaults[CheckMonitorArgs]

	monitors domain.MonitorRepository
	runner   *Runner
	lock     MonitorLocker
}

func (w *checkMonitorWorker) Work(ctx context.Context, job *river.Job[CheckMonitorArgs]) error {
	if job == nil {
		return nil
	}
	monitor, err := w.monitors.Get(ctx, job.Args.MonitorID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load monitor %s: %w", job.Args.MonitorID, err)
	}
	if !monitor.Enabled {
		return nil
	}

	if w.lock != nil {
		release, acquired, err := w.lock.TryLock(ctx, monitor.ID)
		if err != nil {
			return fmt.Errorf("lock monitor %s: %w", monitor.ID, err)
		}
		if !acquired {
			return nil
		}
		if release != nil {
			defer release()
		}
	}

	if _, err := w.runner.runMonitor(ctx, monitor); err != nil {
		return fmt.Errorf("check monitor %s: %w", monitor.ID, err)
	}
	return nil
}

type scheduleTickWorker struct {
	river.WorkerDefaults[ScheduleTickArgs]

	scheduler *Scheduler
}

func (w *scheduleTickWorker) Work(ctx context.Context, _ *river.Job[ScheduleTickArgs]) error {
	return w.scheduler.scheduleOnce(ctx)
}

type advisoryLocker struct {
	pool *pgxpool.Pool
}

func newAdvisoryLocker(pool *pgxpool.Pool) *advisoryLocker {
	return &advisoryLocker{pool: pool}
}

func (l *advisoryLocker) TryLock(ctx context.Context, monitorID uuid.UUID) (func(), bool, error) {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquire connection: %w", err)
	}

	key := advisoryKey(monitorID)
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&locked); err != nil {
		conn.Release()
		return nil, false, fmt.Errorf("try advisory lock: %w", err)
	}
	if !locked {
		conn.Release()
		return nil, false, nil
	}

	var once sync.Once
	release := func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), unlockTimeout)
			defer cancel()
			_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", key)
			conn.Release()
		})
	}
	return release, true, nil
}

func advisoryKey(monitorID uuid.UUID) int64 {
	// pg_advisory_lock takes a bigint; only the bit pattern needs to be stable
	// and unique per monitor, so wrapping into the negative range is fine.
	return int64(binary.BigEndian.Uint64(monitorID[:8])) // #nosec G115 -- opaque lock key, sign doesn't matter.
}
