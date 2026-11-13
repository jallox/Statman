package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/db"
)

type resultRepository struct {
	base
}

func (r *resultRepository) Insert(ctx context.Context, result *domain.CheckResult) error {
	if err := normalizeResultStatus(result, nil); err != nil {
		return fmt.Errorf("insert check result: %w", err)
	}
	if err := prepareResult(result); err != nil {
		return fmt.Errorf("insert check result: %w", err)
	}
	metadata, err := encodeMap(result.Metadata)
	if err != nil {
		return fmt.Errorf("insert check result: %w", err)
	}

	row, err := r.queries.InsertCheckResult(ctx, InsertCheckResultParams{
		MonitorID:  result.MonitorID,
		LocationID: result.LocationID,
		Status:     string(result.Status),
		LatencyMs:  toInt32(result.LatencyMS),
		Error:      result.Error,
		Metadata:   metadata,
		CheckedAt:  result.CheckedAt,
	})
	if err != nil {
		return fmt.Errorf("insert check result for monitor %s: %w", result.MonitorID, mapError(err))
	}
	*result = resultFromRow(row)
	return nil
}

func (r *resultRepository) ListByMonitor(ctx context.Context, monitorID uuid.UUID, from, to time.Time, limit int, cursor string) ([]domain.CheckResult, string, error) {
	cursorID, err := decodeIDCursor(cursor)
	if err != nil {
		return nil, "", err
	}

	if from.IsZero() {
		from = time.Unix(0, 0).UTC()
	}
	if to.IsZero() {
		to = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	}

	pageSize := clampLimit(limit)
	rows, err := r.queries.ListResultsByMonitor(ctx, ListResultsByMonitorParams{
		MonitorID: monitorID,
		From:      from.UTC(),
		To:        to.UTC(),
		CursorID:  cursorID,
		Limit:     pageSize + 1,
	})
	if err != nil {
		return nil, "", fmt.Errorf("list results for monitor %s: %w", monitorID, mapError(err))
	}

	nextCursor := ""
	if int32(len(rows)) > pageSize {
		rows = rows[:pageSize]
		nextCursor = EncodeIDCursor(rows[len(rows)-1].ID)
	}

	results := make([]domain.CheckResult, 0, len(rows))
	for _, row := range rows {
		results = append(results, resultFromRow(row))
	}
	return results, nextCursor, nil
}

func (r *resultRepository) DailyUptime(ctx context.Context, monitorID uuid.UUID, days int, now time.Time) ([]domain.UptimeDay, error) {
	if days <= 0 {
		return []domain.UptimeDay{}, nil
	}

	utcNow := now.UTC()
	today := time.Date(utcNow.Year(), utcNow.Month(), utcNow.Day(), 0, 0, 0, 0, time.UTC)
	from := today.AddDate(0, 0, -(days - 1))
	to := today.AddDate(0, 0, 1)

	rows, err := r.queries.DailyUptime(ctx, DailyUptimeParams{
		MonitorID: monitorID,
		From:      from,
		To:        to,
	})
	if err != nil {
		return nil, fmt.Errorf("daily uptime for monitor %s: %w", monitorID, mapError(err))
	}

	uptime := make([]domain.UptimeDay, 0, len(rows))
	for _, row := range rows {
		total := int32ToInt(row.TotalChecks)
		up := int32ToInt(row.UpChecks)
		percentage := 0.0
		if total > 0 {
			percentage = float64(up) / float64(total) * 100
		}
		uptime = append(uptime, domain.UptimeDay{
			Day:          row.Day.UTC(),
			UpChecks:     up,
			TotalChecks:  total,
			UptimePct:    percentage,
			AvgLatencyMS: row.AvgLatencyMs,
		})
	}
	return uptime, nil
}

func (r *resultRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := r.queries.DeleteOldResults(ctx, cutoff.UTC())
	if err != nil {
		return 0, fmt.Errorf("delete old check results: %w", mapError(err))
	}
	return deleted, nil
}

type stateRepository struct {
	base
}

func (r *stateRepository) Get(ctx context.Context, monitorID uuid.UUID) (*domain.MonitorState, error) {
	row, err := r.queries.GetMonitorState(ctx, monitorID)
	if err != nil {
		return nil, fmt.Errorf("get monitor state %s: %w", monitorID, mapError(err))
	}
	state := stateFromRow(row)
	return &state, nil
}

func (r *stateRepository) ApplyResult(ctx context.Context, monitorID uuid.UUID, result domain.CheckResult, failureThreshold, recoveryThreshold int, degradedLatencyMS *int) (domain.MonitorState, bool, error) {
	var state domain.MonitorState
	var statusChanged bool

	if failureThreshold < 1 || recoveryThreshold < 1 {
		return state, false, fmt.Errorf("%w: failure and recovery thresholds must be >= 1", domain.ErrValidation)
	}

	result.MonitorID = monitorID
	if err := normalizeResultStatus(&result, degradedLatencyMS); err != nil {
		return state, false, fmt.Errorf("apply check result: %w", err)
	}
	if err := prepareResult(&result); err != nil {
		return state, false, fmt.Errorf("apply check result: %w", err)
	}
	metadata, err := encodeMap(result.Metadata)
	if err != nil {
		return state, false, fmt.Errorf("apply check result: %w", err)
	}

	err = db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		row, err := r.queries.WithTx(tx).ApplyCheckResult(ctx, ApplyCheckResultParams{
			MonitorID:         monitorID,
			Status:            string(result.Status),
			RecoveryThreshold: toInt32(recoveryThreshold),
			FailureThreshold:  toInt32(failureThreshold),
			LocationID:        result.LocationID,
			LatencyMs:         toInt32(result.LatencyMS),
			Error:             result.Error,
			Metadata:          metadata,
			CheckedAt:         result.CheckedAt,
		})
		if err != nil {
			return mapError(err)
		}
		state = stateFromApplyRow(row)
		statusChanged = row.StatusChanged
		return nil
	})
	if err != nil {
		return domain.MonitorState{}, false, fmt.Errorf("apply check result for monitor %s: %w", monitorID, err)
	}
	return state, statusChanged, nil
}
