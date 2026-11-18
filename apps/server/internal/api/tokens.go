package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/api/oapi"
	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/domain"
)

func (s *server) listAPITokens(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, domain.ErrUnauthorized)
		return
	}
	tokens, err := s.deps.APITokens.ListByUser(r.Context(), user.ID)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	items := make([]oapi.APIToken, 0, len(tokens))
	for _, token := range tokens {
		items = append(items, apiTokenResponse(token))
	}
	writeJSON(w, http.StatusOK, oapi.APITokenList{Items: items})
}

func (s *server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, domain.ErrUnauthorized)
		return
	}
	var request oapi.APITokenCreate
	if err := DecodeJSON(r, &request); err != nil {
		WriteProblem(w, r, err)
		return
	}
	name := strings.TrimSpace(request.Name)
	if err := validateName(name); err != nil {
		WriteProblem(w, r, err)
		return
	}
	var scopes []string
	if request.Scopes != nil {
		scopes = *request.Scopes
	}
	if err := s.validateTokenScopes(r.Context(), user, scopes); err != nil {
		WriteProblem(w, r, err)
		return
	}
	if request.ExpiresAt != nil && !request.ExpiresAt.After(s.now()) {
		WriteProblem(w, r, fmt.Errorf("%w: expires_at must be in the future", domain.ErrValidation))
		return
	}

	raw, token, err := s.deps.Auth.CreateAPIToken(r.Context(), user.ID, name, scopes, request.ExpiresAt)
	if err != nil {
		WriteProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, apiTokenCreatedResponse(*token, raw))
}

func (s *server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, domain.ErrUnauthorized)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteProblem(w, r, fmt.Errorf("%w: token id must be a UUID", domain.ErrValidation))
		return
	}
	if err := s.deps.Auth.RevokeAPIToken(r.Context(), user.ID, id); err != nil {
		WriteProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) validateTokenScopes(ctx context.Context, user *domain.User, scopes []string) error {
	role, err := s.deps.Roles.GetByID(ctx, user.RoleID)
	if err != nil {
		return err
	}
	unique := uniqueStrings(scopes)
	effective := auth.IntersectPermissions(role, unique)
	if len(effective) != len(unique) {
		return fmt.Errorf("%w: token scopes must be permissions granted to the user", domain.ErrValidation)
	}
	return nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	return unique
}
