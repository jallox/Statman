package api

import (
	"log/slog"
	"net"
	"net/http"

	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/domain"
)

func (s *server) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	entries, err := s.deps.Audit.List(r.Context(), limit+1, r.URL.Query().Get("cursor"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	next := nextPageCursor(entries, limit, func(entry domain.AuditLog) string {
		return encodeIDCursor(entry.ID)
	})
	entries = trimPage(entries, limit)

	items := make([]oapi.AuditLog, 0, len(entries))
	for _, entry := range entries {
		items = append(items, auditLogResponse(entry))
	}
	writeJSON(w, http.StatusOK, oapi.PaginatedAuditLogs{Items: items, NextCursor: next})
}

func (s *server) writeAudit(r *http.Request, action, resourceType, resourceID string, metadata map[string]any) {
	if s.deps.Audit == nil {
		return
	}
	var actor *uuid.UUID
	if user, ok := auth.UserFromContext(r.Context()); ok {
		actorID := user.ID
		actor = &actorID
	}
	entry := &domain.AuditLog{
		ActorUserID:  actor,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Metadata:     metadata,
		IP:           requestIP(r),
	}
	if err := s.deps.Audit.Insert(r.Context(), entry); err != nil {
		s.logger.Warn("write audit log", slog.String("error", err.Error()), slog.String("action", action))
	}
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
