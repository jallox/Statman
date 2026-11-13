package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type MonitorType string

const (
	MonitorTypeHTTP MonitorType = "http"
	MonitorTypeTCP  MonitorType = "tcp"
	MonitorTypeICMP MonitorType = "icmp"
)

type MonitorStatus string

const (
	StatusUnknown  MonitorStatus = "unknown"
	StatusUp       MonitorStatus = "up"
	StatusDegraded MonitorStatus = "degraded"
	StatusDown     MonitorStatus = "down"
)

type Monitor struct {
	ID                uuid.UUID       `json:"id"`
	GroupID           *uuid.UUID      `json:"group_id"`
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	Type              MonitorType     `json:"type"`
	Config            json.RawMessage `json:"config"`
	IntervalSeconds   int             `json:"interval_seconds"`
	TimeoutMS         int             `json:"timeout_ms"`
	FailureThreshold  int             `json:"failure_threshold"`
	RecoveryThreshold int             `json:"recovery_threshold"`
	DegradedLatencyMS *int            `json:"degraded_latency_ms"`
	Enabled           bool            `json:"enabled"`
	Tags              []string        `json:"tags"`
	NextRunAt         time.Time       `json:"next_run_at"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type CheckResult struct {
	ID         int64          `json:"id"`
	MonitorID  uuid.UUID      `json:"monitor_id"`
	LocationID string         `json:"location_id"`
	Status     MonitorStatus  `json:"status"`
	LatencyMS  int            `json:"latency_ms"`
	Error      string         `json:"error"`
	Metadata   map[string]any `json:"metadata"`
	CheckedAt  time.Time      `json:"checked_at"`
}

type MonitorState struct {
	MonitorID           uuid.UUID     `json:"monitor_id"`
	Status              MonitorStatus `json:"status"`
	ConsecutiveFailures int           `json:"consecutive_failures"`
	ConsecutiveSuccess  int           `json:"consecutive_successes"`
	LastCheckedAt       *time.Time    `json:"last_checked_at"`
	LastStatusChangeAt  *time.Time    `json:"last_status_change_at"`
	LastLatencyMS       *int          `json:"last_latency_ms"`
	UpdatedAt           time.Time     `json:"updated_at"`
}

type UptimeDay struct {
	Day          time.Time `json:"day"`
	UpChecks     int       `json:"up_checks"`
	TotalChecks  int       `json:"total_checks"`
	UptimePct    float64   `json:"uptime_pct"`
	AvgLatencyMS float64   `json:"avg_latency_ms"`
}

type MonitorGroup struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type User struct {
	ID           uuid.UUID  `json:"id"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	Name         string     `json:"name"`
	RoleID       uuid.UUID  `json:"role_id"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastLoginAt  *time.Time `json:"last_login_at"`
}

type Role struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Permissions []string  `json:"permissions"`
	IsSystem    bool      `json:"is_system"`
}

type Session struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	TokenHash string    `json:"-"`
	CSRFHash  string    `json:"-"`
	UserAgent string    `json:"user_agent"`
	IP        string    `json:"ip"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type APIToken struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	TokenHash  string     `json:"-"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AuditLog struct {
	ID           int64          `json:"id"`
	ActorUserID  *uuid.UUID     `json:"actor_user_id"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   string         `json:"resource_id"`
	Metadata     map[string]any `json:"metadata"`
	IP           string         `json:"ip"`
	CreatedAt    time.Time      `json:"created_at"`
}

type StatusPage struct {
	ID        uuid.UUID        `json:"id"`
	Name      string           `json:"name"`
	Slug      string           `json:"slug"`
	IsPublic  bool             `json:"is_public"`
	Config    StatusPageConfig `json:"config"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

type StatusPageConfig struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	LogoURL      string `json:"logo_url"`
	PrimaryColor string `json:"primary_color"`
	ShowUptime   bool   `json:"show_uptime"`
	UptimeDays   int    `json:"uptime_days"`
}

type StatusPageComponent struct {
	ID             uuid.UUID  `json:"id"`
	StatusPageID   uuid.UUID  `json:"status_page_id"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	MonitorID      *uuid.UUID `json:"monitor_id"`
	MonitorGroupID *uuid.UUID `json:"monitor_group_id"`
	SortOrder      int        `json:"sort_order"`
	ShowUptime     bool       `json:"show_uptime"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type WorkspaceSettings struct {
	Name      string         `json:"name"`
	Timezone  string         `json:"timezone"`
	PublicURL string         `json:"public_url"`
	Branding  map[string]any `json:"branding"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type IncidentStatus string

const (
	IncidentInvestigating IncidentStatus = "investigating"
	IncidentIdentified    IncidentStatus = "identified"
	IncidentMonitoring    IncidentStatus = "monitoring"
	IncidentResolved      IncidentStatus = "resolved"
)

type IncidentSeverity string

const (
	SeverityMinor       IncidentSeverity = "minor"
	SeverityMajor       IncidentSeverity = "major"
	SeverityCritical    IncidentSeverity = "critical"
	SeverityMaintenance IncidentSeverity = "maintenance"
)

type Incident struct {
	ID         uuid.UUID
	Title      string
	Status     IncidentStatus
	Severity   IncidentSeverity
	StartedAt  time.Time
	ResolvedAt *time.Time
	CreatedBy  *uuid.UUID
	IsAuto     bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type IncidentUpdate struct {
	ID         uuid.UUID
	IncidentID uuid.UUID
	Status     IncidentStatus
	Body       string
	CreatedBy  *uuid.UUID
	CreatedAt  time.Time
}

type MaintenanceWindow struct {
	ID             uuid.UUID
	Title          string
	Description    string
	StartsAt       time.Time
	EndsAt         time.Time
	RecurrenceRule string
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
