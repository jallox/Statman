package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
	"statman/pkg/checkers"
)

var configForTests = config.Config{
	Env:           config.EnvDevelopment,
	PublicURL:     "http://localhost:8080",
	SessionSecret: strings.Repeat("x", config.MinSessionSecretLength),
	LogLevel:      config.LogLevelInfo,
	LogFormat:     config.LogFormatText,
	Role:          config.RoleAllInOne,
}

func slogDiscard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fixedClock struct{ value time.Time }

func (c fixedClock) Now() time.Time { return c.value }

type fakeUsers struct {
	byID    map[uuid.UUID]*domain.User
	byEmail map[string]*domain.User
	now     time.Time
}

func newFakeUsers(now time.Time) *fakeUsers {
	return &fakeUsers{byID: map[uuid.UUID]*domain.User{}, byEmail: map[string]*domain.User{}, now: now}
}

func (r *fakeUsers) Create(_ context.Context, user *domain.User) error {
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	if _, exists := r.byEmail[user.Email]; exists {
		return fmt.Errorf("%w: email exists", domain.ErrConflict)
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = r.now
	}
	if user.UpdatedAt.IsZero() {
		user.UpdatedAt = r.now
	}
	cloned := *user
	r.byID[user.ID] = &cloned
	r.byEmail[user.Email] = &cloned
	return nil
}

func (r *fakeUsers) Update(_ context.Context, user *domain.User) error {
	if _, ok := r.byID[user.ID]; !ok {
		return domain.ErrNotFound
	}
	for email, existing := range r.byEmail {
		if existing.ID == user.ID && email != user.Email {
			delete(r.byEmail, email)
		}
	}
	cloned := *user
	r.byID[user.ID] = &cloned
	r.byEmail[user.Email] = &cloned
	return nil
}

func (r *fakeUsers) Delete(_ context.Context, id uuid.UUID) error {
	user, ok := r.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	delete(r.byEmail, user.Email)
	return nil
}

func (r *fakeUsers) Get(_ context.Context, id uuid.UUID) (*domain.User, error) {
	user, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *user
	return &cloned, nil
}

func (r *fakeUsers) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	user, ok := r.byEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *user
	return &cloned, nil
}

func (r *fakeUsers) List(_ context.Context, limit int, cursor string) ([]domain.User, error) {
	users := make([]domain.User, 0, len(r.byID))
	for _, user := range r.byID {
		users = append(users, *user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].ID.String() < users[j].ID.String() })
	start := 0
	if cursor != "" {
		id := decodeTestPageCursor(cursor)
		for i := range users {
			if users[i].ID == id {
				start = i + 1
				break
			}
		}
	}
	if limit <= 0 {
		limit = defaultPageLimit
	}
	end := start + limit
	if end > len(users) {
		end = len(users)
	}
	if start > len(users) {
		start = len(users)
	}
	return users[start:end], nil
}

func (r *fakeUsers) Count(context.Context) (int64, error) { return int64(len(r.byID)), nil }

type fakeRoles struct {
	byID   map[uuid.UUID]*domain.Role
	byName map[string]*domain.Role
}

func newFakeRoles(roles ...domain.Role) *fakeRoles {
	r := &fakeRoles{byID: map[uuid.UUID]*domain.Role{}, byName: map[string]*domain.Role{}}
	for i := range roles {
		role := roles[i]
		r.byID[role.ID] = &role
		r.byName[role.Name] = &role
	}
	return r
}

func (r *fakeRoles) GetByName(_ context.Context, name string) (*domain.Role, error) {
	role, ok := r.byName[name]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *role
	return &cloned, nil
}

func (r *fakeRoles) GetByID(_ context.Context, id uuid.UUID) (*domain.Role, error) {
	role, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *role
	return &cloned, nil
}

func (r *fakeRoles) List(context.Context) ([]domain.Role, error) {
	roles := make([]domain.Role, 0, len(r.byID))
	for _, role := range r.byID {
		roles = append(roles, *role)
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].Name < roles[j].Name })
	return roles, nil
}

type fakeSessions struct {
	byHash map[string]*domain.Session
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{byHash: map[string]*domain.Session{}}
}

func (r *fakeSessions) Create(_ context.Context, session *domain.Session) error {
	if session.ID == uuid.Nil {
		session.ID = uuid.New()
	}
	cloned := *session
	r.byHash[session.TokenHash] = &cloned
	return nil
}

func (r *fakeSessions) GetByTokenHash(_ context.Context, hash string) (*domain.Session, error) {
	session, ok := r.byHash[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *session
	return &cloned, nil
}

func (r *fakeSessions) Delete(_ context.Context, id uuid.UUID) error {
	for hash, session := range r.byHash {
		if session.ID == id {
			delete(r.byHash, hash)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *fakeSessions) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	var deleted int64
	for hash, session := range r.byHash {
		if !session.ExpiresAt.After(now) {
			delete(r.byHash, hash)
			deleted++
		}
	}
	return deleted, nil
}

type fakeTokens struct {
	byID   map[uuid.UUID]*domain.APIToken
	byHash map[string]*domain.APIToken
	now    time.Time
}

func newFakeTokens(now time.Time) *fakeTokens {
	return &fakeTokens{byID: map[uuid.UUID]*domain.APIToken{}, byHash: map[string]*domain.APIToken{}, now: now}
}

func (r *fakeTokens) Create(_ context.Context, token *domain.APIToken) error {
	if token.ID == uuid.Nil {
		token.ID = uuid.New()
	}
	if token.CreatedAt.IsZero() {
		token.CreatedAt = r.now
	}
	cloned := *token
	r.byID[token.ID] = &cloned
	r.byHash[token.TokenHash] = &cloned
	return nil
}

func (r *fakeTokens) GetByTokenHash(_ context.Context, hash string) (*domain.APIToken, error) {
	token, ok := r.byHash[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *token
	return &cloned, nil
}

func (r *fakeTokens) ListByUser(_ context.Context, userID uuid.UUID) ([]domain.APIToken, error) {
	tokens := make([]domain.APIToken, 0)
	for _, token := range r.byID {
		if token.UserID == userID {
			tokens = append(tokens, *token)
		}
	}
	sort.Slice(tokens, func(i, j int) bool { return tokens[i].ID.String() < tokens[j].ID.String() })
	return tokens, nil
}

func (r *fakeTokens) Revoke(_ context.Context, id, userID uuid.UUID) error {
	token, ok := r.byID[id]
	if !ok || token.UserID != userID || token.RevokedAt != nil {
		return domain.ErrNotFound
	}
	now := r.now
	token.RevokedAt = &now
	return nil
}

func (r *fakeTokens) Touch(_ context.Context, id uuid.UUID, at time.Time) error {
	token, ok := r.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	token.LastUsedAt = &at
	return nil
}

type fakeAudit struct {
	entries []domain.AuditLog
	now     time.Time
}

func (r *fakeAudit) Insert(_ context.Context, entry *domain.AuditLog) error {
	var maxID int64
	for _, existing := range r.entries {
		if existing.ID > maxID {
			maxID = existing.ID
		}
	}
	entry.ID = maxID + 1
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = r.now
	}
	r.entries = append(r.entries, *entry)
	return nil
}

func (r *fakeAudit) List(_ context.Context, limit int, cursor string) ([]domain.AuditLog, error) {
	entries := append([]domain.AuditLog(nil), r.entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID > entries[j].ID })
	start := 0
	if cursor != "" {
		id := decodeTestIDCursor(cursor)
		for i := range entries {
			if entries[i].ID == id {
				start = i + 1
				break
			}
		}
	}
	if limit <= 0 {
		limit = defaultPageLimit
	}
	end := start + limit
	if end > len(entries) {
		end = len(entries)
	}
	if start > len(entries) {
		start = len(entries)
	}
	return entries[start:end], nil
}

type fakeMonitors struct {
	byID map[uuid.UUID]*domain.Monitor
	now  time.Time
}

func newFakeMonitors(now time.Time) *fakeMonitors {
	return &fakeMonitors{byID: map[uuid.UUID]*domain.Monitor{}, now: now}
}

func (r *fakeMonitors) Create(_ context.Context, monitor *domain.Monitor) error {
	if monitor.ID == uuid.Nil {
		monitor.ID = uuid.New()
	}
	if monitor.CreatedAt.IsZero() {
		monitor.CreatedAt = r.now
	}
	if monitor.UpdatedAt.IsZero() {
		monitor.UpdatedAt = r.now
	}
	cloned := *monitor
	r.byID[monitor.ID] = &cloned
	return nil
}

func (r *fakeMonitors) Update(_ context.Context, monitor *domain.Monitor) error {
	if _, ok := r.byID[monitor.ID]; !ok {
		return domain.ErrNotFound
	}
	monitor.UpdatedAt = r.now
	cloned := *monitor
	r.byID[monitor.ID] = &cloned
	return nil
}

func (r *fakeMonitors) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := r.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	return nil
}

func (r *fakeMonitors) Get(_ context.Context, id uuid.UUID) (*domain.Monitor, error) {
	monitor, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *monitor
	return &cloned, nil
}

func (r *fakeMonitors) List(_ context.Context, filter domain.MonitorFilter) ([]domain.Monitor, error) {
	monitors := make([]domain.Monitor, 0, len(r.byID))
	for _, monitor := range r.byID {
		if filter.GroupID != nil && (monitor.GroupID == nil || *monitor.GroupID != *filter.GroupID) {
			continue
		}
		if filter.Enabled != nil && monitor.Enabled != *filter.Enabled {
			continue
		}
		if filter.Type != nil && monitor.Type != *filter.Type {
			continue
		}
		if filter.Query != "" && !strings.Contains(strings.ToLower(monitor.Name), strings.ToLower(filter.Query)) {
			continue
		}
		monitors = append(monitors, *monitor)
	}
	sort.Slice(monitors, func(i, j int) bool { return monitors[i].ID.String() < monitors[j].ID.String() })
	start := 0
	if filter.Cursor != "" {
		id := decodeTestPageCursor(filter.Cursor)
		for i := range monitors {
			if monitors[i].ID == id {
				start = i + 1
				break
			}
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultPageLimit
	}
	end := start + limit
	if end > len(monitors) {
		end = len(monitors)
	}
	if start > len(monitors) {
		start = len(monitors)
	}
	return monitors[start:end], nil
}

func (r *fakeMonitors) ListDue(context.Context, time.Time, int) ([]domain.Monitor, error) {
	return nil, nil
}

func (r *fakeMonitors) UpdateNextRun(_ context.Context, id uuid.UUID, next time.Time) error {
	monitor, ok := r.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	monitor.NextRunAt = next
	return nil
}

type fakeGroups struct {
	byID map[uuid.UUID]*domain.MonitorGroup
	now  time.Time
}

func newFakeGroups(now time.Time) *fakeGroups {
	return &fakeGroups{byID: map[uuid.UUID]*domain.MonitorGroup{}, now: now}
}

func (r *fakeGroups) Create(_ context.Context, group *domain.MonitorGroup) error {
	if group.ID == uuid.Nil {
		group.ID = uuid.New()
	}
	if group.CreatedAt.IsZero() {
		group.CreatedAt = r.now
	}
	if group.UpdatedAt.IsZero() {
		group.UpdatedAt = r.now
	}
	cloned := *group
	r.byID[group.ID] = &cloned
	return nil
}

func (r *fakeGroups) Update(_ context.Context, group *domain.MonitorGroup) error {
	if _, ok := r.byID[group.ID]; !ok {
		return domain.ErrNotFound
	}
	group.UpdatedAt = r.now
	cloned := *group
	r.byID[group.ID] = &cloned
	return nil
}

func (r *fakeGroups) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := r.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	return nil
}

func (r *fakeGroups) Get(_ context.Context, id uuid.UUID) (*domain.MonitorGroup, error) {
	group, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *group
	return &cloned, nil
}

func (r *fakeGroups) List(context.Context) ([]domain.MonitorGroup, error) {
	groups := make([]domain.MonitorGroup, 0, len(r.byID))
	for _, group := range r.byID {
		groups = append(groups, *group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].SortOrder < groups[j].SortOrder })
	return groups, nil
}

type fakeResults struct {
	results    []domain.CheckResult
	nextCursor string
	uptime     []domain.UptimeDay
	lastFrom   time.Time
	lastTo     time.Time
	lastLimit  int
}

func (r *fakeResults) Insert(_ context.Context, result *domain.CheckResult) error {
	result.ID = int64(len(r.results) + 1)
	r.results = append(r.results, *result)
	return nil
}

func (r *fakeResults) ListByMonitor(_ context.Context, _ uuid.UUID, from, to time.Time, limit int, _ string) ([]domain.CheckResult, string, error) {
	r.lastFrom = from
	r.lastTo = to
	r.lastLimit = limit
	return r.results, r.nextCursor, nil
}

func (r *fakeResults) DailyUptime(context.Context, uuid.UUID, int, time.Time) ([]domain.UptimeDay, error) {
	return r.uptime, nil
}

func (r *fakeResults) DeleteOlderThan(context.Context, time.Time) (int64, error) { return 0, nil }

type fakeStates struct {
	byMonitor map[uuid.UUID]*domain.MonitorState
	now       time.Time
}

func newFakeStates(now time.Time) *fakeStates {
	return &fakeStates{byMonitor: map[uuid.UUID]*domain.MonitorState{}, now: now}
}

func (r *fakeStates) Get(_ context.Context, monitorID uuid.UUID) (*domain.MonitorState, error) {
	state, ok := r.byMonitor[monitorID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *state
	return &cloned, nil
}

func (r *fakeStates) ApplyResult(_ context.Context, monitorID uuid.UUID, result domain.CheckResult, _, _ int, _ *int) (domain.MonitorState, bool, error) {
	state := &domain.MonitorState{MonitorID: monitorID, Status: result.Status, UpdatedAt: r.now, LastCheckedAt: &result.CheckedAt}
	r.byMonitor[monitorID] = state
	return *state, true, nil
}

type fakeStatusPages struct {
	pages      map[uuid.UUID]*domain.StatusPage
	bySlug     map[string]*domain.StatusPage
	components map[uuid.UUID][]*domain.StatusPageComponent
	now        time.Time
}

func newFakeStatusPages(now time.Time) *fakeStatusPages {
	return &fakeStatusPages{
		pages:      map[uuid.UUID]*domain.StatusPage{},
		bySlug:     map[string]*domain.StatusPage{},
		components: map[uuid.UUID][]*domain.StatusPageComponent{},
		now:        now,
	}
}

func (r *fakeStatusPages) Create(_ context.Context, page *domain.StatusPage) error {
	if page.ID == uuid.Nil {
		page.ID = uuid.New()
	}
	if page.CreatedAt.IsZero() {
		page.CreatedAt = r.now
	}
	if page.UpdatedAt.IsZero() {
		page.UpdatedAt = r.now
	}
	cloned := *page
	r.pages[page.ID] = &cloned
	r.bySlug[page.Slug] = &cloned
	return nil
}

func (r *fakeStatusPages) Update(_ context.Context, page *domain.StatusPage) error {
	existing, ok := r.pages[page.ID]
	if !ok {
		return domain.ErrNotFound
	}
	delete(r.bySlug, existing.Slug)
	page.UpdatedAt = r.now
	cloned := *page
	r.pages[page.ID] = &cloned
	r.bySlug[page.Slug] = &cloned
	return nil
}

func (r *fakeStatusPages) Delete(_ context.Context, id uuid.UUID) error {
	page, ok := r.pages[id]
	if !ok {
		return domain.ErrNotFound
	}
	delete(r.bySlug, page.Slug)
	delete(r.pages, id)
	delete(r.components, id)
	return nil
}

func (r *fakeStatusPages) Get(_ context.Context, id uuid.UUID) (*domain.StatusPage, error) {
	page, ok := r.pages[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *page
	return &cloned, nil
}

func (r *fakeStatusPages) GetBySlug(_ context.Context, slug string) (*domain.StatusPage, error) {
	page, ok := r.bySlug[slug]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cloned := *page
	return &cloned, nil
}

func (r *fakeStatusPages) List(context.Context) ([]domain.StatusPage, error) {
	pages := make([]domain.StatusPage, 0, len(r.pages))
	for _, page := range r.pages {
		pages = append(pages, *page)
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Slug < pages[j].Slug })
	return pages, nil
}

func (r *fakeStatusPages) ListComponents(_ context.Context, pageID uuid.UUID) ([]domain.StatusPageComponent, error) {
	components := make([]domain.StatusPageComponent, 0, len(r.components[pageID]))
	for _, component := range r.components[pageID] {
		components = append(components, *component)
	}
	sort.Slice(components, func(i, j int) bool { return components[i].SortOrder < components[j].SortOrder })
	return components, nil
}

func (r *fakeStatusPages) CreateComponent(_ context.Context, component *domain.StatusPageComponent) error {
	if component.ID == uuid.Nil {
		component.ID = uuid.New()
	}
	if component.CreatedAt.IsZero() {
		component.CreatedAt = r.now
	}
	if component.UpdatedAt.IsZero() {
		component.UpdatedAt = r.now
	}
	cloned := *component
	r.components[component.StatusPageID] = append(r.components[component.StatusPageID], &cloned)
	return nil
}

func (r *fakeStatusPages) UpdateComponent(_ context.Context, component *domain.StatusPageComponent) error {
	components := r.components[component.StatusPageID]
	for i := range components {
		if components[i].ID == component.ID {
			component.UpdatedAt = r.now
			cloned := *component
			components[i] = &cloned
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *fakeStatusPages) DeleteComponent(_ context.Context, id, pageID uuid.UUID) error {
	components := r.components[pageID]
	for i := range components {
		if components[i].ID == id {
			r.components[pageID] = append(components[:i], components[i+1:]...)
			return nil
		}
	}
	return domain.ErrNotFound
}

type fakeWorkspace struct {
	settings domain.WorkspaceSettings
}

func (r *fakeWorkspace) Get(context.Context) (*domain.WorkspaceSettings, error) {
	cloned := r.settings
	return &cloned, nil
}

func (r *fakeWorkspace) Update(_ context.Context, settings *domain.WorkspaceSettings) error {
	r.settings = *settings
	return nil
}

type fakeRunner struct {
	result domain.CheckResult
	err    error
	calls  int
	lastID uuid.UUID
}

func (r *fakeRunner) RunOnce(_ context.Context, monitorID uuid.UUID) (domain.CheckResult, error) {
	r.calls++
	r.lastID = monitorID
	return r.result, r.err
}

type testEnv struct {
	now         time.Time
	auth        *auth.Service
	ownerRole   domain.Role
	viewerRole  domain.Role
	owner       *domain.User
	viewer      *domain.User
	users       *fakeUsers
	roles       *fakeRoles
	sessions    *fakeSessions
	tokens      *fakeTokens
	audit       *fakeAudit
	monitors    *fakeMonitors
	groups      *fakeGroups
	results     *fakeResults
	states      *fakeStates
	statusPages *fakeStatusPages
	workspace   *fakeWorkspace
	runner      *fakeRunner
	checkers    checkers.Registry
	webFS       fs.FS
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	ownerRole := domain.Role{ID: uuid.New(), Name: "owner", Permissions: []string{"*"}, IsSystem: true}
	viewerRole := domain.Role{ID: uuid.New(), Name: "viewer", Permissions: []string{
		auth.PermissionMonitorRead, auth.PermissionGroupRead, auth.PermissionResultRead, auth.PermissionStatusPageRead,
	}, IsSystem: true}
	roles := newFakeRoles(ownerRole, viewerRole)
	users := newFakeUsers(now)
	owner := &domain.User{Email: "owner@example.com", Name: "Owner", RoleID: ownerRole.ID, IsActive: true}
	viewer := &domain.User{Email: "viewer@example.com", Name: "Viewer", RoleID: viewerRole.ID, IsActive: true}
	// Password is intentionally hashed through the API helper so auth and API share the format.
	hash, err := hashUserPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	owner.PasswordHash = hash
	viewer.PasswordHash = hash
	if err := users.Create(context.Background(), owner); err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := users.Create(context.Background(), viewer); err != nil {
		t.Fatalf("create viewer: %v", err)
	}

	env := &testEnv{
		now:         now,
		ownerRole:   ownerRole,
		viewerRole:  viewerRole,
		owner:       owner,
		viewer:      viewer,
		users:       users,
		roles:       roles,
		sessions:    newFakeSessions(),
		tokens:      newFakeTokens(now),
		audit:       &fakeAudit{now: now},
		monitors:    newFakeMonitors(now),
		groups:      newFakeGroups(now),
		results:     &fakeResults{},
		states:      newFakeStates(now),
		statusPages: newFakeStatusPages(now),
		workspace:   &fakeWorkspace{settings: domain.WorkspaceSettings{Name: "Statman", Timezone: "UTC", PublicURL: "http://localhost:8080", Branding: map[string]any{}}},
		runner:      &fakeRunner{},
		checkers:    checkers.NewRegistry(),
	}
	env.auth = auth.NewService(auth.Deps{
		Users: env.users, Sessions: env.sessions, APITokens: env.tokens, Roles: env.roles, Audit: env.audit, Clock: fixedClock{value: now},
	})
	return env
}

func (e *testEnv) deps() Deps {
	return Deps{
		Config:      &configForTests,
		Logger:      slogDiscard(),
		Clock:       fixedClock{value: e.now},
		Auth:        e.auth,
		Runner:      e.runner,
		Checkers:    e.checkers,
		Monitors:    e.monitors,
		Groups:      e.groups,
		Results:     e.results,
		States:      e.states,
		Users:       e.users,
		Roles:       e.roles,
		APITokens:   e.tokens,
		Audit:       e.audit,
		StatusPages: e.statusPages,
		Workspace:   e.workspace,
		WebFS:       e.webFS,
	}
}

func (e *testEnv) router(t *testing.T) http.Handler {
	t.Helper()
	handler, err := NewRouter(e.deps())
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	return handler
}

func (e *testEnv) login(t *testing.T, email string) (string, string) {
	t.Helper()
	result, err := e.auth.Login(context.Background(), email, "password123", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("login %s: %v", email, err)
	}
	return result.RawToken, result.CSRFToken
}

func decodeTestPageCursor(value string) uuid.UUID {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err == nil {
		parts := strings.SplitN(string(decoded), "|", 2)
		if len(parts) == 2 {
			if id, err := uuid.Parse(parts[1]); err == nil {
				return id
			}
		}
	}
	id, _ := uuid.Parse(value)
	return id
}

func decodeTestIDCursor(value string) int64 {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err == nil {
		if id, err := strconv.ParseInt(string(decoded), 10, 64); err == nil {
			return id
		}
	}
	id, _ := strconv.ParseInt(value, 10, 64)
	return id
}
