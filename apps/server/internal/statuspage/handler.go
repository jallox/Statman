// Package statuspage serves the public status page as server-rendered HTML and JSON.
package statuspage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"statman/apps/server/internal/domain"
)

const (
	DefaultCacheTTL           = 30 * time.Second
	DefaultCacheMaxEntries    = 256
	DefaultAutoRefreshSeconds = 60
	DefaultPoweredBy          = "Powered by Statmon"
	successCacheControl       = "public, max-age=30, stale-while-revalidate=30"
)

type Deps struct {
	StatusPages        domain.StatusPageRepository
	Workspace          domain.WorkspaceRepository
	Monitors           domain.MonitorRepository
	States             domain.MonitorStateRepository
	Results            domain.CheckResultRepository
	Clock              domain.Clock
	Logger             *slog.Logger
	CacheTTL           time.Duration
	CacheMaxEntries    int
	AutoRefreshSeconds int
	AllowEmbedding     bool
	PoweredBy          string
}

type Handler struct {
	builder        *builder
	templates      *templateSet
	cache          *pageCache
	logger         *slog.Logger
	allowEmbedding bool
	router         http.Handler
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now().UTC()
}

func NewHandler(deps Deps) (http.Handler, error) {
	if err := validateDeps(deps); err != nil {
		return nil, err
	}

	clock := deps.Clock
	if clock == nil {
		clock = systemClock{}
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	refresh := deps.AutoRefreshSeconds
	switch {
	case refresh < 0:
		refresh = 0
	case refresh == 0:
		refresh = DefaultAutoRefreshSeconds
	}

	poweredBy := strings.TrimSpace(deps.PoweredBy)
	if poweredBy == "" {
		poweredBy = DefaultPoweredBy
	}

	templates, err := loadTemplates()
	if err != nil {
		return nil, err
	}

	handler := &Handler{
		builder: &builder{
			statusPages: deps.StatusPages,
			workspace:   deps.Workspace,
			monitors:    deps.Monitors,
			states:      deps.States,
			results:     deps.Results,
			clock:       clock,
			logger:      logger,
			poweredBy:   poweredBy,
			autoRefresh: refresh,
		},
		templates:      templates,
		logger:         logger,
		allowEmbedding: deps.AllowEmbedding,
	}

	ttl := deps.CacheTTL
	if ttl == 0 {
		ttl = DefaultCacheTTL
	}
	if ttl > 0 {
		entries := deps.CacheMaxEntries
		if entries <= 0 {
			entries = DefaultCacheMaxEntries
		}
		handler.cache = newPageCache(ttl, entries)
	}

	router := chi.NewRouter()
	router.Get("/status.json", handler.serveDefaultJSON)
	router.Get("/status", handler.serveDefaultHTML)
	router.Get("/status/{slug}.json", handler.serveJSON)
	router.Get("/status/{slug}", handler.serveHTML)
	router.Get("/api/public/status-pages/{slug}", handler.serveJSON)
	router.NotFound(handler.notFound)
	router.MethodNotAllowed(handler.methodNotAllowed)
	handler.router = router
	return handler, nil
}

// Mount registers the public status routes on a chi router without rewriting the request path.
func Mount(router chi.Router, handler http.Handler) {
	router.Handle("/status", handler)
	router.Handle("/status.json", handler)
	router.Handle("/status/{slug}", handler)
	router.Handle("/status/{slug}.json", handler)
	router.Handle("/api/public/status-pages/{slug}", handler)
}

func validateDeps(deps Deps) error {
	switch {
	case deps.StatusPages == nil:
		return errors.New("statuspage: status page repository is required")
	case deps.Workspace == nil:
		return errors.New("statuspage: workspace repository is required")
	case deps.Monitors == nil:
		return errors.New("statuspage: monitor repository is required")
	case deps.States == nil:
		return errors.New("statuspage: monitor state repository is required")
	case deps.Results == nil:
		return errors.New("statuspage: check result repository is required")
	default:
		return nil
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.setSecurityHeaders(w)
	h.router.ServeHTTP(w, r)
}

func (h *Handler) serveHTML(w http.ResponseWriter, r *http.Request) {
	page, ok := h.resolve(w, r)
	if !ok {
		return
	}
	h.writeHTML(w, r, page)
}

func (h *Handler) serveDefaultHTML(w http.ResponseWriter, r *http.Request) {
	page, ok := h.resolveDefault(w, r)
	if !ok {
		return
	}
	h.writeHTML(w, r, page)
}

func (h *Handler) serveJSON(w http.ResponseWriter, r *http.Request) {
	page, ok := h.resolve(w, r)
	if !ok {
		return
	}
	h.writeJSON(w, http.StatusOK, successCacheControl, page)
}

func (h *Handler) serveDefaultJSON(w http.ResponseWriter, r *http.Request) {
	page, ok := h.resolveDefault(w, r)
	if !ok {
		return
	}
	h.writeJSON(w, http.StatusOK, successCacheControl, page)
}

func (h *Handler) writeHTML(w http.ResponseWriter, r *http.Request, page *PageView) {
	body, err := h.templates.renderStatus(page)
	if err != nil {
		h.writeInternalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", successCacheControl)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (h *Handler) resolve(w http.ResponseWriter, r *http.Request) (*PageView, bool) {
	slug := chi.URLParam(r, "slug")
	if !validSlug(slug) {
		h.writeNotFound(w, r)
		return nil, false
	}

	page, err := h.pageView(r.Context(), slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.writeNotFound(w, r)
			return nil, false
		}
		h.writeInternalError(w, r, err)
		return nil, false
	}
	return page, true
}

func (h *Handler) resolveDefault(w http.ResponseWriter, r *http.Request) (*PageView, bool) {
	slug, err := h.builder.ResolveDefaultSlug(r.Context())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.writeNotFound(w, r)
			return nil, false
		}
		h.writeInternalError(w, r, err)
		return nil, false
	}
	page, err := h.pageView(r.Context(), slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.writeNotFound(w, r)
			return nil, false
		}
		h.writeInternalError(w, r, err)
		return nil, false
	}
	return page, true
}

func (h *Handler) pageView(ctx context.Context, slug string) (*PageView, error) {
	now := h.builder.clock.Now().UTC()
	if h.cache != nil {
		if page, ok := h.cache.get(slug, now); ok {
			return page, nil
		}
	}
	page, err := h.builder.Build(ctx, slug)
	if err != nil {
		return nil, err
	}
	if h.cache != nil {
		h.cache.put(slug, page, now)
	}
	return page, nil
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.writeNotFound(w, r)
}

func (h *Handler) methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", http.MethodGet)
	h.writeError(w, r, http.StatusMethodNotAllowed, "Method not allowed", "This endpoint only supports GET requests.")
}

func (h *Handler) writeNotFound(w http.ResponseWriter, r *http.Request) {
	h.writeError(w, r, http.StatusNotFound, "Status page not found", "The status page you are looking for does not exist.")
}

func (h *Handler) writeInternalError(w http.ResponseWriter, r *http.Request, err error) {
	h.logger.Error("status page request failed",
		slog.String("error", err.Error()),
		slog.String("path", r.URL.Path),
	)
	h.writeError(w, r, http.StatusInternalServerError, "Status page unavailable", "The status page could not be loaded. Please try again later.")
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	if wantsJSON(r) {
		h.writeProblem(w, r, status, title, detail)
		return
	}

	body, err := h.templates.renderError(ErrorView{
		StatusCode:         status,
		Title:              title,
		Heading:            title,
		Message:            detail,
		PrimaryColor:       DefaultPrimaryColor,
		PoweredBy:          h.builder.poweredBy,
		AutoRefreshSeconds: 0,
	})
	if err != nil {
		h.logger.Error("render status page error", slog.String("error", err.Error()))
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, cacheControl string, payload any) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(true)
	if err := encoder.Encode(payload); err != nil {
		h.logger.Error("encode status page json", slog.String("error", err.Error()))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
	_, _ = w.Write(buffer.Bytes())
}

func (h *Handler) writeProblem(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	problem := problemDetail{
		Type:     problemType(status),
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: r.URL.Path,
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(true)
	if err := encoder.Encode(problem); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buffer.Bytes())
}

func (h *Handler) setSecurityHeaders(w http.ResponseWriter) {
	frameAncestors := "'none'"
	if h.allowEmbedding {
		frameAncestors = "*"
	}
	header := w.Header()
	header.Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; img-src https: data:; base-uri 'none'; form-action 'none'; frame-ancestors "+frameAncestors)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if h.allowEmbedding {
		header.Del("X-Frame-Options")
	} else {
		header.Set("X-Frame-Options", "DENY")
	}
}

type problemDetail struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
}

func problemType(status int) string {
	switch status {
	case http.StatusNotFound:
		return "https://statman.dev/errors/not-found"
	case http.StatusMethodNotAllowed:
		return "https://statman.dev/errors/method-not-allowed"
	default:
		return "https://statman.dev/errors/internal"
	}
}

func wantsJSON(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	if strings.HasSuffix(r.URL.Path, ".json") {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/api/public/") {
		return true
	}
	accept := r.Header.Get("Accept")
	jsonIndex := strings.Index(accept, "application/json")
	if jsonIndex < 0 {
		return false
	}
	htmlIndex := strings.Index(accept, "text/html")
	return htmlIndex < 0 || jsonIndex < htmlIndex
}

type pageCache struct {
	mu         sync.Mutex
	entries    map[string]cacheEntry
	ttl        time.Duration
	maxEntries int
}

type cacheEntry struct {
	view    *PageView
	expires time.Time
}

func newPageCache(ttl time.Duration, maxEntries int) *pageCache {
	return &pageCache{
		entries:    make(map[string]cacheEntry),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

func (c *pageCache) get(slug string, now time.Time) (*PageView, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[slug]
	if !ok {
		return nil, false
	}
	if !now.Before(entry.expires) {
		delete(c.entries, slug)
		return nil, false
	}
	return entry.view, true
}

func (c *pageCache) put(slug string, view *PageView, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.maxEntries > 0 && len(c.entries) >= c.maxEntries {
		for key, entry := range c.entries {
			if !now.Before(entry.expires) {
				delete(c.entries, key)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for key := range c.entries {
				delete(c.entries, key)
				break
			}
		}
	}
	c.entries[slug] = cacheEntry{view: view, expires: now.Add(c.ttl)}
}
