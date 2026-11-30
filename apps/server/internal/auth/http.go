package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
)

const (
	SessionCookieName = "statman_session"
	csrfHeaderName    = "X-CSRF-Token"
	maxBodyBytes      = 1 << 20
)

type contextKey uint8

const (
	userContextKey contextKey = iota
	roleContextKey
	sessionContextKey
	tokenContextKey
	permissionsContextKey
)

// UserFromContext returns the authenticated user, if present.
func UserFromContext(ctx context.Context) (*domain.User, bool) {
	user, ok := ctx.Value(userContextKey).(*domain.User)
	return user, ok
}

// SessionFromContext returns the authenticated browser session, if present.
func SessionFromContext(ctx context.Context) (*domain.Session, bool) {
	session, ok := ctx.Value(sessionContextKey).(*domain.Session)
	return session, ok
}

func permissionsFromContext(ctx context.Context) []string {
	permissions, _ := ctx.Value(permissionsContextKey).([]string)
	return permissions
}

// NewHandler serves authentication endpoints below an already-mounted /auth path.
func NewHandler(service *Service, cfg *config.Config) http.Handler {
	router := chi.NewRouter()
	router.Post("/login", func(w http.ResponseWriter, r *http.Request) { handleLogin(service, cfg, w, r) })
	router.Group(func(protected chi.Router) {
		protected.Use(Middleware(service, cfg))
		protected.Post("/logout", func(w http.ResponseWriter, r *http.Request) { handleLogout(service, cfg, w, r) })
		protected.Get("/me", func(w http.ResponseWriter, r *http.Request) { handleMe(w, r) })
		protected.Post("/change-password", func(w http.ResponseWriter, r *http.Request) { handleChangePassword(service, w, r) })
		protected.Get("/api-tokens", func(w http.ResponseWriter, r *http.Request) { handleListTokens(service, w, r) })
		protected.Post("/api-tokens", func(w http.ResponseWriter, r *http.Request) { handleCreateToken(service, w, r) })
		protected.Delete("/api-tokens/{id}", func(w http.ResponseWriter, r *http.Request) { handleRevokeToken(service, w, r) })
	})
	return router
}

// Middleware authenticates either the opaque browser cookie or a Bearer API token.
func Middleware(service *Service, _ *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, session, token, role, permissions, err := authenticateRequest(r, service)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer realm="statman"`)
				writeProblem(w, r, domain.ErrUnauthorized)
				return
			}
			if session != nil && mutatingMethod(r.Method) && !validCSRF(r.Header.Get(csrfHeaderName), session.CSRFHash) {
				writeProblem(w, r, domain.ErrForbidden)
				return
			}
			ctx := context.WithValue(r.Context(), userContextKey, user)
			ctx = context.WithValue(ctx, roleContextKey, role)
			ctx = context.WithValue(ctx, permissionsContextKey, permissions)
			if session != nil {
				ctx = context.WithValue(ctx, sessionContextKey, session)
			}
			if token != nil {
				ctx = context.WithValue(ctx, tokenContextKey, token)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePermission requires every listed permission on an authenticated request.
func RequirePermission(required ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := UserFromContext(r.Context()); !ok {
				writeProblem(w, r, domain.ErrUnauthorized)
				return
			}
			for _, permission := range required {
				if !containsPermission(permissionsFromContext(r.Context()), permission) {
					writeProblem(w, r, domain.ErrForbidden)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func authenticateRequest(r *http.Request, service *Service) (*domain.User, *domain.Session, *domain.APIToken, *domain.Role, []string, error) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		user, session, authErr := service.AuthenticateSession(r.Context(), cookie.Value)
		if authErr != nil {
			return nil, nil, nil, nil, nil, authErr
		}
		role, roleErr := service.roles.GetByID(r.Context(), user.RoleID)
		if roleErr != nil {
			return nil, nil, nil, nil, nil, roleErr
		}
		return user, session, nil, role, role.Permissions, nil
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if rawToken == "" || rawToken == r.Header.Get("Authorization") {
		return nil, nil, nil, nil, nil, domain.ErrUnauthorized
	}
	user, token, authErr := service.AuthenticateAPIToken(r.Context(), rawToken)
	if authErr != nil {
		return nil, nil, nil, nil, nil, authErr
	}
	role, roleErr := service.roles.GetByID(r.Context(), user.RoleID)
	if roleErr != nil {
		return nil, nil, nil, nil, nil, roleErr
	}
	return user, nil, token, role, IntersectPermissions(role, token.Scopes), nil
}

func handleLogin(service *Service, cfg *config.Config, w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeProblem(w, r, domain.ErrValidation)
		return
	}
	result, err := service.Login(r.Context(), request.Email, request.Password, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeProblem(w, r, err)
		return
	}
	http.SetCookie(w, sessionCookie(result.RawToken, result.ExpiresAt, cfg))
	writeJSON(w, http.StatusOK, map[string]any{"user": result.User, "csrf_token": result.CSRFToken, "expires_at": result.ExpiresAt})
}

func handleLogout(service *Service, cfg *config.Config, w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFromContext(r.Context())
	if !ok {
		writeProblem(w, r, domain.ErrUnauthorized)
		return
	}
	if err := service.Logout(r.Context(), session.ID); err != nil {
		writeProblem(w, r, err)
		return
	}
	http.SetCookie(w, expiredSessionCookie(cfg))
	w.WriteHeader(http.StatusNoContent)
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	role, _ := r.Context().Value(roleContextKey).(*domain.Role)
	response := map[string]any{"user": user, "role": role, "permissions": permissionsFromContext(r.Context())}
	if _, ok := SessionFromContext(r.Context()); ok {
		if cookie, err := r.Cookie(SessionCookieName); err == nil {
			response["csrf_token"] = csrfTokenForSession(cookie.Value)
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func handleChangePassword(service *Service, w http.ResponseWriter, r *http.Request) {
	var request struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeProblem(w, r, domain.ErrValidation)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := service.ChangePassword(r.Context(), user.ID, request.Current, request.Next); err != nil {
		writeProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleListTokens(service *Service, w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	tokens, err := service.apiTokens.ListByUser(r.Context(), user.ID)
	if err != nil {
		writeProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tokens})
}

func handleCreateToken(service *Service, w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name      string     `json:"name"`
		Scopes    []string   `json:"scopes"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeProblem(w, r, domain.ErrValidation)
		return
	}
	user, _ := UserFromContext(r.Context())
	raw, token, err := service.CreateAPIToken(r.Context(), user.ID, request.Name, request.Scopes, request.ExpiresAt)
	if err != nil {
		writeProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": raw, "api_token": token})
}

func handleRevokeToken(service *Service, w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, r, domain.ErrValidation)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := service.RevokeAPIToken(r.Context(), user.ID, id); err != nil {
		writeProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func sessionCookie(value string, expiresAt time.Time, cfg *config.Config) *http.Cookie {
	return &http.Cookie{Name: SessionCookieName, Value: value, Path: "/", Expires: expiresAt, MaxAge: int(time.Until(expiresAt).Seconds()), HttpOnly: true, Secure: cfg != nil && cfg.CookieSecure, SameSite: http.SameSiteLaxMode}
}
func expiredSessionCookie(cfg *config.Config) *http.Cookie {
	return &http.Cookie{Name: SessionCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: cfg != nil && cfg.CookieSecure, SameSite: http.SameSiteLaxMode}
}
func validCSRF(raw, expectedHash string) bool {
	return raw != "" && subtle.ConstantTimeCompare([]byte(hashToken(raw)), []byte(expectedHash)) == 1
}
func mutatingMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}
func containsPermission(permissions []string, required string) bool {
	for _, permission := range permissions {
		if permission == "*" || permission == required {
			return true
		}
	}
	return false
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("multiple JSON values")
	}
	return nil
}
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func writeProblem(w http.ResponseWriter, r *http.Request, err error) {
	status, title := http.StatusInternalServerError, "Internal server error"
	switch {
	case errors.Is(err, domain.ErrValidation):
		status, title = http.StatusUnprocessableEntity, "Validation failed"
	case errors.Is(err, domain.ErrUnauthorized):
		status, title = http.StatusUnauthorized, "Unauthorized"
	case errors.Is(err, domain.ErrForbidden):
		status, title = http.StatusForbidden, "Forbidden"
	case errors.Is(err, domain.ErrNotFound):
		status, title = http.StatusNotFound, "Not found"
	case errors.Is(err, domain.ErrConflict):
		status, title = http.StatusConflict, "Conflict"
	case errors.Is(err, domain.ErrRateLimited):
		status, title = http.StatusTooManyRequests, "Too many requests"
	}
	w.Header().Set("Content-Type", "application/problem+json")
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": fmt.Sprintf("https://statman.dev/errors/%d", status), "title": title, "status": status, "instance": r.URL.Path})
}
