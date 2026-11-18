package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
)

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.deps.Workspace.Get(r.Context())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceResponse(*settings))
}

func (s *server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var request oapi.SettingsUpdate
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
	if err := rejectNullFields(fields, "name", "timezone", "public_url", "branding"); err != nil {
		WriteProblem(w, r, err)
		return
	}

	settings, err := s.deps.Workspace.Get(r.Context())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if request.Name != nil {
		settings.Name = strings.TrimSpace(*request.Name)
	}
	if request.Timezone != nil {
		settings.Timezone = strings.TrimSpace(*request.Timezone)
	}
	if request.PublicUrl != nil {
		publicURL := strings.TrimSpace(*request.PublicUrl)
		parsed, err := url.Parse(publicURL)
		if err != nil || parsed.Scheme == "" || (isHTTP(parsed.Scheme) && parsed.Host == "") {
			WriteProblem(w, r, fmt.Errorf("%w: public_url must be an absolute URL", domain.ErrValidation))
			return
		}
		settings.PublicURL = publicURL
	}
	if request.Branding != nil {
		settings.Branding = *request.Branding
	}
	if err := validateName(settings.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Workspace.Update(r.Context(), settings); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "settings.updated", "workspace_settings", "workspace", nil)
	writeJSON(w, http.StatusOK, workspaceResponse(*settings))
}

func isHTTP(scheme string) bool {
	return scheme == "http" || scheme == "https"
}
