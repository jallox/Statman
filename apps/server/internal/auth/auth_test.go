package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

type fixedClock struct{ value time.Time }

func (c fixedClock) Now() time.Time { return c.value }

type fakeUsers struct {
	byID    map[uuid.UUID]*domain.User
	byEmail map[string]*domain.User
	count   int64
}

func (r *fakeUsers) Create(_ context.Context, user *domain.User) error {
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	r.byID[user.ID] = user
	r.byEmail[user.Email] = user
	r.count++
	return nil
}
func (r *fakeUsers) Update(_ context.Context, user *domain.User) error {
	r.byID[user.ID] = user
	return nil
}
func (*fakeUsers) Delete(context.Context, uuid.UUID) error { return nil }
func (r *fakeUsers) Get(_ context.Context, id uuid.UUID) (*domain.User, error) {
	user, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return user, nil
}
func (r *fakeUsers) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	user, ok := r.byEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return user, nil
}
func (*fakeUsers) List(context.Context, int, string) ([]domain.User, error) { return nil, nil }
func (r *fakeUsers) Count(context.Context) (int64, error)                   { return r.count, nil }

type fakeRoles struct{ roles map[string]*domain.Role }

func (r fakeRoles) GetByName(_ context.Context, name string) (*domain.Role, error) {
	role, ok := r.roles[name]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return role, nil
}
func (r fakeRoles) GetByID(_ context.Context, id uuid.UUID) (*domain.Role, error) {
	for _, role := range r.roles {
		if role.ID == id {
			return role, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r fakeRoles) List(context.Context) ([]domain.Role, error) { return nil, nil }

type fakeSessions struct{ values map[string]*domain.Session }

func (r *fakeSessions) Create(_ context.Context, session *domain.Session) error {
	session.ID = uuid.New()
	r.values[session.TokenHash] = session
	return nil
}
func (r *fakeSessions) GetByTokenHash(_ context.Context, hash string) (*domain.Session, error) {
	session, ok := r.values[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return session, nil
}
func (*fakeSessions) Delete(context.Context, uuid.UUID) error                 { return nil }
func (*fakeSessions) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

type fakeTokens struct {
	values  map[string]*domain.APIToken
	touched bool
}

func (r *fakeTokens) Create(_ context.Context, token *domain.APIToken) error {
	token.ID = uuid.New()
	r.values[token.TokenHash] = token
	return nil
}
func (r *fakeTokens) GetByTokenHash(_ context.Context, hash string) (*domain.APIToken, error) {
	token, ok := r.values[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return token, nil
}
func (*fakeTokens) ListByUser(context.Context, uuid.UUID) ([]domain.APIToken, error) { return nil, nil }
func (*fakeTokens) Revoke(context.Context, uuid.UUID, uuid.UUID) error               { return nil }
func (r *fakeTokens) Touch(_ context.Context, _ uuid.UUID, at time.Time) error {
	r.touched = true
	_ = at
	return nil
}

type fakeAudit struct{ entries []domain.AuditLog }

func (r *fakeAudit) Insert(_ context.Context, entry *domain.AuditLog) error {
	r.entries = append(r.entries, *entry)
	return nil
}
func (*fakeAudit) List(context.Context, int, string) ([]domain.AuditLog, error) { return nil, nil }

func newTestService(t *testing.T) (*Service, *fakeUsers, *fakeTokens) {
	t.Helper()
	owner := &domain.Role{ID: uuid.New(), Name: "owner", Permissions: []string{"*"}}
	users := &fakeUsers{byID: make(map[uuid.UUID]*domain.User), byEmail: make(map[string]*domain.User)}
	tokens := &fakeTokens{values: make(map[string]*domain.APIToken)}
	svc := NewService(Deps{Users: users, Sessions: &fakeSessions{values: make(map[string]*domain.Session)}, APITokens: tokens, Roles: fakeRoles{roles: map[string]*domain.Role{"owner": owner}}, Audit: &fakeAudit{}, Clock: fixedClock{value: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}})
	return svc, users, tokens
}

func TestPasswordHashingAndValidation(t *testing.T) {
	if _, err := hashPassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
	hash, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	valid, err := verifyPassword(hash, "correct horse battery staple")
	if err != nil || !valid {
		t.Fatalf("verifyPassword valid = %t, %v", valid, err)
	}
	valid, err = verifyPassword(hash, "wrong password")
	if err != nil || valid {
		t.Fatalf("verifyPassword wrong = %t, %v", valid, err)
	}
	if _, err := verifyPassword("broken", "password"); err == nil {
		t.Fatal("malformed hash accepted")
	}
}

func TestLoginSessionAndPasswordChange(t *testing.T) {
	svc, users, _ := newTestService(t)
	role, _ := svc.roles.GetByName(context.Background(), "owner")
	hash, _ := hashPassword("correct password")
	user := &domain.User{ID: uuid.New(), Email: "owner@example.com", PasswordHash: hash, RoleID: role.ID, IsActive: true}
	users.byID[user.ID], users.byEmail[user.Email], users.count = user, user, 1
	login, err := svc.Login(context.Background(), "OWNER@example.com", "correct password", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if login.RawToken == "" || login.CSRFToken == "" || login.SessionID == uuid.Nil {
		t.Fatalf("invalid login result: %#v", login)
	}
	authenticated, _, err := svc.AuthenticateSession(context.Background(), login.RawToken)
	if err != nil || authenticated.ID != user.ID {
		t.Fatalf("AuthenticateSession: %#v, %v", authenticated, err)
	}
	if err := svc.ChangePassword(context.Background(), user.ID, "correct password", "new correct password"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := svc.Login(context.Background(), user.Email, "correct password", "", ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("old password error = %v", err)
	}
	if _, err := svc.Login(context.Background(), user.Email, "new correct password", "", ""); err != nil {
		t.Fatalf("new password Login: %v", err)
	}
}

func TestLoginIsRateLimitedPerIP(t *testing.T) {
	owner := &domain.Role{ID: uuid.New(), Name: "owner", Permissions: []string{"*"}}
	users := &fakeUsers{byID: make(map[uuid.UUID]*domain.User), byEmail: make(map[string]*domain.User)}
	hash, _ := hashPassword("correct password")
	user := &domain.User{ID: uuid.New(), Email: "owner@example.com", PasswordHash: hash, RoleID: owner.ID, IsActive: true}
	users.byID[user.ID], users.byEmail[user.Email], users.count = user, user, 1
	svc := NewService(Deps{
		Users: users, Sessions: &fakeSessions{values: make(map[string]*domain.Session)},
		APITokens: &fakeTokens{values: make(map[string]*domain.APIToken)},
		Roles:     fakeRoles{roles: map[string]*domain.Role{"owner": owner}},
		Audit:     &fakeAudit{}, Clock: fixedClock{value: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		LoginRateLimitAttempts: 2, LoginRateLimitWindow: time.Minute,
	})

	for i := 0; i < 2; i++ {
		if _, err := svc.Login(context.Background(), user.Email, "wrong password", "198.51.100.1", "test"); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatalf("attempt %d error = %v, want ErrUnauthorized", i, err)
		}
	}
	if _, err := svc.Login(context.Background(), user.Email, "correct password", "198.51.100.1", "test"); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("third attempt error = %v, want ErrRateLimited even with correct credentials", err)
	}
	if _, err := svc.Login(context.Background(), user.Email, "correct password", "198.51.100.2", "test"); err != nil {
		t.Fatalf("other IP should not be rate limited: %v", err)
	}
}

func TestAPITokensAreBoundToRoleAndCanAuthenticate(t *testing.T) {
	svc, users, tokens := newTestService(t)
	role, _ := svc.roles.GetByName(context.Background(), "owner")
	user := &domain.User{ID: uuid.New(), Email: "owner@example.com", RoleID: role.ID, IsActive: true}
	users.byID[user.ID], users.byEmail[user.Email], users.count = user, user, 1
	raw, token, err := svc.CreateAPIToken(context.Background(), user.ID, "automation", []string{PermissionMonitorRead}, nil)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	if !validAPIToken(raw) || token.TokenHash == raw {
		t.Fatalf("unsafe token persistence: %#v", token)
	}
	authenticated, _, err := svc.AuthenticateAPIToken(context.Background(), raw)
	if err != nil || authenticated.ID != user.ID || !tokens.touched {
		t.Fatalf("AuthenticateAPIToken: %#v, %v", authenticated, err)
	}
	if _, _, err := svc.CreateAPIToken(context.Background(), user.ID, "invalid", []string{"not:a:permission"}, nil); err == nil {
		t.Fatal("invalid scope accepted")
	}
}

func TestBootstrapAdminIsIdempotent(t *testing.T) {
	svc, users, _ := newTestService(t)
	if err := svc.BootstrapAdmin(context.Background(), "Owner@Example.com", "correct password"); err != nil {
		t.Fatalf("BootstrapAdmin: %v", err)
	}
	if users.count != 1 || users.byEmail["owner@example.com"] == nil {
		t.Fatalf("bootstrap user = %#v", users.byEmail)
	}
	if err := svc.BootstrapAdmin(context.Background(), "other@example.com", "another correct password"); err != nil {
		t.Fatalf("second BootstrapAdmin: %v", err)
	}
	if users.count != 1 {
		t.Fatalf("bootstrap count = %d, want 1", users.count)
	}
}

func TestPermissions(t *testing.T) {
	owner := &domain.Role{Permissions: []string{"*"}}
	viewer := &domain.Role{Permissions: []string{PermissionMonitorRead}}
	if !HasPermission(owner, PermissionSettingsWrite) || HasPermission(viewer, PermissionSettingsWrite) {
		t.Fatal("permission evaluation incorrect")
	}
	if scopes := IntersectPermissions(viewer, []string{PermissionMonitorRead, PermissionSettingsWrite, PermissionMonitorRead}); len(scopes) != 1 || scopes[0] != PermissionMonitorRead {
		t.Fatalf("scopes = %#v", scopes)
	}
}

func TestHTTPLoginSessionCSRFAndLogout(t *testing.T) {
	service, users, _ := newTestService(t)
	role, _ := service.roles.GetByName(context.Background(), "owner")
	hash, _ := hashPassword("correct password")
	user := &domain.User{ID: uuid.New(), Email: "owner@example.com", PasswordHash: hash, RoleID: role.ID, IsActive: true}
	users.byID[user.ID], users.byEmail[user.Email], users.count = user, user, 1
	handler := NewHandler(service, nil)
	loginRequest := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"owner@example.com","password":"correct password"}`))
	loginResponse := httptest.NewRecorder()
	handler.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", loginResponse.Code, loginResponse.Body.String())
	}
	cookie := loginResponse.Result().Cookies()[0]
	var payload struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(loginResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if payload.CSRFToken == "" {
		t.Fatal("login did not return CSRF token")
	}

	meRequest := httptest.NewRequest(http.MethodGet, "/me", nil)
	meRequest.AddCookie(cookie)
	meResponse := httptest.NewRecorder()
	handler.ServeHTTP(meResponse, meRequest)
	if meResponse.Code != http.StatusOK || !strings.Contains(meResponse.Body.String(), payload.CSRFToken) {
		t.Fatalf("me = %d: %s", meResponse.Code, meResponse.Body.String())
	}

	logoutRequest := httptest.NewRequest(http.MethodPost, "/logout", nil)
	logoutRequest.AddCookie(cookie)
	logoutRequest.Header.Set(csrfHeaderName, payload.CSRFToken)
	logoutResponse := httptest.NewRecorder()
	handler.ServeHTTP(logoutResponse, logoutRequest)
	if logoutResponse.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", logoutResponse.Code)
	}

	deniedRequest := httptest.NewRequest(http.MethodPost, "/logout", nil)
	deniedRequest.AddCookie(cookie)
	deniedResponse := httptest.NewRecorder()
	handler.ServeHTTP(deniedResponse, deniedRequest)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d", deniedResponse.Code)
	}
}
