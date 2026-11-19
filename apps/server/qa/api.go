//go:build integration

package qa

import (
	"time"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
	"statman/apps/server/internal/retention"
	"statman/apps/server/internal/scheduler"
	"statman/pkg/checkers"
)

// Domain aliases keep tests/integration free of internal imports while still
// using the real contract types.
type (
	Monitor               = domain.Monitor
	MonitorType           = domain.MonitorType
	CheckResult           = domain.CheckResult
	MonitorState          = domain.MonitorState
	MonitorStatus         = domain.MonitorStatus
	MonitorGroup          = domain.MonitorGroup
	StatusPage            = domain.StatusPage
	StatusPageConfig      = domain.StatusPageConfig
	StatusPageComponent   = domain.StatusPageComponent
	WorkspaceSettings     = domain.WorkspaceSettings
	SessionRecord         = domain.Session
	CheckResultRepository = domain.CheckResultRepository
	SessionRepository     = domain.SessionRepository
)

// Monitor status values.
const (
	StatusUnknown  = domain.StatusUnknown
	StatusUp       = domain.StatusUp
	StatusDegraded = domain.StatusDegraded
	StatusDown     = domain.StatusDown
)

// Monitor types.
const (
	MonitorTypeHTTP = domain.MonitorTypeHTTP
	MonitorTypeTCP  = domain.MonitorTypeTCP
	MonitorTypeICMP = domain.MonitorTypeICMP
)

// ErrNotFound mirrors domain.ErrNotFound for assertions.
var ErrNotFound = domain.ErrNotFound

// Checker aliases expose the plugin contract without importing pkg/checkers.
type (
	Checker  = checkers.Checker
	Registry = checkers.Registry
	Result   = checkers.Result
)

// Checker result values.
const (
	CheckStatusUp       = checkers.StatusUp
	CheckStatusDegraded = checkers.StatusDegraded
	CheckStatusDown     = checkers.StatusDown
)

// FakeClock is a deterministic domain clock.
type FakeClock = clock.FakeClock

// NewFakeClock creates a deterministic clock at the given instant.
func NewFakeClock(now time.Time) *FakeClock {
	return clock.NewFakeClock(now)
}

// NewEmptyRegistry creates a registry without built-in checkers.
func NewEmptyRegistry() Registry {
	return checkers.NewEmptyRegistry()
}

// Runner is the scheduler manual-check pipeline.
type Runner = scheduler.Runner

// NewRunnerFor builds a runner over an isolated database with the given
// registry and clock.
func NewRunnerFor(database *TestDB, registry Registry, domainClock domain.Clock) *Runner {
	return scheduler.NewRunner(scheduler.Deps{
		Monitors: database.Repos.Monitors,
		States:   database.Repos.States,
		Checkers: registry,
		Clock:    domainClock,
	})
}

// BatchDeleter is the optional bounded deletion contract used by retention.
type BatchDeleter = retention.BatchDeleter

// RetentionJob is the retention sweep job.
type RetentionJob = retention.Job

// RetentionDeps configures a retention sweep.
type RetentionDeps struct {
	Results       CheckResultRepository
	Sessions      SessionRepository
	Clock         domain.Clock
	RetentionDays int
	BatchSize     int
}

// NewRetention builds a retention sweep for integration tests.
func NewRetention(deps RetentionDeps) (*RetentionJob, error) {
	return retention.New(retention.Deps{
		Results:       deps.Results,
		Sessions:      deps.Sessions,
		Clock:         deps.Clock,
		RetentionDays: deps.RetentionDays,
		BatchSize:     deps.BatchSize,
	})
}
