package status

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

const (
	DefaultUptimeDays = 90
	MaxUptimeDays     = 365
)

// DailyUptime loads uptime data and fills absent UTC days with an explicit no-data value.
func DailyUptime(ctx context.Context, repository domain.CheckResultRepository, monitorID uuid.UUID, days int, now time.Time) ([]domain.UptimeDay, error) {
	if days == 0 {
		days = DefaultUptimeDays
	}
	if days < 1 || days > MaxUptimeDays {
		return nil, fmt.Errorf("uptime days must be between 1 and %d", MaxUptimeDays)
	}
	loaded, err := repository.DailyUptime(ctx, monitorID, days, now)
	if err != nil {
		return nil, fmt.Errorf("load daily uptime: %w", err)
	}
	byDay := make(map[time.Time]domain.UptimeDay, len(loaded))
	for _, day := range loaded {
		day.Day = midnightUTC(day.Day)
		day.UptimePct = roundPercentage(day.UptimePct)
		byDay[day.Day] = day
	}
	today := midnightUTC(now)
	uptime := make([]domain.UptimeDay, 0, days)
	for offset := days - 1; offset >= 0; offset-- {
		day := today.AddDate(0, 0, -offset)
		if value, ok := byDay[day]; ok {
			uptime = append(uptime, value)
			continue
		}
		uptime = append(uptime, domain.UptimeDay{Day: day})
	}
	return uptime, nil
}

func midnightUTC(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

func roundPercentage(value float64) float64 { return math.Round(value*100) / 100 }
