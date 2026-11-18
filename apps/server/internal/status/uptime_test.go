package status

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

type fakeResults struct{ values []domain.UptimeDay }

func (*fakeResults) Insert(context.Context, *domain.CheckResult) error { return nil }
func (*fakeResults) ListByMonitor(context.Context, uuid.UUID, time.Time, time.Time, int, string) ([]domain.CheckResult, string, error) {
	return nil, "", nil
}
func (r *fakeResults) DailyUptime(context.Context, uuid.UUID, int, time.Time) ([]domain.UptimeDay, error) {
	return r.values, nil
}
func (*fakeResults) DeleteOlderThan(context.Context, time.Time) (int64, error) { return 0, nil }

func TestDailyUptimeFillsMissingDays(t *testing.T) {
	now := time.Date(2026, 2, 3, 12, 0, 0, 0, time.FixedZone("CET", 3600))
	repo := &fakeResults{values: []domain.UptimeDay{{Day: time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC), UptimePct: 99.999}}}
	values, err := DailyUptime(context.Background(), repo, uuid.New(), 3, now)
	if err != nil {
		t.Fatalf("DailyUptime: %v", err)
	}
	if len(values) != 3 || values[0].Day.Day() != 1 || values[1].UptimePct != 100 || values[2].TotalChecks != 0 {
		t.Errorf("values = %#v", values)
	}
}
