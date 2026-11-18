package scheduler

import (
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

const (
	CheckMonitorKind = "check_monitor"
	ScheduleTickKind = "schedule_tick"

	maxJobAttempts = 3
)

type CheckMonitorArgs struct {
	MonitorID   uuid.UUID `json:"monitor_id" river:"unique"`
	ScheduledAt time.Time `json:"scheduled_at" river:"unique"`
}

func (CheckMonitorArgs) Kind() string { return CheckMonitorKind }

func (CheckMonitorArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: maxJobAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

type ScheduleTickArgs struct{}

func (ScheduleTickArgs) Kind() string { return ScheduleTickKind }

func (ScheduleTickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: maxJobAttempts}
}
