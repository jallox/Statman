package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/domain"
)

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	users, err := s.deps.Users.List(r.Context(), limit+1, r.URL.Query().Get("cursor"))
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	next := nextPageCursor(users, limit, func(user domain.User) string {
		return encodePageCursor(user.CreatedAt, user.ID)
	})
	users = trimPage(users, limit)

	items := make([]oapi.User, 0, len(users))
	for _, user := range users {
		items = append(items, userResponse(user))
	}
	writeJSON(w, http.StatusOK, oapi.PaginatedUsers{Items: items, NextCursor: next})
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	var request oapi.UserCreate
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}
	email := domain.NormalizeEmail(string(request.Email))
	if err := domain.ValidateEmail(email); err != nil {
		WriteProblem(w, r, err)
		return
	}
	name := strings.TrimSpace(request.Name)
	if err := validateName(name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := validatePassword(request.Password); err != nil {
		WriteProblem(w, r, err)
		return
	}
	passwordHash, err := hashUserPassword(request.Password)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if _, err := s.deps.Roles.GetByID(r.Context(), request.RoleId); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			WriteProblem(w, r, fmt.Errorf("%w: role_id does not exist", domain.ErrValidation))
			return
		}
		WriteProblem(w, r, err)
		return
	}
	if _, err := s.deps.Users.GetByEmail(r.Context(), email); err == nil {
		WriteProblem(w, r, fmt.Errorf("%w: email is already registered", domain.ErrConflict))
		return
	} else if !errors.Is(err, domain.ErrNotFound) {
		WriteProblem(w, r, err)
		return
	}

	user := &domain.User{
		Email:        email,
		PasswordHash: passwordHash,
		Name:         name,
		RoleID:       request.RoleId,
		IsActive:     request.IsActive == nil || *request.IsActive,
	}
	if err := s.deps.Users.Create(r.Context(), user); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "user.created", "user", user.ID.String(), map[string]any{"email": user.Email})
	writeJSON(w, http.StatusCreated, userResponse(*user))
}

func (s *server) getUser(w http.ResponseWriter, r *http.Request) {
	user, err := s.getUserByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, userResponse(*user))
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	user, err := s.getUserByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	originalRoleID := user.RoleID
	originalActive := user.IsActive

	var request oapi.UserUpdate
	body, err := decodeJSONBody(r, &request)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		WriteProblem(w, r, fmt.Errorf("%w: invalid JSON body", domain.ErrValidation))
		return
	}
	if err := rejectNullFields(fields, "email", "password", "name", "role_id", "is_active"); err != nil {
		WriteProblem(w, r, err)
		return
	}

	if request.Email != nil {
		email := domain.NormalizeEmail(string(*request.Email))
		if err := domain.ValidateEmail(email); err != nil {
			WriteProblem(w, r, err)
			return
		}
		if email != user.Email {
			if existing, err := s.deps.Users.GetByEmail(r.Context(), email); err == nil && existing.ID != user.ID {
				WriteProblem(w, r, fmt.Errorf("%w: email is already registered", domain.ErrConflict))
				return
			} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
				WriteProblem(w, r, err)
				return
			}
		}
		user.Email = email
	}
	if request.Name != nil {
		user.Name = strings.TrimSpace(*request.Name)
	}
	if request.Password != nil {
		if err := validatePassword(*request.Password); err != nil {
			WriteProblem(w, r, err)
			return
		}
		passwordHash, err := hashUserPassword(*request.Password)
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
		user.PasswordHash = passwordHash
	}
	if request.RoleId != nil {
		if _, err := s.deps.Roles.GetByID(r.Context(), *request.RoleId); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				WriteProblem(w, r, fmt.Errorf("%w: role_id does not exist", domain.ErrValidation))
				return
			}
			WriteProblem(w, r, err)
			return
		}
		user.RoleID = *request.RoleId
	}
	if request.IsActive != nil {
		user.IsActive = *request.IsActive
	}
	if err := validateName(user.Name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.ensureActiveOwnerRemains(r.Context(), originalRoleID, originalActive, user); err != nil {
		WriteProblem(w, r, err)
		return
	}

	if err := s.deps.Users.Update(r.Context(), user); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "user.updated", "user", user.ID.String(), map[string]any{"email": user.Email})
	writeJSON(w, http.StatusOK, userResponse(*user))
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request) {
	user, err := s.getUserByID(r)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.ensureNotLastActiveOwner(r.Context(), user); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if err := s.deps.Users.Delete(r.Context(), user.ID); err != nil {
		WriteProblem(w, r, err)
		return
	}
	s.writeAudit(r, "user.deleted", "user", user.ID.String(), map[string]any{"email": user.Email})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.deps.Roles.List(r.Context())
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.Role, 0, len(roles))
	for _, role := range roles {
		items = append(items, roleResponse(role))
	}
	writeJSON(w, http.StatusOK, oapi.RoleList{Items: items})
}

func (s *server) getUserByID(r *http.Request) (*domain.User, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, fmt.Errorf("%w: user id must be a UUID", domain.ErrValidation)
	}
	return s.deps.Users.Get(r.Context(), id)
}

func (s *server) ensureNotLastActiveOwner(ctx context.Context, user *domain.User) error {
	if !user.IsActive {
		return nil
	}
	role, err := s.deps.Roles.GetByID(ctx, user.RoleID)
	if err != nil {
		return err
	}
	if role.Name != "owner" {
		return nil
	}
	count, err := s.countActiveOwners(ctx, role.ID)
	if err != nil {
		return err
	}
	if count <= 1 {
		return fmt.Errorf("%w: cannot remove the last active owner", domain.ErrConflict)
	}
	return nil
}

func (s *server) ensureActiveOwnerRemains(ctx context.Context, originalRoleID uuid.UUID, originalActive bool, updated *domain.User) error {
	if !originalActive {
		return nil
	}
	originalRole, err := s.deps.Roles.GetByID(ctx, originalRoleID)
	if err != nil {
		return err
	}
	if originalRole.Name != "owner" {
		return nil
	}
	targetRole, err := s.deps.Roles.GetByID(ctx, updated.RoleID)
	if err != nil {
		return err
	}
	if updated.IsActive && targetRole.Name == "owner" {
		return nil
	}
	count, err := s.countActiveOwners(ctx, originalRoleID)
	if err != nil {
		return err
	}
	if count <= 1 {
		return fmt.Errorf("%w: cannot remove the last active owner", domain.ErrConflict)
	}
	return nil
}

func (s *server) countActiveOwners(ctx context.Context, ownerRoleID uuid.UUID) (int, error) {
	count := 0
	cursor := ""
	for {
		users, err := s.deps.Users.List(ctx, maxPageLimit, cursor)
		if err != nil {
			return 0, err
		}
		for _, user := range users {
			if user.IsActive && user.RoleID == ownerRoleID {
				count++
			}
		}
		if len(users) < maxPageLimit {
			return count, nil
		}
		last := users[len(users)-1]
		cursor = encodePageCursor(last.CreatedAt, last.ID)
	}
}
