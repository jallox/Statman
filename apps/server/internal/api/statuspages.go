package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/status"
	"statman/apps/server/internal/statuspage"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *server) listStatusPages(w http.ResponseWriter, r *http.Request) {
	pages, err := s.deps.StatusPages.List(r.Context())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.StatusPage, 0, len(pages))
	for _, page := range pages {
		items = append(items, statusPageResponse(page))
	}
	writeJSON(w, http.StatusOK, oapi.StatusPageList{Items: items})
}

func (s *server) createStatusPage(w http.ResponseWriter, r *http.Request) {
	var request oapi.StatusPageCreate
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}
	page := &domain.StatusPage{
		Name:     strings.TrimSpace(request.Name),
		Slug:     strings.TrimSpace(request.Slug),
		IsPublic: request.IsPublic != nil && *request.IsPublic,
		Config: domain.StatusPageConfig{
			Title:        strings.TrimSpace(request.Name),
			PrimaryColor: statuspage.DefaultPrimaryColor,
			ShowUptime:   true,
			UptimeDays:   status.DefaultUptimeDays,
		},
	}
	if err := applyStatusPageConfig(&page.Config, request.Config); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if strings.TrimSpace(page.Config.Title) == "" {
		page.Config.Title = page.Name
	}
	if err := validateName(page.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := domain.ValidateSlug(page.Slug); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if _, err := s.deps.StatusPages.GetBySlug(r.Context(), page.Slug); err == nil {
		WriteProblem(w, r, fmt.Errorf("%w: slug is already in use", domain.ErrConflict))
		return
	} else if !errors.Is(err, domain.ErrNotFound) {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.StatusPages.Create(r.Context(), page); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.created", "status_page", page.ID.String(), map[string]any{"slug": page.Slug})
	writeJSON(w, http.StatusCreated, statusPageResponse(*page))
}

func (s *server) getStatusPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusPageResponse(*page))
}

func (s *server) updateStatusPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}

	var request oapi.StatusPageUpdate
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
	if err := rejectNullFields(fields, "name", "slug", "is_public", "config"); err != nil {
		WriteProblem(w, r, err)
		return
	}

	if request.Name != nil {
		page.Name = strings.TrimSpace(*request.Name)
	}
	if request.IsPublic != nil {
		page.IsPublic = *request.IsPublic
	}
	if err := applyStatusPageConfig(&page.Config, request.Config); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if request.Slug != nil {
		slug := strings.TrimSpace(*request.Slug)
		if slug != page.Slug {
			if existing, err := s.deps.StatusPages.GetBySlug(r.Context(), slug); err == nil && existing.ID != page.ID {
				WriteProblem(w, r, fmt.Errorf("%w: slug is already in use", domain.ErrConflict))
				return
			} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
				WriteProblem(w, r, err)
				return
			}
		}
		page.Slug = slug
	}
	if err := validateName(page.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := domain.ValidateSlug(page.Slug); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if page.Config.Title == "" {
		page.Config.Title = page.Name
	}
	if err := s.deps.StatusPages.Update(r.Context(), page); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.updated", "status_page", page.ID.String(), map[string]any{"slug": page.Slug})
	writeJSON(w, http.StatusOK, statusPageResponse(*page))
}

func (s *server) deleteStatusPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.StatusPages.Delete(r.Context(), page.ID); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.deleted", "status_page", page.ID.String(), map[string]any{"slug": page.Slug})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listStatusPageComponents(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	components, err := s.deps.StatusPages.ListComponents(r.Context(), page.ID)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.StatusPageComponent, 0, len(components))
	for _, component := range components {
		items = append(items, statusPageComponentResponse(component))
	}
	writeJSON(w, http.StatusOK, oapi.StatusPageComponentList{Items: items})
}

func (s *server) createStatusPageComponent(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	var request oapi.StatusPageComponentCreate
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}
	component := &domain.StatusPageComponent{
		StatusPageID:   page.ID,
		Name:           strings.TrimSpace(request.Name),
		MonitorID:      request.MonitorId,
		MonitorGroupID: request.MonitorGroupId,
		ShowUptime:     request.ShowUptime == nil || *request.ShowUptime,
	}
	if request.Description != nil {
		component.Description = *request.Description
	}
	if request.SortOrder != nil {
		component.SortOrder = *request.SortOrder
	}
	if err := s.validateComponent(r, component); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.StatusPages.CreateComponent(r.Context(), component); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.component.created", "status_page_component", component.ID.String(), map[string]any{
		"status_page_id": page.ID.String(),
		"name":           component.Name,
	})
	writeJSON(w, http.StatusCreated, statusPageComponentResponse(*component))
}

func (s *server) updateStatusPageComponent(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	componentID, err := uuid.Parse(chi.URLParam(r, "componentId"))
	if err != nil {
		WriteProblem(w, r, fmt.Errorf("%w: component id must be a UUID", domain.ErrValidation))
		return
	}
	components, err := s.deps.StatusPages.ListComponents(r.Context(), page.ID)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	var component *domain.StatusPageComponent
	for i := range components {
		if components[i].ID == componentID {
			component = &components[i]
			break
		}
	}
	if component == nil {
		WriteProblem(w, r, domain.ErrNotFound)
		return
	}

	var request statusPageComponentUpdateRequest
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
	if err := rejectNullFields(fields, "name", "description", "sort_order", "show_uptime"); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if request.Name != nil {
		component.Name = strings.TrimSpace(*request.Name)
	}
	if request.Description != nil {
		component.Description = *request.Description
	}
	if request.SortOrder != nil {
		component.SortOrder = *request.SortOrder
	}
	if request.ShowUptime != nil {
		component.ShowUptime = *request.ShowUptime
	}
	if raw, ok := rawField(fields, "monitor_id"); ok {
		if isJSONNull(raw) {
			component.MonitorID = nil
		} else {
			var monitorID uuid.UUID
			if err := json.Unmarshal(raw, &monitorID); err != nil {
				WriteProblem(w, r, fmt.Errorf("%w: monitor_id must be a UUID", domain.ErrValidation))
				return
			}
			component.MonitorID = &monitorID
		}
	}
	if raw, ok := rawField(fields, "monitor_group_id"); ok {
		if isJSONNull(raw) {
			component.MonitorGroupID = nil
		} else {
			var groupID uuid.UUID
			if err := json.Unmarshal(raw, &groupID); err != nil {
				WriteProblem(w, r, fmt.Errorf("%w: monitor_group_id must be a UUID", domain.ErrValidation))
				return
			}
			component.MonitorGroupID = &groupID
		}
	}
	if err := s.validateComponent(r, component); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.StatusPages.UpdateComponent(r.Context(), component); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.component.updated", "status_page_component", component.ID.String(), map[string]any{
		"status_page_id": page.ID.String(),
		"name":           component.Name,
	})
	writeJSON(w, http.StatusOK, statusPageComponentResponse(*component))
}

func (s *server) deleteStatusPageComponent(w http.ResponseWriter, r *http.Request) {
	page, err := s.getStatusPageByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	componentID, err := uuid.Parse(chi.URLParam(r, "componentId"))
	if err != nil {
		WriteProblem(w, r, fmt.Errorf("%w: component id must be a UUID", domain.ErrValidation))
		return
	}
	if err := s.deps.StatusPages.DeleteComponent(r.Context(), componentID, page.ID); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "status_page.component.deleted", "status_page_component", componentID.String(), map[string]any{
		"status_page_id": page.ID.String(),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getStatusPageByID(r *http.Request) (*domain.StatusPage, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, fmt.Errorf("%w: status page id must be a UUID", domain.ErrValidation)
	}
	return s.deps.StatusPages.Get(r.Context(), id)
}

func (s *server) validateComponent(r *http.Request, component *domain.StatusPageComponent) error {
	if err := validateName(component.Name); err != nil {
		return err
	}
	if err := validateDescription(component.Description); err != nil {
		return err
	}
	if component.MonitorID != nil && component.MonitorGroupID != nil {
		return fmt.Errorf("%w: monitor_id and monitor_group_id are mutually exclusive", domain.ErrValidation)
	}
	if component.MonitorID != nil {
		if _, err := s.deps.Monitors.Get(r.Context(), *component.MonitorID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: monitor_id does not exist", domain.ErrValidation)
			}
			return err
		}
	}
	if component.MonitorGroupID != nil {
		if _, err := s.deps.Groups.Get(r.Context(), *component.MonitorGroupID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: monitor_group_id does not exist", domain.ErrValidation)
			}
			return err
		}
	}
	return nil
}

func applyStatusPageConfig(config *domain.StatusPageConfig, input *oapi.StatusPageConfigInput) error {
	if input == nil {
		return nil
	}
	if input.Title != nil {
		config.Title = *input.Title
	}
	if input.Description != nil {
		config.Description = *input.Description
	}
	if input.LogoUrl != nil {
		config.LogoURL = *input.LogoUrl
	}
	if input.PrimaryColor != nil {
		color := strings.TrimSpace(*input.PrimaryColor)
		if !colorPattern.MatchString(color) {
			return fmt.Errorf("%w: primary_color must be a hex color", domain.ErrValidation)
		}
		config.PrimaryColor = color
	}
	if input.ShowUptime != nil {
		config.ShowUptime = *input.ShowUptime
	}
	if input.UptimeDays != nil {
		days := *input.UptimeDays
		if days < 1 || days > status.MaxUptimeDays {
			return fmt.Errorf("%w: uptime_days must be between 1 and %d", domain.ErrValidation, status.MaxUptimeDays)
		}
		config.UptimeDays = days
	}
	return nil
}
