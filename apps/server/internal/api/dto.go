package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 500
	maxNameLength    = 200
	maxDescription   = 2000
)

type monitorCreateRequest struct {
	Name              string             `json:"name"`
	Description       *string            `json:"description"`
	GroupID           *uuid.UUID         `json:"group_id"`
	Type              domain.MonitorType `json:"type"`
	Config            json.RawMessage    `json:"config"`
	IntervalSeconds   *int               `json:"interval_seconds"`
	TimeoutMS         *int               `json:"timeout_ms"`
	FailureThreshold  *int               `json:"failure_threshold"`
	RecoveryThreshold *int               `json:"recovery_threshold"`
	DegradedLatencyMS *int               `json:"degraded_latency_ms"`
	Enabled           *bool              `json:"enabled"`
	Tags              *[]string          `json:"tags"`
}

type monitorUpdateRequest struct {
	Name              *string             `json:"name"`
	Description       *string             `json:"description"`
	GroupID           json.RawMessage     `json:"group_id"`
	Type              *domain.MonitorType `json:"type"`
	Config            json.RawMessage     `json:"config"`
	IntervalSeconds   *int                `json:"interval_seconds"`
	TimeoutMS         *int                `json:"timeout_ms"`
	FailureThreshold  *int                `json:"failure_threshold"`
	RecoveryThreshold *int                `json:"recovery_threshold"`
	DegradedLatencyMS json.RawMessage     `json:"degraded_latency_ms"`
	Enabled           *bool               `json:"enabled"`
	Tags              *[]string           `json:"tags"`
}

type monitorGroupUpdateRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	SortOrder   *int    `json:"sort_order"`
}

type statusPageComponentUpdateRequest struct {
	Name           *string         `json:"name"`
	Description    *string         `json:"description"`
	MonitorID      json.RawMessage `json:"monitor_id"`
	MonitorGroupID json.RawMessage `json:"monitor_group_id"`
	SortOrder      *int            `json:"sort_order"`
	ShowUptime     *bool           `json:"show_uptime"`
}

func monitorResponse(monitor domain.Monitor, state *domain.MonitorState) oapi.Monitor {
	return oapi.Monitor{
		Config:            monitorConfig(monitor.Config),
		CreatedAt:         monitor.CreatedAt.UTC(),
		DegradedLatencyMs: monitor.DegradedLatencyMS,
		Description:       monitor.Description,
		Enabled:           monitor.Enabled,
		FailureThreshold:  monitor.FailureThreshold,
		GroupId:           monitor.GroupID,
		Id:                monitor.ID,
		IntervalSeconds:   monitor.IntervalSeconds,
		Name:              monitor.Name,
		NextRunAt:         monitor.NextRunAt.UTC(),
		RecoveryThreshold: monitor.RecoveryThreshold,
		State:             monitorStateResponse(state),
		Tags:              nonNilStrings(monitor.Tags),
		TimeoutMs:         monitor.TimeoutMS,
		Type:              oapi.MonitorType(monitor.Type),
		UpdatedAt:         monitor.UpdatedAt.UTC(),
	}
}

func monitorConfig(raw json.RawMessage) oapi.MonitorConfig {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var config oapi.MonitorConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		_ = json.Unmarshal([]byte("{}"), &config)
	}
	return config
}

func monitorStateResponse(state *domain.MonitorState) *oapi.MonitorState {
	if state == nil {
		return nil
	}
	return &oapi.MonitorState{
		ConsecutiveFailures:  state.ConsecutiveFailures,
		ConsecutiveSuccesses: state.ConsecutiveSuccess,
		LastCheckedAt:        utcPtr(state.LastCheckedAt),
		LastLatencyMs:        state.LastLatencyMS,
		LastStatusChangeAt:   utcPtr(state.LastStatusChangeAt),
		MonitorId:            state.MonitorID,
		Status:               oapi.MonitorStatus(state.Status),
		UpdatedAt:            state.UpdatedAt.UTC(),
	}
}

func checkResultResponse(result domain.CheckResult) oapi.CheckResult {
	metadata := result.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	return oapi.CheckResult{
		CheckedAt:  result.CheckedAt.UTC(),
		Error:      result.Error,
		Id:         result.ID,
		LatencyMs:  result.LatencyMS,
		LocationId: result.LocationID,
		Metadata:   metadata,
		MonitorId:  result.MonitorID,
		Status:     oapi.MonitorStatus(result.Status),
	}
}

func groupResponse(group domain.MonitorGroup) oapi.MonitorGroup {
	return oapi.MonitorGroup{
		CreatedAt:   group.CreatedAt.UTC(),
		Description: group.Description,
		Id:          group.ID,
		Name:        group.Name,
		SortOrder:   group.SortOrder,
		UpdatedAt:   group.UpdatedAt.UTC(),
	}
}

func statusPageResponse(page domain.StatusPage) oapi.StatusPage {
	return oapi.StatusPage{
		Config: oapi.StatusPageConfig{
			Description:  page.Config.Description,
			LogoUrl:      page.Config.LogoURL,
			PrimaryColor: page.Config.PrimaryColor,
			ShowUptime:   page.Config.ShowUptime,
			Title:        page.Config.Title,
			UptimeDays:   page.Config.UptimeDays,
		},
		CreatedAt: page.CreatedAt.UTC(),
		Id:        page.ID,
		IsPublic:  page.IsPublic,
		Name:      page.Name,
		Slug:      page.Slug,
		UpdatedAt: page.UpdatedAt.UTC(),
	}
}

func statusPageComponentResponse(component domain.StatusPageComponent) oapi.StatusPageComponent {
	return oapi.StatusPageComponent{
		CreatedAt:      component.CreatedAt.UTC(),
		Description:    component.Description,
		Id:             component.ID,
		MonitorGroupId: component.MonitorGroupID,
		MonitorId:      component.MonitorID,
		Name:           component.Name,
		ShowUptime:     component.ShowUptime,
		SortOrder:      component.SortOrder,
		StatusPageId:   component.StatusPageID,
		UpdatedAt:      component.UpdatedAt.UTC(),
	}
}

func userResponse(user domain.User) oapi.User {
	return oapi.User{
		CreatedAt:   user.CreatedAt.UTC(),
		Email:       openapi_types.Email(user.Email),
		Id:          user.ID,
		IsActive:    user.IsActive,
		LastLoginAt: utcPtr(user.LastLoginAt),
		Name:        user.Name,
		RoleId:      user.RoleID,
		UpdatedAt:   user.UpdatedAt.UTC(),
	}
}

func roleResponse(role domain.Role) oapi.Role {
	return oapi.Role{
		Id:          role.ID,
		IsSystem:    role.IsSystem,
		Name:        role.Name,
		Permissions: nonNilStrings(role.Permissions),
	}
}

func apiTokenResponse(token domain.APIToken) oapi.APIToken {
	return oapi.APIToken{
		CreatedAt:  token.CreatedAt.UTC(),
		ExpiresAt:  utcPtr(token.ExpiresAt),
		Id:         token.ID,
		LastUsedAt: utcPtr(token.LastUsedAt),
		Name:       token.Name,
		Prefix:     token.Prefix,
		RevokedAt:  utcPtr(token.RevokedAt),
		Scopes:     nonNilStrings(token.Scopes),
		UserId:     token.UserID,
	}
}

func apiTokenCreatedResponse(token domain.APIToken, raw string) oapi.APITokenCreated {
	response := oapi.APITokenCreated{
		CreatedAt:  token.CreatedAt.UTC(),
		ExpiresAt:  utcPtr(token.ExpiresAt),
		Id:         token.ID,
		LastUsedAt: utcPtr(token.LastUsedAt),
		Name:       token.Name,
		Prefix:     token.Prefix,
		RevokedAt:  utcPtr(token.RevokedAt),
		Scopes:     nonNilStrings(token.Scopes),
		Token:      raw,
		UserId:     token.UserID,
	}
	return response
}

func auditLogResponse(entry domain.AuditLog) oapi.AuditLog {
	metadata := entry.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	return oapi.AuditLog{
		Action:       entry.Action,
		ActorUserId:  entry.ActorUserID,
		CreatedAt:    entry.CreatedAt.UTC(),
		Id:           entry.ID,
		Ip:           entry.IP,
		Metadata:     metadata,
		ResourceId:   entry.ResourceID,
		ResourceType: entry.ResourceType,
	}
}

func workspaceResponse(settings domain.WorkspaceSettings) oapi.WorkspaceSettings {
	branding := settings.Branding
	if branding == nil {
		branding = map[string]any{}
	}
	return oapi.WorkspaceSettings{
		Branding:  branding,
		Name:      settings.Name,
		PublicUrl: settings.PublicURL,
		Timezone:  settings.Timezone,
		UpdatedAt: settings.UpdatedAt.UTC(),
	}
}

func uptimeDayResponse(day domain.UptimeDay) oapi.UptimeDay {
	return oapi.UptimeDay{
		AvgLatencyMs: float32(day.AvgLatencyMS),
		Day:          day.Day.UTC(),
		TotalChecks:  day.TotalChecks,
		UpChecks:     day.UpChecks,
		UptimePct:    float32(day.UptimePct),
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func utcPtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func parseLimit(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return defaultPageLimit, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%w: limit must be a positive integer", domain.ErrValidation)
	}
	if value > maxPageLimit {
		return maxPageLimit, nil
	}
	return value, nil
}

func encodePageCursor(createdAt time.Time, id uuid.UUID) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func encodeIDCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func nextPageCursor[T any](items []T, limit int, cursor func(T) string) *string {
	if len(items) <= limit {
		return nil
	}
	value := cursor(items[limit-1])
	return &value
}

func trimPage[T any](items []T, limit int) []T {
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

func rawField(fields map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	raw, ok := fields[name]
	return raw, ok
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func validateName(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("%w: name is required", domain.ErrValidation)
	}
	if utf8.RuneCountInString(trimmed) > maxNameLength {
		return fmt.Errorf("%w: name exceeds %d characters", domain.ErrValidation, maxNameLength)
	}
	return nil
}

func validateDescription(value string) error {
	if utf8.RuneCountInString(value) > maxDescription {
		return fmt.Errorf("%w: description exceeds %d characters", domain.ErrValidation, maxDescription)
	}
	return nil
}

func validatePassword(value string) error {
	if utf8.RuneCountInString(value) < passwordMinLength {
		return fmt.Errorf("%w: password must be at least %d characters", domain.ErrValidation, passwordMinLength)
	}
	if utf8.RuneCountInString(value) > passwordMaxLength {
		return fmt.Errorf("%w: password exceeds %d characters", domain.ErrValidation, passwordMaxLength)
	}
	return nil
}
