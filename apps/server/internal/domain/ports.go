package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Clock interface{ Now() time.Time }

type MonitorFilter struct {
	GroupID *uuid.UUID
	Enabled *bool
	Type    *MonitorType
	Query   string
	Limit   int
	Cursor  string
}

type MonitorRepository interface {
	Create(ctx context.Context, m *Monitor) error
	Update(ctx context.Context, m *Monitor) error
	Delete(ctx context.Context, id uuid.UUID) error
	Get(ctx context.Context, id uuid.UUID) (*Monitor, error)
	List(ctx context.Context, f MonitorFilter) ([]Monitor, error)
	ListDue(ctx context.Context, now time.Time, limit int) ([]Monitor, error)
	UpdateNextRun(ctx context.Context, id uuid.UUID, next time.Time) error
}

type MonitorGroupRepository interface {
	Create(ctx context.Context, g *MonitorGroup) error
	Update(ctx context.Context, g *MonitorGroup) error
	Delete(ctx context.Context, id uuid.UUID) error
	Get(ctx context.Context, id uuid.UUID) (*MonitorGroup, error)
	List(ctx context.Context) ([]MonitorGroup, error)
}

type CheckResultRepository interface {
	Insert(ctx context.Context, r *CheckResult) error
	ListByMonitor(ctx context.Context, monitorID uuid.UUID, from, to time.Time, limit int, cursor string) ([]CheckResult, string, error)
	DailyUptime(ctx context.Context, monitorID uuid.UUID, days int, now time.Time) ([]UptimeDay, error)
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

type MonitorStateRepository interface {
	Get(ctx context.Context, monitorID uuid.UUID) (*MonitorState, error)
	ApplyResult(ctx context.Context, monitorID uuid.UUID, result CheckResult, failureThreshold, recoveryThreshold int, degradedLatencyMS *int) (MonitorState, bool, error)
}

type UserRepository interface {
	Create(ctx context.Context, u *User) error
	Update(ctx context.Context, u *User) error
	Delete(ctx context.Context, id uuid.UUID) error
	Get(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	List(ctx context.Context, limit int, cursor string) ([]User, error)
	Count(ctx context.Context) (int64, error)
}

type RoleRepository interface {
	GetByName(ctx context.Context, name string) (*Role, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Role, error)
	List(ctx context.Context) ([]Role, error)
}

type SessionRepository interface {
	Create(ctx context.Context, s *Session) error
	GetByTokenHash(ctx context.Context, hash string) (*Session, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

type APITokenRepository interface {
	Create(ctx context.Context, t *APIToken) error
	GetByTokenHash(ctx context.Context, hash string) (*APIToken, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]APIToken, error)
	Revoke(ctx context.Context, id, userID uuid.UUID) error
	Touch(ctx context.Context, id uuid.UUID, at time.Time) error
}

type AuditRepository interface {
	Insert(ctx context.Context, a *AuditLog) error
	List(ctx context.Context, limit int, cursor string) ([]AuditLog, error)
}

type StatusPageRepository interface {
	Create(ctx context.Context, p *StatusPage) error
	Update(ctx context.Context, p *StatusPage) error
	Delete(ctx context.Context, id uuid.UUID) error
	Get(ctx context.Context, id uuid.UUID) (*StatusPage, error)
	GetBySlug(ctx context.Context, slug string) (*StatusPage, error)
	List(ctx context.Context) ([]StatusPage, error)
	ListComponents(ctx context.Context, pageID uuid.UUID) ([]StatusPageComponent, error)
	CreateComponent(ctx context.Context, c *StatusPageComponent) error
	UpdateComponent(ctx context.Context, c *StatusPageComponent) error
	DeleteComponent(ctx context.Context, id, pageID uuid.UUID) error
}

type WorkspaceRepository interface {
	Get(ctx context.Context) (*WorkspaceSettings, error)
	Update(ctx context.Context, w *WorkspaceSettings) error
}

type StatusChangeEvent struct {
	MonitorID uuid.UUID
	From      MonitorStatus
	To        MonitorStatus
	At        time.Time
	Result    CheckResult
}

type StatusChangePublisher interface {
	PublishStatusChange(ctx context.Context, ev StatusChangeEvent) error
}
