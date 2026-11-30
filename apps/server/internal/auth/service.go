package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

const (
	sessionLifetime = 7 * 24 * time.Hour
	tokenTouchEvery = time.Minute
)

type Deps struct {
	Users     domain.UserRepository
	Sessions  domain.SessionRepository
	APITokens domain.APITokenRepository
	Roles     domain.RoleRepository
	Audit     domain.AuditRepository
	Clock     domain.Clock

	// LoginRateLimitAttempts and LoginRateLimitWindow cap login attempts per
	// client IP. Leaving LoginRateLimitAttempts <= 0 disables the limiter.
	LoginRateLimitAttempts int
	LoginRateLimitWindow   time.Duration
}

type Service struct {
	users     domain.UserRepository
	sessions  domain.SessionRepository
	apiTokens domain.APITokenRepository
	roles     domain.RoleRepository
	audit     domain.AuditRepository
	clock     domain.Clock

	loginLimiter *loginLimiter
}

type LoginResult struct {
	User      *domain.User
	SessionID uuid.UUID
	RawToken  string
	CSRFToken string
	ExpiresAt time.Time
}

func NewService(deps Deps) *Service {
	return &Service{
		users:        deps.Users,
		sessions:     deps.Sessions,
		apiTokens:    deps.APITokens,
		roles:        deps.Roles,
		audit:        deps.Audit,
		clock:        deps.Clock,
		loginLimiter: newLoginLimiter(deps.LoginRateLimitAttempts, deps.LoginRateLimitWindow),
	}
}

func (s *Service) Login(ctx context.Context, email, password, ip, userAgent string) (LoginResult, error) {
	email = normalizeEmail(email)
	if !s.loginLimiter.allow(ip, s.now()) {
		s.writeAudit(ctx, nil, "auth.login.ratelimited", "user", "", map[string]any{"email": email}, ip)
		return LoginResult{}, domain.ErrRateLimited
	}
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil || !user.IsActive {
		s.writeAudit(ctx, nil, "auth.login.failure", "user", "", map[string]any{"email": email}, ip)
		return LoginResult{}, domain.ErrUnauthorized
	}
	valid, err := verifyPassword(user.PasswordHash, password)
	if err != nil || !valid {
		s.writeAudit(ctx, nil, "auth.login.failure", "user", "", map[string]any{"email": email}, ip)
		return LoginResult{}, domain.ErrUnauthorized
	}
	rawToken, csrfToken, err := newSessionCredentials()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now()
	session := &domain.Session{UserID: user.ID, TokenHash: hashToken(rawToken), CSRFHash: hashToken(csrfToken), UserAgent: userAgent, IP: ip, ExpiresAt: now.Add(sessionLifetime)}
	if err := s.sessions.Create(ctx, session); err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}
	s.writeAudit(ctx, &user.ID, "auth.login.success", "user", user.ID.String(), nil, ip)
	return LoginResult{User: user, SessionID: session.ID, RawToken: rawToken, CSRFToken: csrfToken, ExpiresAt: session.ExpiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := s.sessions.Delete(ctx, sessionID); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (*domain.User, *domain.Session, error) {
	if rawToken == "" {
		return nil, nil, domain.ErrUnauthorized
	}
	session, err := s.sessions.GetByTokenHash(ctx, hashToken(rawToken))
	if err != nil || !session.ExpiresAt.After(s.now()) {
		return nil, nil, domain.ErrUnauthorized
	}
	user, err := s.users.Get(ctx, session.UserID)
	if err != nil || !user.IsActive {
		return nil, nil, domain.ErrUnauthorized
	}
	return user, session, nil
}

func (s *Service) AuthenticateAPIToken(ctx context.Context, rawToken string) (*domain.User, *domain.APIToken, error) {
	if !validAPIToken(rawToken) {
		return nil, nil, domain.ErrUnauthorized
	}
	token, err := s.apiTokens.GetByTokenHash(ctx, hashToken(rawToken))
	if err != nil || token.RevokedAt != nil || (token.ExpiresAt != nil && !token.ExpiresAt.After(s.now())) {
		return nil, nil, domain.ErrUnauthorized
	}
	user, err := s.users.Get(ctx, token.UserID)
	if err != nil || !user.IsActive {
		return nil, nil, domain.ErrUnauthorized
	}
	if token.LastUsedAt == nil || s.now().Sub(*token.LastUsedAt) >= tokenTouchEvery {
		if err := s.apiTokens.Touch(ctx, token.ID, s.now()); err != nil {
			return nil, nil, fmt.Errorf("touch API token: %w", err)
		}
	}
	return user, token, nil
}

func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string) error {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	valid, err := verifyPassword(user.PasswordHash, current)
	if err != nil || !valid {
		return domain.ErrUnauthorized
	}
	hash, err := hashPassword(next)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	if err := s.users.Update(ctx, user); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	s.writeAudit(ctx, &user.ID, "auth.password.changed", "user", user.ID.String(), nil, "")
	return nil
}

func (s *Service) BootstrapAdmin(ctx context.Context, email, password string) error {
	count, err := s.users.Count(ctx)
	if err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count != 0 {
		return nil
	}
	email = normalizeEmail(email)
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		return fmt.Errorf("invalid admin email")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	role, err := s.roles.GetByName(ctx, "owner")
	if err != nil {
		return fmt.Errorf("get owner role: %w", err)
	}
	user := &domain.User{Email: email, Name: email, PasswordHash: hash, RoleID: role.ID, IsActive: true}
	if err := s.users.Create(ctx, user); err != nil {
		return fmt.Errorf("create bootstrap admin: %w", err)
	}
	s.writeAudit(ctx, &user.ID, "user.created", "user", user.ID.String(), map[string]any{"bootstrap": true}, "")
	return nil
}

func (s *Service) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, scopes []string, expiresAt *time.Time) (string, *domain.APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, fmt.Errorf("token name is required")
	}
	user, err := s.users.Get(ctx, userID)
	if err != nil || !user.IsActive {
		return "", nil, domain.ErrUnauthorized
	}
	role, err := s.roles.GetByID(ctx, user.RoleID)
	if err != nil {
		return "", nil, fmt.Errorf("get user role: %w", err)
	}
	effectiveScopes := IntersectPermissions(role, scopes)
	if len(effectiveScopes) != len(uniqueScopes(scopes)) {
		return "", nil, fmt.Errorf("token scopes must be permissions granted to the user")
	}
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return "", nil, fmt.Errorf("token expiration must be in the future")
	}
	raw, prefix, err := newAPIToken()
	if err != nil {
		return "", nil, err
	}
	token := &domain.APIToken{UserID: userID, Name: name, Prefix: prefix, TokenHash: hashToken(raw), Scopes: effectiveScopes, ExpiresAt: expiresAt}
	if err := s.apiTokens.Create(ctx, token); err != nil {
		return "", nil, fmt.Errorf("create API token: %w", err)
	}
	s.writeAudit(ctx, &userID, "token.created", "api_token", token.ID.String(), map[string]any{"name": name}, "")
	return raw, token, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error {
	if err := s.apiTokens.Revoke(ctx, tokenID, userID); err != nil {
		return fmt.Errorf("revoke API token: %w", err)
	}
	s.writeAudit(ctx, &userID, "token.revoked", "api_token", tokenID.String(), nil, "")
	return nil
}

func (s *Service) now() time.Time {
	if s.clock == nil {
		return time.Now().UTC()
	}
	return s.clock.Now().UTC()
}

func (s *Service) writeAudit(ctx context.Context, actorID *uuid.UUID, action, resourceType, resourceID string, metadata map[string]any, ip string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Insert(ctx, &domain.AuditLog{ActorUserID: actorID, Action: action, ResourceType: resourceType, ResourceID: resourceID, Metadata: metadata, IP: ip})
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func uniqueScopes(scopes []string) []string {
	unique := make([]string, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if _, exists := seen[scope]; exists {
			continue
		}
		seen[scope] = struct{}{}
		unique = append(unique, scope)
	}
	return unique
}
