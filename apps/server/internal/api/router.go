package api

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/statuspage"
	"statman/apps/server/web"
	"statman/pkg/checkers"
)

type ManualChecker interface {
	RunOnce(ctx context.Context, monitorID uuid.UUID) (domain.CheckResult, error)
}

type Deps struct {
	Config   *config.Config
	Logger   *slog.Logger
	Clock    domain.Clock
	Auth     *auth.Service
	Runner   ManualChecker
	Checkers checkers.Registry

	Monitors    domain.MonitorRepository
	Groups      domain.MonitorGroupRepository
	Results     domain.CheckResultRepository
	States      domain.MonitorStateRepository
	Users       domain.UserRepository
	Roles       domain.RoleRepository
	APITokens   domain.APITokenRepository
	Audit       domain.AuditRepository
	StatusPages domain.StatusPageRepository
	Workspace   domain.WorkspaceRepository

	StatusPage http.Handler
	Events     http.Handler
	WebFS      fs.FS

	Health  http.Handler
	Ready   http.Handler
	Metrics http.Handler
}

type server struct {
	deps       Deps
	logger     *slog.Logger
	webFS      fs.FS
	statusPage http.Handler
}

func NewRouter(deps Deps) (http.Handler, error) {
	if err := validateDeps(deps); err != nil {
		return nil, err
	}

	s := &server{deps: deps, logger: deps.Logger}
	if s.logger == nil {
		s.logger = slog.Default()
	}

	if deps.StatusPage != nil {
		s.statusPage = deps.StatusPage
	} else {
		handler, err := statuspage.NewHandler(statuspage.Deps{
			StatusPages: deps.StatusPages,
			Workspace:   deps.Workspace,
			Monitors:    deps.Monitors,
			States:      deps.States,
			Results:     deps.Results,
			Clock:       deps.Clock,
			Logger:      s.logger,
		})
		if err != nil {
			return nil, err
		}
		s.statusPage = handler
	}

	if deps.WebFS != nil {
		s.webFS = deps.WebFS
	} else {
		dist, err := web.Dist()
		if err != nil {
			return nil, err
		}
		s.webFS = dist
	}

	return s.routes(), nil
}

func validateDeps(deps Deps) error {
	switch {
	case deps.Config == nil:
		return errors.New("api: config is required")
	case deps.Auth == nil:
		return errors.New("api: auth service is required")
	case deps.Runner == nil:
		return errors.New("api: scheduler runner is required")
	case deps.Checkers == nil:
		return errors.New("api: checker registry is required")
	case deps.Monitors == nil:
		return errors.New("api: monitor repository is required")
	case deps.Groups == nil:
		return errors.New("api: monitor group repository is required")
	case deps.Results == nil:
		return errors.New("api: check result repository is required")
	case deps.States == nil:
		return errors.New("api: monitor state repository is required")
	case deps.Users == nil:
		return errors.New("api: user repository is required")
	case deps.Roles == nil:
		return errors.New("api: role repository is required")
	case deps.APITokens == nil:
		return errors.New("api: API token repository is required")
	case deps.Audit == nil:
		return errors.New("api: audit repository is required")
	case deps.StatusPages == nil:
		return errors.New("api: status page repository is required")
	case deps.Workspace == nil:
		return errors.New("api: workspace repository is required")
	default:
		return nil
	}
}

func (s *server) routes() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(realIP)
	router.Use(middleware.Recoverer)
	router.Use(accessLog(s.logger))
	router.Use(securityHeaders)
	if len(s.deps.Config.CORSAllowedOrigins) > 0 {
		router.Use(corsMiddleware(s.deps.Config))
	}
	router.Use(bodyLimit)

	if s.deps.Health != nil {
		router.Method(http.MethodGet, "/healthz", s.deps.Health)
	}
	if s.deps.Ready != nil {
		router.Method(http.MethodGet, "/readyz", s.deps.Ready)
	}
	if s.deps.Metrics != nil {
		router.Method(http.MethodGet, "/metrics", s.deps.Metrics)
	}
	statuspage.Mount(router, s.statusPage)
	router.Get("/", s.serveRoot)
	router.Mount("/api/v1/auth", auth.NewHandler(s.deps.Auth, s.deps.Config))

	protected := chi.NewRouter()
	protected.Use(auth.Middleware(s.deps.Auth, s.deps.Config))
	protected.NotFound(s.apiNotFound)
	protected.MethodNotAllowed(s.apiMethodNotAllowed)
	s.mountProtected(protected)
	router.Mount("/api/v1", protected)

	router.NotFound(s.serveSPA)
	router.MethodNotAllowed(s.apiMethodNotAllowed)
	return router
}

func (s *server) mountProtected(router chi.Router) {
	router.With(auth.RequirePermission(auth.PermissionMonitorRead)).Get("/monitors", s.listMonitors)
	router.With(auth.RequirePermission(auth.PermissionMonitorWrite)).Post("/monitors", s.createMonitor)
	router.With(auth.RequirePermission(auth.PermissionMonitorRead)).Get("/monitors/{id}", s.getMonitor)
	router.With(auth.RequirePermission(auth.PermissionMonitorWrite)).Patch("/monitors/{id}", s.updateMonitor)
	router.With(auth.RequirePermission(auth.PermissionMonitorWrite)).Delete("/monitors/{id}", s.deleteMonitor)
	router.With(auth.RequirePermission(auth.PermissionMonitorWrite)).Post("/monitors/{id}/check", s.runMonitorCheck)
	router.With(auth.RequirePermission(auth.PermissionResultRead)).Get("/monitors/{id}/results", s.listMonitorResults)
	router.With(auth.RequirePermission(auth.PermissionResultRead)).Get("/monitors/{id}/uptime", s.getMonitorUptime)
	router.With(auth.RequirePermission(auth.PermissionMonitorRead)).Get("/monitor-types", s.listMonitorTypes)

	router.With(auth.RequirePermission(auth.PermissionGroupRead)).Get("/monitor-groups", s.listMonitorGroups)
	router.With(auth.RequirePermission(auth.PermissionGroupWrite)).Post("/monitor-groups", s.createMonitorGroup)
	router.With(auth.RequirePermission(auth.PermissionGroupRead)).Get("/monitor-groups/{id}", s.getMonitorGroup)
	router.With(auth.RequirePermission(auth.PermissionGroupWrite)).Patch("/monitor-groups/{id}", s.updateMonitorGroup)
	router.With(auth.RequirePermission(auth.PermissionGroupWrite)).Delete("/monitor-groups/{id}", s.deleteMonitorGroup)

	router.With(auth.RequirePermission(auth.PermissionStatusPageRead)).Get("/status-pages", s.listStatusPages)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Post("/status-pages", s.createStatusPage)
	router.With(auth.RequirePermission(auth.PermissionStatusPageRead)).Get("/status-pages/{id}", s.getStatusPage)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Patch("/status-pages/{id}", s.updateStatusPage)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Delete("/status-pages/{id}", s.deleteStatusPage)
	router.With(auth.RequirePermission(auth.PermissionStatusPageRead)).Get("/status-pages/{id}/components", s.listStatusPageComponents)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Post("/status-pages/{id}/components", s.createStatusPageComponent)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Patch("/status-pages/{id}/components/{componentId}", s.updateStatusPageComponent)
	router.With(auth.RequirePermission(auth.PermissionStatusPageWrite)).Delete("/status-pages/{id}/components/{componentId}", s.deleteStatusPageComponent)

	router.With(auth.RequirePermission(auth.PermissionUserRead)).Get("/users", s.listUsers)
	router.With(auth.RequirePermission(auth.PermissionUserWrite)).Post("/users", s.createUser)
	router.With(auth.RequirePermission(auth.PermissionUserRead)).Get("/users/{id}", s.getUser)
	router.With(auth.RequirePermission(auth.PermissionUserWrite)).Patch("/users/{id}", s.updateUser)
	router.With(auth.RequirePermission(auth.PermissionUserWrite)).Delete("/users/{id}", s.deleteUser)
	router.With(auth.RequirePermission(auth.PermissionRoleRead)).Get("/roles", s.listRoles)

	router.Get("/api-tokens", s.listAPITokens)
	router.Post("/api-tokens", s.createAPIToken)
	router.Delete("/api-tokens/{id}", s.revokeAPIToken)

	router.With(auth.RequirePermission(auth.PermissionAuditRead)).Get("/audit-logs", s.listAuditLogs)
	router.With(auth.RequirePermission(auth.PermissionSettingsRead)).Get("/settings", s.getSettings)
	router.With(auth.RequirePermission(auth.PermissionSettingsWrite)).Patch("/settings", s.updateSettings)
	router.Get("/events", s.subscribeEvents)
}

func (s *server) apiNotFound(w http.ResponseWriter, r *http.Request) {
	WriteProblemStatus(w, r, http.StatusNotFound, "Not found", "")
}

func (s *server) apiMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	WriteProblemStatus(w, r, http.StatusMethodNotAllowed, "Method not allowed", "")
}

func (s *server) serveRoot(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(auth.SessionCookieName); err == nil && cookie.Value != "" {
		if _, _, err := s.deps.Auth.AuthenticateSession(r.Context(), cookie.Value); err == nil {
			s.serveSPA(w, r)
			return
		}
	}
	if !acceptsHTML(r) {
		s.serveSPA(w, r)
		return
	}
	clone := r.Clone(r.Context())
	clone.URL.Path = "/status"
	clone.URL.RawPath = ""
	s.statusPage.ServeHTTP(w, clone)
}

func (s *server) serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.apiNotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.apiMethodNotAllowed(w, r)
		return
	}
	if !acceptsHTML(r) {
		s.apiNotFound(w, r)
		return
	}
	if s.webFS == nil {
		WriteProblemStatus(w, r, http.StatusNotFound, "Dashboard not available", "The dashboard assets are not embedded in this build.")
		return
	}

	requestPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if requestPath == "" {
		requestPath = "index.html"
	}
	if info, err := fs.Stat(s.webFS, requestPath); err == nil && !info.IsDir() {
		if requestPath == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r)
		return
	}

	index, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		WriteProblemStatus(w, r, http.StatusNotFound, "Dashboard not available", "The dashboard assets are not embedded in this build.")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(index)
	}
}

func acceptsHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return true
	}
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "*/*")
}

func (s *server) now() time.Time {
	if s.deps.Clock == nil {
		return time.Now().UTC()
	}
	return s.deps.Clock.Now().UTC()
}
