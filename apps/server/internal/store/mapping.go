package store

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"statman/apps/server/internal/domain"
)

const (
	DefaultLocationID = "local"
	defaultLimit      = 50
	maxLimit          = 500
)

func clampLimit(limit int) int32 {
	if limit <= 0 {
		return defaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return int32(limit)
}

// clampToInt32 saturates value into the int32 range instead of silently
// truncating it, since these helpers feed sqlc int32 columns from domain ints.
func clampToInt32(value int) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

func toInt32(value int) int32 {
	return clampToInt32(value)
}

func int32ToInt(value int32) int {
	return int(value)
}

func int32PtrToIntPtr(value *int32) *int {
	if value == nil {
		return nil
	}
	converted := int(*value)
	return &converted
}

func intPtrToInt32Ptr(value *int) *int32 {
	if value == nil {
		return nil
	}
	converted := clampToInt32(*value)
	return &converted
}

func rawJSON(value json.RawMessage) json.RawMessage {
	if len(value) == 0 || string(value) == "null" {
		return json.RawMessage("{}")
	}
	return append(json.RawMessage(nil), value...)
}

func encodeJSON(value any) (json.RawMessage, error) {
	if value == nil {
		return json.RawMessage("{}"), nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) == 0 || string(encoded) == "null" {
		return json.RawMessage("{}"), nil
	}
	return encoded, nil
}

func encodeMap(value map[string]any) (json.RawMessage, error) {
	if len(value) == 0 {
		return json.RawMessage("{}"), nil
	}
	return encodeJSON(value)
}

func decodeMap(value json.RawMessage) map[string]any {
	if len(value) == 0 || string(value) == "null" {
		return map[string]any{}
	}
	var decoded map[string]any
	if err := json.Unmarshal(value, &decoded); err != nil || decoded == nil {
		return map[string]any{}
	}
	return decoded
}

func normalizeTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func normalizeLocation(location string) string {
	if location == "" {
		return DefaultLocationID
	}
	return location
}

func monitorFromRow(row Monitor) domain.Monitor {
	return domain.Monitor{
		ID:                row.ID,
		GroupID:           row.GroupID,
		Name:              row.Name,
		Description:       row.Description,
		Type:              domain.MonitorType(row.Type),
		Config:            rawJSON(row.Config),
		IntervalSeconds:   int32ToInt(row.IntervalSeconds),
		TimeoutMS:         int32ToInt(row.TimeoutMs),
		FailureThreshold:  int32ToInt(row.FailureThreshold),
		RecoveryThreshold: int32ToInt(row.RecoveryThreshold),
		DegradedLatencyMS: int32PtrToIntPtr(row.DegradedLatencyMs),
		Enabled:           row.Enabled,
		Tags:              normalizeTags(row.Tags),
		NextRunAt:         row.NextRunAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func applyMonitorRow(target *domain.Monitor, row Monitor) {
	*target = monitorFromRow(row)
}

func monitorToCreateParams(monitor domain.Monitor) CreateMonitorParams {
	params := CreateMonitorParams{
		GroupID:           monitor.GroupID,
		Name:              monitor.Name,
		Description:       monitor.Description,
		Type:              string(monitor.Type),
		Config:            rawJSON(monitor.Config),
		IntervalSeconds:   toInt32(monitor.IntervalSeconds),
		TimeoutMs:         toInt32(monitor.TimeoutMS),
		FailureThreshold:  toInt32(monitor.FailureThreshold),
		RecoveryThreshold: toInt32(monitor.RecoveryThreshold),
		DegradedLatencyMs: intPtrToInt32Ptr(monitor.DegradedLatencyMS),
		Enabled:           monitor.Enabled,
		Tags:              normalizeTags(monitor.Tags),
	}
	if !monitor.NextRunAt.IsZero() {
		nextRunAt := monitor.NextRunAt.UTC()
		params.NextRunAt = &nextRunAt
	}
	return params
}

func monitorToUpdateParams(monitor domain.Monitor) UpdateMonitorParams {
	return UpdateMonitorParams{
		GroupID:           monitor.GroupID,
		Name:              monitor.Name,
		Description:       monitor.Description,
		Type:              string(monitor.Type),
		Config:            rawJSON(monitor.Config),
		IntervalSeconds:   toInt32(monitor.IntervalSeconds),
		TimeoutMs:         toInt32(monitor.TimeoutMS),
		FailureThreshold:  toInt32(monitor.FailureThreshold),
		RecoveryThreshold: toInt32(monitor.RecoveryThreshold),
		DegradedLatencyMs: intPtrToInt32Ptr(monitor.DegradedLatencyMS),
		Enabled:           monitor.Enabled,
		Tags:              normalizeTags(monitor.Tags),
		ID:                monitor.ID,
	}
}

func groupFromRow(row MonitorGroup) domain.MonitorGroup {
	return domain.MonitorGroup{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		SortOrder:   int32ToInt(row.SortOrder),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func resultFromRow(row CheckResult) domain.CheckResult {
	return domain.CheckResult{
		ID:         row.ID,
		MonitorID:  row.MonitorID,
		LocationID: row.LocationID,
		Status:     domain.MonitorStatus(row.Status),
		LatencyMS:  int32ToInt(row.LatencyMs),
		Error:      row.Error,
		Metadata:   decodeMap(row.Metadata),
		CheckedAt:  row.CheckedAt,
	}
}

func stateFromRow(row MonitorState) domain.MonitorState {
	return domain.MonitorState{
		MonitorID:           row.MonitorID,
		Status:              domain.MonitorStatus(row.Status),
		ConsecutiveFailures: int32ToInt(row.ConsecutiveFailures),
		ConsecutiveSuccess:  int32ToInt(row.ConsecutiveSuccesses),
		LastCheckedAt:       row.LastCheckedAt,
		LastStatusChangeAt:  row.LastStatusChangeAt,
		LastLatencyMS:       int32PtrToIntPtr(row.LastLatencyMs),
		UpdatedAt:           row.UpdatedAt,
	}
}

func stateFromApplyRow(row ApplyCheckResultRow) domain.MonitorState {
	return domain.MonitorState{
		MonitorID:           row.MonitorID,
		Status:              domain.MonitorStatus(row.Status),
		ConsecutiveFailures: int32ToInt(row.ConsecutiveFailures),
		ConsecutiveSuccess:  int32ToInt(row.ConsecutiveSuccesses),
		LastCheckedAt:       row.LastCheckedAt,
		LastStatusChangeAt:  row.LastStatusChangeAt,
		LastLatencyMS:       int32PtrToIntPtr(row.LastLatencyMs),
		UpdatedAt:           row.UpdatedAt,
	}
}

func normalizeResultStatus(result *domain.CheckResult, degradedLatencyMS *int) error {
	switch result.Status {
	case domain.StatusUp, domain.StatusDegraded, domain.StatusDown, domain.StatusUnknown:
	default:
		return fmt.Errorf("%w: invalid check result status %q", domain.ErrValidation, result.Status)
	}

	if result.Status == domain.StatusUp && degradedLatencyMS != nil && result.LatencyMS >= *degradedLatencyMS {
		result.Status = domain.StatusDegraded
	}
	return nil
}

func prepareResult(result *domain.CheckResult) error {
	if result.CheckedAt.IsZero() {
		result.CheckedAt = time.Now().UTC()
	} else {
		result.CheckedAt = result.CheckedAt.UTC()
	}
	result.LocationID = normalizeLocation(result.LocationID)
	if result.Metadata == nil {
		result.Metadata = map[string]any{}
	}
	return nil
}

func userFromRow(row User) domain.User {
	return domain.User{
		ID:           row.ID,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		Name:         row.Name,
		RoleID:       row.RoleID,
		IsActive:     row.IsActive,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
		LastLoginAt:  row.LastLoginAt,
	}
}

func roleFromRow(row GetRoleByIDRow) domain.Role {
	return domain.Role{
		ID:          row.ID,
		Name:        row.Name,
		Permissions: row.Permissions,
		IsSystem:    row.IsSystem,
	}
}

func roleFromNameRow(row GetRoleByNameRow) domain.Role {
	return domain.Role{
		ID:          row.ID,
		Name:        row.Name,
		Permissions: row.Permissions,
		IsSystem:    row.IsSystem,
	}
}

func roleFromListRow(row ListRolesRow) domain.Role {
	return domain.Role{
		ID:          row.ID,
		Name:        row.Name,
		Permissions: row.Permissions,
		IsSystem:    row.IsSystem,
	}
}

func sessionFromRow(row Session) domain.Session {
	return domain.Session{
		ID:        row.ID,
		UserID:    row.UserID,
		TokenHash: row.TokenHash,
		CSRFHash:  row.CsrfHash,
		UserAgent: row.UserAgent,
		IP:        row.Ip,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}
}

func apiTokenFromRow(row ApiToken) domain.APIToken {
	return domain.APIToken{
		ID:         row.ID,
		UserID:     row.UserID,
		Name:       row.Name,
		Prefix:     row.Prefix,
		TokenHash:  row.TokenHash,
		Scopes:     row.Scopes,
		ExpiresAt:  row.ExpiresAt,
		LastUsedAt: row.LastUsedAt,
		RevokedAt:  row.RevokedAt,
		CreatedAt:  row.CreatedAt,
	}
}

func auditFromRow(row AuditLog) domain.AuditLog {
	return domain.AuditLog{
		ID:           row.ID,
		ActorUserID:  row.ActorUserID,
		Action:       row.Action,
		ResourceType: row.ResourceType,
		ResourceID:   row.ResourceID,
		Metadata:     decodeMap(row.Metadata),
		IP:           row.Ip,
		CreatedAt:    row.CreatedAt,
	}
}

func statusPageFromRow(row StatusPage) domain.StatusPage {
	page := domain.StatusPage{
		ID:        row.ID,
		Name:      row.Name,
		Slug:      row.Slug,
		IsPublic:  row.IsPublic,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	if len(row.Config) > 0 && string(row.Config) != "null" {
		_ = json.Unmarshal(row.Config, &page.Config)
	}
	return page
}

func statusPageComponentFromRow(row StatusPageComponent) domain.StatusPageComponent {
	return domain.StatusPageComponent{
		ID:             row.ID,
		StatusPageID:   row.StatusPageID,
		Name:           row.Name,
		Description:    row.Description,
		MonitorID:      row.MonitorID,
		MonitorGroupID: row.MonitorGroupID,
		SortOrder:      int32ToInt(row.SortOrder),
		ShowUptime:     row.ShowUptime,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func workspaceFromRow(row GetWorkspaceSettingsRow) domain.WorkspaceSettings {
	return domain.WorkspaceSettings{
		Name:      row.Name,
		Timezone:  row.Timezone,
		PublicURL: row.PublicUrl,
		Branding:  decodeMap(row.Branding),
		UpdatedAt: row.UpdatedAt,
	}
}

func workspaceFromUpdateRow(row UpdateWorkspaceSettingsRow) domain.WorkspaceSettings {
	return domain.WorkspaceSettings{
		Name:      row.Name,
		Timezone:  row.Timezone,
		PublicURL: row.PublicUrl,
		Branding:  decodeMap(row.Branding),
		UpdatedAt: row.UpdatedAt,
	}
}
