package statuspage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/internal/domain"
)

var styleBlockPattern = regexp.MustCompile(`(?s)<style>.*?</style>`)

func normalizeHTML(body []byte) string {
	return styleBlockPattern.ReplaceAllString(string(body), "<style>[css]</style>")
}

func request(t *testing.T, handler http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func TestHTMLGoldenFiles(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		setup  func(*fixture)
		target string
		status int
	}{
		{
			name:   "up",
			file:   "status_up.golden.html",
			target: "/status/acme",
			status: http.StatusOK,
		},
		{
			name:   "degraded",
			file:   "status_degraded.golden.html",
			target: "/status/acme",
			status: http.StatusOK,
			setup: func(f *fixture) {
				f.states.states[monitorID].Status = domain.StatusDegraded
				f.results.uptime[monitorID] = []domain.UptimeDay{
					{Day: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), UpChecks: 1440, TotalChecks: 1440},
					{Day: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), UpChecks: 1400, TotalChecks: 1440},
					{Day: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), UpChecks: 700, TotalChecks: 720},
				}
			},
		},
		{
			name:   "no data",
			file:   "status_no_data.golden.html",
			target: "/status/acme",
			status: http.StatusOK,
			setup: func(f *fixture) {
				f.results.uptime[monitorID] = nil
			},
		},
		{
			name:   "not found",
			file:   "error_not_found.golden.html",
			target: "/status/missing",
			status: http.StatusNotFound,
		},
	}

	update := os.Getenv("UPDATE_GOLDEN") == "1"
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			if test.setup != nil {
				test.setup(f)
			}
			recorder := request(t, f.handler, http.MethodGet, test.target, nil)
			require.Equal(t, test.status, recorder.Code)
			require.True(t, strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/html"))

			got := normalizeHTML(recorder.Body.Bytes())
			path := filepath.Join("testdata", test.file)
			if update {
				require.NoError(t, os.MkdirAll("testdata", 0o755))
				require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
				return
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}

func TestJSONShapeAndOrdering(t *testing.T) {
	f := newFixture(t)
	names := []string{"Zulu", "Alpha", "Bravo"}
	orders := []int{2, 0, 1}
	components := make([]domain.StatusPageComponent, 0, len(names))
	for i, name := range names {
		id := uuid.MustParse("44444444-4444-4444-4444-44444444444" + string(rune('0'+i)))
		monitor := &domain.Monitor{ID: id, Name: name, Enabled: true}
		f.monitors.monitors[id] = monitor
		f.states.states[id] = &domain.MonitorState{MonitorID: id, Status: domain.StatusUp}
		f.results.uptime[id] = f.results.uptime[monitorID]
		monitorIDCopy := id
		components = append(components, domain.StatusPageComponent{
			ID:           uuid.New(),
			StatusPageID: pageID,
			Name:         name,
			MonitorID:    &monitorIDCopy,
			SortOrder:    orders[i],
			ShowUptime:   true,
		})
	}
	f.pages.components[pageID] = components

	recorder := request(t, f.handler, http.MethodGet, "/api/public/status-pages/acme", map[string]string{
		"Accept": "application/json",
	})
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	require.Equal(t, successCacheControl, recorder.Header().Get("Cache-Control"))

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &raw))
	for _, key := range []string{"slug", "name", "is_public", "config", "status", "updated_at", "components", "incidents", "maintenances"} {
		assert.Contains(t, raw, key)
	}
	assert.JSONEq(t, "[]", string(raw["incidents"]))
	assert.JSONEq(t, "[]", string(raw["maintenances"]))

	var payload struct {
		Slug       string    `json:"slug"`
		Name       string    `json:"name"`
		IsPublic   bool      `json:"is_public"`
		Status     string    `json:"status"`
		UpdatedAt  time.Time `json:"updated_at"`
		Components []struct {
			ID             string   `json:"id"`
			Name           string   `json:"name"`
			Description    string   `json:"description"`
			Status         string   `json:"status"`
			MonitorID      *string  `json:"monitor_id"`
			MonitorGroupID *string  `json:"monitor_group_id"`
			UptimePct      *float64 `json:"uptime_pct"`
			UptimeDays     *int     `json:"uptime_days"`
			UptimeHistory  []struct {
				Day         string   `json:"day"`
				UptimePct   *float64 `json:"uptime_pct"`
				TotalChecks int      `json:"total_checks"`
			} `json:"uptime_history"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))

	assert.Equal(t, "acme", payload.Slug)
	assert.Equal(t, "Acme Status", payload.Name)
	assert.True(t, payload.IsPublic)
	assert.Equal(t, "up", payload.Status)
	assert.True(t, payload.UpdatedAt.Equal(fixedNow))
	require.Len(t, payload.Components, 3)
	assert.Equal(t, []string{"Alpha", "Bravo", "Zulu"}, []string{
		payload.Components[0].Name,
		payload.Components[1].Name,
		payload.Components[2].Name,
	})
	for _, component := range payload.Components {
		assert.Equal(t, "up", component.Status)
		require.NotNil(t, component.UptimePct)
		assert.Equal(t, 100.0, *component.UptimePct)
		require.NotNil(t, component.UptimeDays)
		assert.Equal(t, 3, *component.UptimeDays)
		require.Len(t, component.UptimeHistory, 3)
		assert.Equal(t, "2026-01-01", component.UptimeHistory[0].Day)
		assert.Equal(t, "2026-01-03", component.UptimeHistory[2].Day)
		assert.Equal(t, 1440, component.UptimeHistory[0].TotalChecks)
	}
}

func TestGroupAggregationAndWeightedUptime(t *testing.T) {
	f := newFixture(t)
	f.pages.pages["acme"].Config.UptimeDays = 1

	upMonitor := uuid.MustParse("55555555-5555-5555-5555-555555555555")
	downMonitor := uuid.MustParse("66666666-6666-6666-6666-666666666666")
	f.monitors.monitors[upMonitor] = &domain.Monitor{ID: upMonitor, Name: "Up", GroupID: &groupID, Enabled: true}
	f.monitors.monitors[downMonitor] = &domain.Monitor{ID: downMonitor, Name: "Down", GroupID: &groupID, Enabled: true}
	f.states.states[upMonitor] = &domain.MonitorState{MonitorID: upMonitor, Status: domain.StatusUp}
	f.states.states[downMonitor] = &domain.MonitorState{MonitorID: downMonitor, Status: domain.StatusDown}
	today := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	f.results.uptime[upMonitor] = []domain.UptimeDay{{Day: today, UpChecks: 100, TotalChecks: 100}}
	f.results.uptime[downMonitor] = []domain.UptimeDay{{Day: today, UpChecks: 0, TotalChecks: 300}}
	f.pages.components[pageID] = []domain.StatusPageComponent{
		{
			ID:             uuid.New(),
			StatusPageID:   pageID,
			Name:           "Group",
			MonitorGroupID: &groupID,
			SortOrder:      0,
			ShowUptime:     true,
		},
		{
			ID:           uuid.New(),
			StatusPageID: pageID,
			Name:         "Up direct",
			MonitorID:    &upMonitor,
			SortOrder:    1,
			ShowUptime:   true,
		},
	}

	recorder := request(t, f.handler, http.MethodGet, "/status/acme.json", nil)
	require.Equal(t, http.StatusOK, recorder.Code)

	var payload struct {
		Status     string `json:"status"`
		Components []struct {
			Name       string   `json:"name"`
			Status     string   `json:"status"`
			UptimePct  *float64 `json:"uptime_pct"`
			UptimeDays *int     `json:"uptime_days"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Len(t, payload.Components, 2)
	assert.Equal(t, "down", payload.Status)
	assert.Equal(t, "Group", payload.Components[0].Name)
	assert.Equal(t, "down", payload.Components[0].Status)
	require.NotNil(t, payload.Components[0].UptimePct)
	assert.Equal(t, 25.0, *payload.Components[0].UptimePct)
	require.NotNil(t, payload.Components[0].UptimeDays)
	assert.Equal(t, 1, *payload.Components[0].UptimeDays)
	assert.Equal(t, "up", payload.Components[1].Status)
	require.NotNil(t, payload.Components[1].UptimePct)
	assert.Equal(t, 100.0, *payload.Components[1].UptimePct)

	assert.Equal(t, 0, f.monitors.getCalls[upMonitor])
	assert.Equal(t, 1, f.monitors.listCalls)
	assert.Equal(t, 1, f.states.calls[upMonitor])
	assert.Equal(t, 1, f.results.calls[upMonitor])
	assert.Equal(t, 1, f.states.calls[downMonitor])
	assert.Equal(t, 1, f.results.calls[downMonitor])
}

func TestXSSEscapingAndBrandingSanitization(t *testing.T) {
	f := newFixture(t)
	page := f.pages.pages["acme"]
	page.Name = `<script>alert("name")</script>`
	page.Config.Title = `<script>alert("title")</script>`
	page.Config.Description = `<img src=x onerror=alert(1)>`
	page.Config.LogoURL = `javascript:alert(1)`
	page.Config.PrimaryColor = `red;} body { background: url("javascript:alert(1)") }`
	f.pages.components[pageID][0].Name = `<script>alert("component")</script>`

	recorder := request(t, f.handler, http.MethodGet, "/status/acme", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, "<script>")
	assert.NotContains(t, body, "javascript:alert")
	assert.Contains(t, body, "&lt;script&gt;")
	assert.Contains(t, body, "&lt;img")
	assert.Contains(t, body, "--brand-primary: #2563eb;")
}

func TestNotFoundVariants(t *testing.T) {
	t.Run("html by default", func(t *testing.T) {
		f := newFixture(t)
		recorder := request(t, f.handler, http.MethodGet, "/status/missing", nil)
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.True(t, strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/html"))
		assert.Contains(t, recorder.Body.String(), "Status page not found")
		assert.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	})

	t.Run("json by accept", func(t *testing.T) {
		f := newFixture(t)
		recorder := request(t, f.handler, http.MethodGet, "/status/missing", map[string]string{
			"Accept": "application/json",
		})
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.Equal(t, "application/problem+json; charset=utf-8", recorder.Header().Get("Content-Type"))
		var problem problemDetail
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &problem))
		assert.Equal(t, "https://statman.dev/errors/not-found", problem.Type)
		assert.Equal(t, http.StatusNotFound, problem.Status)
	})

	t.Run("json suffix", func(t *testing.T) {
		f := newFixture(t)
		recorder := request(t, f.handler, http.MethodGet, "/status/missing.json", nil)
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.Equal(t, "application/problem+json; charset=utf-8", recorder.Header().Get("Content-Type"))
	})

	t.Run("public api", func(t *testing.T) {
		f := newFixture(t)
		recorder := request(t, f.handler, http.MethodGet, "/api/public/status-pages/missing", nil)
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.Equal(t, "application/problem+json; charset=utf-8", recorder.Header().Get("Content-Type"))
	})

	t.Run("private page", func(t *testing.T) {
		f := newFixture(t)
		f.pages.pages["acme"].IsPublic = false
		recorder := request(t, f.handler, http.MethodGet, "/status/acme", nil)
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.NotContains(t, recorder.Body.String(), "Acme Status")
	})

	t.Run("invalid slug is not looked up", func(t *testing.T) {
		f := newFixture(t)
		recorder := request(t, f.handler, http.MethodGet, "/status/UPPER", nil)
		assert.Equal(t, http.StatusNotFound, recorder.Code)
		assert.Equal(t, 0, f.pages.getCalls)
	})
}

func TestCacheTTLAndNoCacheForErrors(t *testing.T) {
	t.Run("public pages cached for ttl", func(t *testing.T) {
		f := newFixture(t, func(deps *Deps) { deps.CacheTTL = 30 * time.Second })
		require.Equal(t, http.StatusOK, request(t, f.handler, http.MethodGet, "/status/acme", nil).Code)
		require.Equal(t, http.StatusOK, request(t, f.handler, http.MethodGet, "/status/acme", nil).Code)
		assert.Equal(t, 1, f.pages.getCalls)

		f.clock.Advance(31 * time.Second)
		require.Equal(t, http.StatusOK, request(t, f.handler, http.MethodGet, "/status/acme", nil).Code)
		assert.Equal(t, 2, f.pages.getCalls)
	})

	t.Run("missing and private pages are not cached", func(t *testing.T) {
		f := newFixture(t, func(deps *Deps) { deps.CacheTTL = 30 * time.Second })
		require.Equal(t, http.StatusNotFound, request(t, f.handler, http.MethodGet, "/status/missing", nil).Code)
		require.Equal(t, http.StatusNotFound, request(t, f.handler, http.MethodGet, "/status/missing", nil).Code)
		assert.Equal(t, 2, f.pages.getCalls)

		f.pages.pages["acme"].IsPublic = false
		require.Equal(t, http.StatusNotFound, request(t, f.handler, http.MethodGet, "/status/acme", nil).Code)
		require.Equal(t, http.StatusNotFound, request(t, f.handler, http.MethodGet, "/status/acme", nil).Code)
		assert.Equal(t, 4, f.pages.getCalls)
	})
}

func TestSecurityHeaders(t *testing.T) {
	f := newFixture(t)
	recorder := request(t, f.handler, http.MethodGet, "/status/acme", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Content-Security-Policy"), "default-src 'none'")
	assert.Contains(t, recorder.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
	assert.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "no-referrer", recorder.Header().Get("Referrer-Policy"))
	assert.Equal(t, "DENY", recorder.Header().Get("X-Frame-Options"))
	assert.Equal(t, successCacheControl, recorder.Header().Get("Cache-Control"))

	embedded := newFixture(t, func(deps *Deps) { deps.AllowEmbedding = true })
	recorder = request(t, embedded.handler, http.MethodGet, "/status/acme", nil)
	assert.Contains(t, recorder.Header().Get("Content-Security-Policy"), "frame-ancestors *")
	assert.Empty(t, recorder.Header().Get("X-Frame-Options"))
}

func TestMethodNotAllowed(t *testing.T) {
	f := newFixture(t)
	recorder := request(t, f.handler, http.MethodPost, "/status/acme", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	assert.Equal(t, http.MethodGet, recorder.Header().Get("Allow"))
}

func TestMountedRouter(t *testing.T) {
	f := newFixture(t)
	router := chi.NewRouter()
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	Mount(router, f.handler)

	assert.Equal(t, http.StatusNoContent, request(t, router, http.MethodGet, "/healthz", nil).Code)
	assert.Equal(t, http.StatusOK, request(t, router, http.MethodGet, "/status/acme", nil).Code)
	assert.Equal(t, http.StatusOK, request(t, router, http.MethodGet, "/status/acme.json", nil).Code)
	assert.Equal(t, http.StatusOK, request(t, router, http.MethodGet, "/api/public/status-pages/acme", nil).Code)
}

func TestWorkspaceTimezoneIsUsed(t *testing.T) {
	f := newFixture(t)
	f.workspace.settings.Timezone = "America/New_York"
	recorder := request(t, f.handler, http.MethodGet, "/status/acme", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "2026-01-03 07:00 EST")
}

func TestNewHandlerValidatesDependencies(t *testing.T) {
	_, err := NewHandler(Deps{})
	require.Error(t, err)
}
