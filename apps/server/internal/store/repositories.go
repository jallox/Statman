package store

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"statman/apps/server/internal/domain"
)

type base struct {
	pool    *pgxpool.Pool
	queries *Queries
}

type Repositories struct {
	Monitors    domain.MonitorRepository
	Groups      domain.MonitorGroupRepository
	Results     domain.CheckResultRepository
	States      domain.MonitorStateRepository
	Users       domain.UserRepository
	Roles       domain.RoleRepository
	Sessions    domain.SessionRepository
	APITokens   domain.APITokenRepository
	Audit       domain.AuditRepository
	StatusPages domain.StatusPageRepository
	Workspace   domain.WorkspaceRepository
}

func NewRepositories(pool *pgxpool.Pool) *Repositories {
	shared := base{pool: pool, queries: New(pool)}
	return &Repositories{
		Monitors:    &monitorRepository{base: shared},
		Groups:      &groupRepository{base: shared},
		Results:     &resultRepository{base: shared},
		States:      &stateRepository{base: shared},
		Users:       &userRepository{base: shared},
		Roles:       &roleRepository{base: shared},
		Sessions:    &sessionRepository{base: shared},
		APITokens:   &apiTokenRepository{base: shared},
		Audit:       &auditRepository{base: shared},
		StatusPages: &statusPageRepository{base: shared},
		Workspace:   &workspaceRepository{base: shared},
	}
}

var (
	_ domain.MonitorRepository      = (*monitorRepository)(nil)
	_ domain.MonitorGroupRepository = (*groupRepository)(nil)
	_ domain.CheckResultRepository  = (*resultRepository)(nil)
	_ domain.MonitorStateRepository = (*stateRepository)(nil)
	_ domain.UserRepository         = (*userRepository)(nil)
	_ domain.RoleRepository         = (*roleRepository)(nil)
	_ domain.SessionRepository      = (*sessionRepository)(nil)
	_ domain.APITokenRepository     = (*apiTokenRepository)(nil)
	_ domain.AuditRepository        = (*auditRepository)(nil)
	_ domain.StatusPageRepository   = (*statusPageRepository)(nil)
	_ domain.WorkspaceRepository    = (*workspaceRepository)(nil)
)
