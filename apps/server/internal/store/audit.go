package store

import (
	"context"
	"fmt"

	"statman/apps/server/internal/domain"
)

type auditRepository struct {
	base
}

func (r *auditRepository) Insert(ctx context.Context, entry *domain.AuditLog) error {
	metadata, err := encodeMap(entry.Metadata)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	row, err := r.queries.InsertAuditLog(ctx, InsertAuditLogParams{
		ActorUserID:  entry.ActorUserID,
		Action:       entry.Action,
		ResourceType: entry.ResourceType,
		ResourceID:   entry.ResourceID,
		Metadata:     metadata,
		Ip:           entry.IP,
	})
	if err != nil {
		return fmt.Errorf("insert audit log: %w", mapError(err))
	}
	*entry = auditFromRow(row)
	return nil
}

func (r *auditRepository) List(ctx context.Context, limit int, cursor string) ([]domain.AuditLog, error) {
	cursorID, err := decodeIDCursor(cursor)
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListAuditLogs(ctx, ListAuditLogsParams{
		CursorID: cursorID,
		Limit:    clampLimit(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", mapError(err))
	}

	entries := make([]domain.AuditLog, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, auditFromRow(row))
	}
	return entries, nil
}
