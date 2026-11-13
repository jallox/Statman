package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/db"
)

type monitorRepository struct {
	base
}

func (r *monitorRepository) resolveCursor(ctx context.Context, value string) (*time.Time, *uuid.UUID, error) {
	cursor, err := decodePageCursor(value)
	if err != nil {
		return nil, nil, err
	}
	if cursor == nil {
		return nil, nil, nil
	}

	createdAt := cursor.CreatedAt
	if createdAt.IsZero() {
		row, err := r.queries.GetMonitor(ctx, cursor.ID)
		if err != nil {
			mapped := mapError(err)
			if errors.Is(mapped, domain.ErrNotFound) {
				return nil, nil, fmt.Errorf("%w: cursor monitor not found", domain.ErrValidation)
			}
			return nil, nil, mapped
		}
		createdAt = row.CreatedAt
	}
	return &createdAt, &cursor.ID, nil
}

func (r *monitorRepository) Create(ctx context.Context, monitor *domain.Monitor) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		queries := r.queries.WithTx(tx)
		row, err := queries.CreateMonitor(ctx, monitorToCreateParams(*monitor))
		if err != nil {
			return mapError(err)
		}
		if _, err := queries.EnsureMonitorState(ctx, row.ID); err != nil {
			return mapError(err)
		}
		applyMonitorRow(monitor, row)
		return nil
	})
	if err != nil {
		return fmt.Errorf("create monitor: %w", err)
	}
	return nil
}

func (r *monitorRepository) Update(ctx context.Context, monitor *domain.Monitor) error {
	row, err := r.queries.UpdateMonitor(ctx, monitorToUpdateParams(*monitor))
	if err != nil {
		return fmt.Errorf("update monitor %s: %w", monitor.ID, mapError(err))
	}
	applyMonitorRow(monitor, row)
	return nil
}

func (r *monitorRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteMonitor(ctx, id)
	if err != nil {
		return fmt.Errorf("delete monitor %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete monitor "+id.String())
}

func (r *monitorRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Monitor, error) {
	row, err := r.queries.GetMonitor(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get monitor %s: %w", id, mapError(err))
	}
	monitor := monitorFromRow(row)
	return &monitor, nil
}

func (r *monitorRepository) List(ctx context.Context, filter domain.MonitorFilter) ([]domain.Monitor, error) {
	cursorCreatedAt, cursorID, err := r.resolveCursor(ctx, filter.Cursor)
	if err != nil {
		return nil, err
	}

	var monitorType *string
	if filter.Type != nil {
		value := string(*filter.Type)
		monitorType = &value
	}
	var query *string
	if filter.Query != "" {
		value := filter.Query
		query = &value
	}

	rows, err := r.queries.ListMonitors(ctx, ListMonitorsParams{
		GroupID:         filter.GroupID,
		Enabled:         filter.Enabled,
		MonitorType:     monitorType,
		Query:           query,
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		Limit:           clampLimit(filter.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", mapError(err))
	}

	monitors := make([]domain.Monitor, 0, len(rows))
	for _, row := range rows {
		monitors = append(monitors, monitorFromRow(row))
	}
	return monitors, nil
}

func (r *monitorRepository) ListDue(ctx context.Context, now time.Time, limit int) ([]domain.Monitor, error) {
	rows, err := r.queries.ListDueMonitors(ctx, ListDueMonitorsParams{
		Now:   now.UTC(),
		Limit: clampLimit(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list due monitors: %w", mapError(err))
	}

	monitors := make([]domain.Monitor, 0, len(rows))
	for _, row := range rows {
		monitors = append(monitors, monitorFromRow(row))
	}
	return monitors, nil
}

func (r *monitorRepository) UpdateNextRun(ctx context.Context, id uuid.UUID, next time.Time) error {
	affected, err := r.queries.UpdateMonitorNextRun(ctx, UpdateMonitorNextRunParams{
		NextRunAt: next.UTC(),
		ID:        id,
	})
	if err != nil {
		return fmt.Errorf("update monitor next run %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "update monitor next run "+id.String())
}

type groupRepository struct {
	base
}

func (r *groupRepository) Create(ctx context.Context, group *domain.MonitorGroup) error {
	row, err := r.queries.CreateGroup(ctx, CreateGroupParams{
		Name:        group.Name,
		Description: group.Description,
		SortOrder:   toInt32(group.SortOrder),
	})
	if err != nil {
		return fmt.Errorf("create monitor group: %w", mapError(err))
	}
	*group = groupFromRow(row)
	return nil
}

func (r *groupRepository) Update(ctx context.Context, group *domain.MonitorGroup) error {
	row, err := r.queries.UpdateGroup(ctx, UpdateGroupParams{
		Name:        group.Name,
		Description: group.Description,
		SortOrder:   toInt32(group.SortOrder),
		ID:          group.ID,
	})
	if err != nil {
		return fmt.Errorf("update monitor group %s: %w", group.ID, mapError(err))
	}
	*group = groupFromRow(row)
	return nil
}

func (r *groupRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteGroup(ctx, id)
	if err != nil {
		return fmt.Errorf("delete monitor group %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete monitor group "+id.String())
}

func (r *groupRepository) Get(ctx context.Context, id uuid.UUID) (*domain.MonitorGroup, error) {
	row, err := r.queries.GetGroup(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get monitor group %s: %w", id, mapError(err))
	}
	group := groupFromRow(row)
	return &group, nil
}

func (r *groupRepository) List(ctx context.Context) ([]domain.MonitorGroup, error) {
	rows, err := r.queries.ListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list monitor groups: %w", mapError(err))
	}

	groups := make([]domain.MonitorGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, groupFromRow(row))
	}
	return groups, nil
}
