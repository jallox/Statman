package scheduler

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCheckMonitorArgs(t *testing.T) {
	args := CheckMonitorArgs{MonitorID: uuid.New(), ScheduledAt: time.Now().UTC()}
	if args.Kind() != CheckMonitorKind {
		t.Fatalf("Kind() = %q", args.Kind())
	}

	opts := args.InsertOpts()
	if !opts.UniqueOpts.ByArgs {
		t.Fatalf("InsertOpts().UniqueOpts.ByArgs = false")
	}
	if opts.UniqueOpts.ByPeriod != 0 || opts.UniqueOpts.ByQueue {
		t.Fatalf("InsertOpts().UniqueOpts = %#v", opts.UniqueOpts)
	}
	if opts.MaxAttempts != maxJobAttempts {
		t.Fatalf("InsertOpts().MaxAttempts = %d", opts.MaxAttempts)
	}

	typ := reflect.TypeOf(args)
	for _, fieldName := range []string{"MonitorID", "ScheduledAt"} {
		field, ok := typ.FieldByName(fieldName)
		if !ok {
			t.Fatalf("missing field %s", fieldName)
		}
		if field.Tag.Get("river") != "unique" {
			t.Fatalf("field %s is not part of the unique key", fieldName)
		}
	}
}

func TestScheduleTickArgs(t *testing.T) {
	args := ScheduleTickArgs{}
	if args.Kind() != ScheduleTickKind {
		t.Fatalf("Kind() = %q", args.Kind())
	}
	if args.InsertOpts().MaxAttempts != maxJobAttempts {
		t.Fatalf("InsertOpts().MaxAttempts = %d", args.InsertOpts().MaxAttempts)
	}
}
