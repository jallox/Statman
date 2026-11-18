package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
)

func (s *server) listMonitorGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := s.deps.Groups.List(r.Context())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.MonitorGroup, 0, len(groups))
	for _, group := range groups {
		items = append(items, groupResponse(group))
	}
	writeJSON(w, http.StatusOK, oapi.MonitorGroupList{Items: items})
}

func (s *server) createMonitorGroup(w http.ResponseWriter, r *http.Request) {
	var request oapi.MonitorGroupCreate
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}
	group := &domain.MonitorGroup{Name: strings.TrimSpace(request.Name)}
	if request.Description != nil {
		group.Description = *request.Description
	}
	if request.SortOrder != nil {
		group.SortOrder = *request.SortOrder
	}
	if err := validateName(group.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := validateDescription(group.Description); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Groups.Create(r.Context(), group); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "group.created", "monitor_group", group.ID.String(), map[string]any{"name": group.Name})
	writeJSON(w, http.StatusCreated, groupResponse(*group))
}

func (s *server) getMonitorGroup(w http.ResponseWriter, r *http.Request) {
	group, err := s.getGroupByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, groupResponse(*group))
}

func (s *server) updateMonitorGroup(w http.ResponseWriter, r *http.Request) {
	group, err := s.getGroupByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	var request monitorGroupUpdateRequest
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
	if err := rejectNullFields(fields, "name", "description", "sort_order"); err != nil {
		WriteProblem(w, r, err)
		return
	}

	if request.Name != nil {
		group.Name = strings.TrimSpace(*request.Name)
	}
	if request.Description != nil {
		group.Description = *request.Description
	}
	if request.SortOrder != nil {
		group.SortOrder = *request.SortOrder
	}
	if err := validateName(group.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := validateDescription(group.Description); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Groups.Update(r.Context(), group); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "group.updated", "monitor_group", group.ID.String(), map[string]any{"name": group.Name})
	writeJSON(w, http.StatusOK, groupResponse(*group))
}

func (s *server) deleteMonitorGroup(w http.ResponseWriter, r *http.Request) {
	group, err := s.getGroupByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Groups.Delete(r.Context(), group.ID); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "group.deleted", "monitor_group", group.ID.String(), map[string]any{"name": group.Name})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getGroupByID(r *http.Request) (*domain.MonitorGroup, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, fmt.Errorf("%w: group id must be a UUID", domain.ErrValidation)
	}
	return s.deps.Groups.Get(r.Context(), id)
}
