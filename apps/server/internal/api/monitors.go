package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/status"
)

const (
	defaultIntervalSeconds   = 60
	defaultTimeoutMS         = 10000
	defaultFailureThreshold  = 3
	defaultRecoveryThreshold = 1
	defaultResultsWindow     = 24 * time.Hour
)

func (s *server) listMonitors(w http.ResponseWriter, r *http.Request) {
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	filter := domain.MonitorFilter{
		Query:  strings.TrimSpace(r.URL.Query().Get("q")),
		Limit:  limit + 1,
		Cursor: r.URL.Query().Get("cursor"),
	}
	if raw := r.URL.Query().Get("group_id"); raw != "" {
		groupID, err := uuid.Parse(raw)
		if err != nil {
			WriteProblem(w, r, fmt.Errorf("%w: group_id must be a UUID", domain.ErrValidation))
			return
		}
		filter.GroupID = &groupID
	}
	if raw := r.URL.Query().Get("enabled"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			WriteProblem(w, r, fmt.Errorf("%w: enabled must be a boolean", domain.ErrValidation))
			return
		}
		filter.Enabled = &enabled
	}
	if raw := r.URL.Query().Get("type"); raw != "" {
		monitorType := domain.MonitorType(raw)
		if _, ok := s.deps.Checkers.Get(raw); !ok {
			WriteProblem(w, r, fmt.Errorf("%w: unknown monitor type %q", domain.ErrValidation, raw))
			return
		}
		filter.Type = &monitorType
	}

	monitors, err := s.deps.Monitors.List(r.Context(), filter)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	next := nextPageCursor(monitors, limit, func(monitor domain.Monitor) string {
		return encodePageCursor(monitor.CreatedAt, monitor.ID)
	})
	monitors = trimPage(monitors, limit)

	items := make([]oapi.Monitor, 0, len(monitors))
	for _, monitor := range monitors {
		state, stateErr := s.deps.States.Get(r.Context(), monitor.ID)
		if stateErr != nil && !errors.Is(stateErr, domain.ErrNotFound) {
			s.logger.Warn("load monitor state", "error", stateErr.Error(), "monitor_id", monitor.ID.String())
			state = nil
		}
		items = append(items, monitorResponse(monitor, state))
	}
	writeJSON(w, http.StatusOK, oapi.PaginatedMonitors{Items: items, NextCursor: next})
}

func (s *server) createMonitor(w http.ResponseWriter, r *http.Request) {
	var request monitorCreateRequest
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}

	monitor := &domain.Monitor{
		Name:              strings.TrimSpace(request.Name),
		Type:              request.Type,
		Config:            request.Config,
		IntervalSeconds:   defaultIntervalSeconds,
		TimeoutMS:         defaultTimeoutMS,
		FailureThreshold:  defaultFailureThreshold,
		RecoveryThreshold: defaultRecoveryThreshold,
		Enabled:           true,
		GroupID:           request.GroupID,
	}
	if request.Description != nil {
		monitor.Description = *request.Description
	}
	if request.IntervalSeconds != nil {
		monitor.IntervalSeconds = *request.IntervalSeconds
	}
	if request.TimeoutMS != nil {
		monitor.TimeoutMS = *request.TimeoutMS
	}
	if request.FailureThreshold != nil {
		monitor.FailureThreshold = *request.FailureThreshold
	}
	if request.RecoveryThreshold != nil {
		monitor.RecoveryThreshold = *request.RecoveryThreshold
	}
	if request.DegradedLatencyMS != nil {
		monitor.DegradedLatencyMS = request.DegradedLatencyMS
	}
	if request.Enabled != nil {
		monitor.Enabled = *request.Enabled
	}
	if request.Tags != nil {
		monitor.Tags = domain.NormalizeTags(*request.Tags)
	}

	if err := s.validateMonitor(r.Context(), monitor); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Monitors.Create(r.Context(), monitor); err != nil {
		WriteProblem(w, r, err)
		return
	}

	state, _ := s.deps.States.Get(r.Context(), monitor.ID)
	s.writeAudit(r, "monitor.created", "monitor", monitor.ID.String(), map[string]any{
		"name": monitor.Name,
		"type": string(monitor.Type),
	})
	writeJSON(w, http.StatusCreated, monitorResponse(*monitor, state))
}

func (s *server) getMonitor(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	state, err := s.deps.States.Get(r.Context(), monitor.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		WriteProblem(w, r, err)
		return
	}
	if errors.Is(err, domain.ErrNotFound) {
		state = nil
	}
	writeJSON(w, http.StatusOK, monitorResponse(*monitor, state))
}

func (s *server) updateMonitor(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	var request monitorUpdateRequest
	body, err := decodeJSONBody(r, &request)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		WriteProblem(w, r, fmt.Errorf("%w: invalid JSON body", domain.ErrValidation))
		return
	}
	if err := rejectNullFields(fields, "name", "description", "type", "config", "interval_seconds",
		"timeout_ms", "failure_threshold", "recovery_threshold", "enabled", "tags"); err != nil {
		WriteProblem(w, r, err)
		return
	}

	if request.Name != nil {
		monitor.Name = strings.TrimSpace(*request.Name)
	}
	if request.Description != nil {
		monitor.Description = *request.Description
	}
	if request.Type != nil {
		monitor.Type = *request.Type
	}
	if request.Config != nil {
		monitor.Config = request.Config
	}
	if request.IntervalSeconds != nil {
		monitor.IntervalSeconds = *request.IntervalSeconds
	}
	if request.TimeoutMS != nil {
		monitor.TimeoutMS = *request.TimeoutMS
	}
	if request.FailureThreshold != nil {
		monitor.FailureThreshold = *request.FailureThreshold
	}
	if request.RecoveryThreshold != nil {
		monitor.RecoveryThreshold = *request.RecoveryThreshold
	}
	if request.Enabled != nil {
		monitor.Enabled = *request.Enabled
	}
	if request.Tags != nil {
		monitor.Tags = domain.NormalizeTags(*request.Tags)
	}
	if raw, ok := rawField(fields, "group_id"); ok {
		if isJSONNull(raw) {
			monitor.GroupID = nil
		} else {
			var groupID uuid.UUID
			if err := json.Unmarshal(raw, &groupID); err != nil {
				WriteProblem(w, r, fmt.Errorf("%w: group_id must be a UUID", domain.ErrValidation))
				return
			}
			monitor.GroupID = &groupID
		}
	}
	if raw, ok := rawField(fields, "degraded_latency_ms"); ok {
		if isJSONNull(raw) {
			monitor.DegradedLatencyMS = nil
		} else {
			var latency int
			if err := json.Unmarshal(raw, &latency); err != nil {
				WriteProblem(w, r, fmt.Errorf("%w: degraded_latency_ms must be an integer", domain.ErrValidation))
				return
			}
			monitor.DegradedLatencyMS = &latency
		}
	}

	if err := s.validateMonitor(r.Context(), monitor); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Monitors.Update(r.Context(), monitor); err != nil {
		WriteProblem(w, r, err)
		return
	}

	state, _ := s.deps.States.Get(r.Context(), monitor.ID)
	s.writeAudit(r, "monitor.updated", "monitor", monitor.ID.String(), map[string]any{"name": monitor.Name})
	writeJSON(w, http.StatusOK, monitorResponse(*monitor, state))
}

func (s *server) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Monitors.Delete(r.Context(), monitor.ID); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "monitor.deleted", "monitor", monitor.ID.String(), map[string]any{"name": monitor.Name})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) runMonitorCheck(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if !monitor.Enabled {
		WriteProblem(w, r, fmt.Errorf("%w: monitor is disabled", domain.ErrConflict))
		return
	}

	result, err := s.deps.Runner.RunOnce(r.Context(), monitor.ID)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "monitor.check", "monitor", monitor.ID.String(), nil)
	writeJSON(w, http.StatusOK, checkResultResponse(result))
}

func (s *server) listMonitorResults(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	to := s.now()
	if raw := r.URL.Query().Get("to"); raw != "" {
		to, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			WriteProblem(w, r, fmt.Errorf("%w: to must be an RFC3339 timestamp", domain.ErrValidation))
			return
		}
	}
	from := to.Add(-defaultResultsWindow)
	if raw := r.URL.Query().Get("from"); raw != "" {
		from, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			WriteProblem(w, r, fmt.Errorf("%w: from must be an RFC3339 timestamp", domain.ErrValidation))
			return
		}
	}
	if from.After(to) {
		WriteProblem(w, r, fmt.Errorf("%w: from must be before to", domain.ErrValidation))
		return
	}

	results, nextCursor, err := s.deps.Results.ListByMonitor(r.Context(), monitor.ID, from, to, limit, r.URL.Query().Get("cursor"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.CheckResult, 0, len(results))
	for _, result := range results {
		items = append(items, checkResultResponse(result))
	}
	var next *string
	if nextCursor != "" {
		next = &nextCursor
	}
	writeJSON(w, http.StatusOK, oapi.PaginatedCheckResults{Items: items, NextCursor: next})
}

func (s *server) getMonitorUptime(w http.ResponseWriter, r *http.Request) {
	monitor, err := s.getMonitorByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	days := status.DefaultUptimeDays
	if raw := r.URL.Query().Get("days"); raw != "" {
		days, err = strconv.Atoi(raw)
		if err != nil || days < 1 || days > status.MaxUptimeDays {
			WriteProblem(w, r, fmt.Errorf("%w: days must be between 1 and %d", domain.ErrValidation, status.MaxUptimeDays))
			return
		}
	}

	uptime, err := status.DailyUptime(r.Context(), s.deps.Results, monitor.ID, days, s.now())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.UptimeDay, 0, len(uptime))
	for _, day := range uptime {
		items = append(items, uptimeDayResponse(day))
	}
	writeJSON(w, http.StatusOK, oapi.UptimeDayList{Items: items})
}

func (s *server) getMonitorByID(r *http.Request) (*domain.Monitor, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, fmt.Errorf("%w: monitor id must be a UUID", domain.ErrValidation)
	}
	return s.deps.Monitors.Get(r.Context(), id)
}

func (s *server) validateMonitor(ctx context.Context, monitor *domain.Monitor) error {
	if err := validateName(monitor.Name); err != nil {
		return err
	}
	if err := validateDescription(monitor.Description); err != nil {
		return err
	}
	if err := s.validateMonitorConfig(monitor.Type, monitor.Config); err != nil {
		return err
	}
	if err := domain.ValidateIntervalSeconds(monitor.IntervalSeconds); err != nil {
		return err
	}
	if err := domain.ValidateTimeoutMS(monitor.TimeoutMS); err != nil {
		return err
	}
	if monitor.FailureThreshold < 1 {
		return fmt.Errorf("%w: failure_threshold must be >= 1", domain.ErrValidation)
	}
	if monitor.RecoveryThreshold < 1 {
		return fmt.Errorf("%w: recovery_threshold must be >= 1", domain.ErrValidation)
	}
	if monitor.DegradedLatencyMS != nil && *monitor.DegradedLatencyMS < 0 {
		return fmt.Errorf("%w: degraded_latency_ms must be >= 0", domain.ErrValidation)
	}
	if err := domain.ValidateTags(monitor.Tags); err != nil {
		return err
	}
	if monitor.GroupID != nil {
		if _, err := s.deps.Groups.Get(ctx, *monitor.GroupID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: group_id does not exist", domain.ErrValidation)
			}
			return err
		}
	}
	return nil
}

func (s *server) validateMonitorConfig(monitorType domain.MonitorType, config json.RawMessage) error {
	if len(config) == 0 || isJSONNull(config) {
		return fmt.Errorf("%w: config is required", domain.ErrValidation)
	}
	checker, ok := s.deps.Checkers.Get(string(monitorType))
	if !ok {
		return fmt.Errorf("%w: unknown monitor type %q", domain.ErrValidation, monitorType)
	}
	if err := checker.Validate(config); err != nil {
		return fmt.Errorf("%w: invalid config: %v", domain.ErrValidation, err)
	}
	return nil
}

func rejectNullFields(fields map[string]json.RawMessage, names ...string) error {
	for _, name := range names {
		if raw, ok := fields[name]; ok && isJSONNull(raw) {
			return fmt.Errorf("%w: %s cannot be null", domain.ErrValidation, name)
		}
	}
	return nil
}
