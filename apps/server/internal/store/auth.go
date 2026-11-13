package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

type userRepository struct {
	base
}

func (r *userRepository) resolveCursor(ctx context.Context, value string) (*time.Time, *uuid.UUID, error) {
	cursor, err := decodePageCursor(value)
	if err != nil {
		return nil, nil, err
	}
	if cursor == nil {
		return nil, nil, nil
	}

	createdAt := cursor.CreatedAt
	if createdAt.IsZero() {
		row, err := r.queries.GetUserByID(ctx, cursor.ID)
		if err != nil {
			mapped := mapError(err)
			if errors.Is(mapped, domain.ErrNotFound) {
				return nil, nil, fmt.Errorf("%w: cursor user not found", domain.ErrValidation)
			}
			return nil, nil, mapped
		}
		createdAt = row.CreatedAt
	}
	return &createdAt, &cursor.ID, nil
}

func (r *userRepository) Create(ctx context.Context, user *domain.User) error {
	row, err := r.queries.CreateUser(ctx, CreateUserParams{
		Email:        domain.NormalizeEmail(user.Email),
		PasswordHash: user.PasswordHash,
		Name:         user.Name,
		RoleID:       user.RoleID,
		IsActive:     user.IsActive,
	})
	if err != nil {
		return fmt.Errorf("create user: %w", mapError(err))
	}
	*user = userFromRow(row)
	return nil
}

func (r *userRepository) Update(ctx context.Context, user *domain.User) error {
	row, err := r.queries.UpdateUser(ctx, UpdateUserParams{
		Email:        domain.NormalizeEmail(user.Email),
		PasswordHash: user.PasswordHash,
		Name:         user.Name,
		RoleID:       user.RoleID,
		IsActive:     user.IsActive,
		ID:           user.ID,
	})
	if err != nil {
		return fmt.Errorf("update user %s: %w", user.ID, mapError(err))
	}
	*user = userFromRow(row)
	return nil
}

func (r *userRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteUser(ctx, id)
	if err != nil {
		return fmt.Errorf("delete user %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete user "+id.String())
}

func (r *userRepository) Get(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	row, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user %s: %w", id, mapError(err))
	}
	user := userFromRow(row)
	return &user, nil
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	row, err := r.queries.GetUserByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", mapError(err))
	}
	user := userFromRow(row)
	return &user, nil
}

func (r *userRepository) List(ctx context.Context, limit int, cursor string) ([]domain.User, error) {
	cursorCreatedAt, cursorID, err := r.resolveCursor(ctx, cursor)
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListUsers(ctx, ListUsersParams{
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		Limit:           clampLimit(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list users: %w", mapError(err))
	}

	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromRow(row))
	}
	return users, nil
}

func (r *userRepository) Count(ctx context.Context) (int64, error) {
	count, err := r.queries.CountUsers(ctx)
	if err != nil {
		return 0, fmt.Errorf("count users: %w", mapError(err))
	}
	return count, nil
}

type roleRepository struct {
	base
}

func (r *roleRepository) GetByName(ctx context.Context, name string) (*domain.Role, error) {
	row, err := r.queries.GetRoleByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("get role by name %q: %w", name, mapError(err))
	}
	role := roleFromNameRow(row)
	return &role, nil
}

func (r *roleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	row, err := r.queries.GetRoleByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get role %s: %w", id, mapError(err))
	}
	role := roleFromRow(row)
	return &role, nil
}

func (r *roleRepository) List(ctx context.Context) ([]domain.Role, error) {
	rows, err := r.queries.ListRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", mapError(err))
	}

	roles := make([]domain.Role, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, roleFromListRow(row))
	}
	return roles, nil
}

type sessionRepository struct {
	base
}

func (r *sessionRepository) Create(ctx context.Context, session *domain.Session) error {
	row, err := r.queries.CreateSession(ctx, CreateSessionParams{
		UserID:    session.UserID,
		TokenHash: session.TokenHash,
		CsrfHash:  session.CSRFHash,
		UserAgent: session.UserAgent,
		Ip:        session.IP,
		ExpiresAt: session.ExpiresAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("create session: %w", mapError(err))
	}
	*session = sessionFromRow(row)
	return nil
}

func (r *sessionRepository) GetByTokenHash(ctx context.Context, hash string) (*domain.Session, error) {
	row, err := r.queries.GetSessionByTokenHash(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("get session by token hash: %w", mapError(err))
	}
	session := sessionFromRow(row)
	return &session, nil
}

func (r *sessionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteSession(ctx, id)
	if err != nil {
		return fmt.Errorf("delete session %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete session "+id.String())
}

func (r *sessionRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	deleted, err := r.queries.DeleteExpiredSessions(ctx, now.UTC())
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", mapError(err))
	}
	return deleted, nil
}

type apiTokenRepository struct {
	base
}

func (r *apiTokenRepository) Create(ctx context.Context, token *domain.APIToken) error {
	row, err := r.queries.CreateAPIToken(ctx, CreateAPITokenParams{
		UserID:    token.UserID,
		Name:      token.Name,
		Prefix:    token.Prefix,
		TokenHash: token.TokenHash,
		Scopes:    normalizeTags(token.Scopes),
		ExpiresAt: token.ExpiresAt,
	})
	if err != nil {
		return fmt.Errorf("create api token: %w", mapError(err))
	}
	*token = apiTokenFromRow(row)
	return nil
}

func (r *apiTokenRepository) GetByTokenHash(ctx context.Context, hash string) (*domain.APIToken, error) {
	row, err := r.queries.GetAPITokenByTokenHash(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("get api token by token hash: %w", mapError(err))
	}
	token := apiTokenFromRow(row)
	return &token, nil
}

func (r *apiTokenRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.APIToken, error) {
	rows, err := r.queries.ListAPITokensByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list api tokens for user %s: %w", userID, mapError(err))
	}

	tokens := make([]domain.APIToken, 0, len(rows))
	for _, row := range rows {
		tokens = append(tokens, apiTokenFromRow(row))
	}
	return tokens, nil
}

func (r *apiTokenRepository) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	affected, err := r.queries.RevokeAPIToken(ctx, RevokeAPITokenParams{ID: id, UserID: userID})
	if err != nil {
		return fmt.Errorf("revoke api token %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "revoke api token "+id.String())
}

func (r *apiTokenRepository) Touch(ctx context.Context, id uuid.UUID, at time.Time) error {
	usedAt := at.UTC()
	affected, err := r.queries.TouchAPIToken(ctx, TouchAPITokenParams{ID: id, LastUsedAt: &usedAt})
	if err != nil {
		return fmt.Errorf("touch api token %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "touch api token "+id.String())
}
