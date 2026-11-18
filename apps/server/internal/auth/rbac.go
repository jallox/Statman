package auth

import "statman/apps/server/internal/domain"

const (
	PermissionMonitorRead      = "monitor:read"
	PermissionMonitorWrite     = "monitor:write"
	PermissionGroupRead        = "group:read"
	PermissionGroupWrite       = "group:write"
	PermissionResultRead       = "result:read"
	PermissionStatusPageRead   = "statuspage:read"
	PermissionStatusPageWrite  = "statuspage:write"
	PermissionUserRead         = "user:read"
	PermissionUserWrite        = "user:write"
	PermissionRoleRead         = "role:read"
	PermissionAuditRead        = "audit:read"
	PermissionSettingsRead     = "settings:read"
	PermissionSettingsWrite    = "settings:write"
	PermissionIncidentRead     = "incident:read"
	PermissionIncidentWrite    = "incident:write"
	PermissionMaintenanceRead  = "maintenance:read"
	PermissionMaintenanceWrite = "maintenance:write"
)

var knownPermissions = map[string]struct{}{
	PermissionMonitorRead: {}, PermissionMonitorWrite: {}, PermissionGroupRead: {}, PermissionGroupWrite: {},
	PermissionResultRead: {}, PermissionStatusPageRead: {}, PermissionStatusPageWrite: {}, PermissionUserRead: {},
	PermissionUserWrite: {}, PermissionRoleRead: {}, PermissionAuditRead: {}, PermissionSettingsRead: {},
	PermissionSettingsWrite: {}, PermissionIncidentRead: {}, PermissionIncidentWrite: {}, PermissionMaintenanceRead: {},
	PermissionMaintenanceWrite: {},
}

func HasPermission(role *domain.Role, permission string) bool {
	if role == nil {
		return false
	}
	for _, granted := range role.Permissions {
		if granted == "*" || granted == permission {
			return true
		}
	}
	return false
}

func IntersectPermissions(role *domain.Role, scopes []string) []string {
	if len(scopes) == 0 {
		return nil
	}
	permissions := make([]string, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if _, known := knownPermissions[scope]; !known {
			continue
		}
		if _, exists := seen[scope]; exists || !HasPermission(role, scope) {
			continue
		}
		seen[scope] = struct{}{}
		permissions = append(permissions, scope)
	}
	return permissions
}
