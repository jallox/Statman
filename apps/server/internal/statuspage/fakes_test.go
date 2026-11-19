package statuspage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
)

var (
	pageID    = uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	monitorID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	groupID   = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	fixedNow  = time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC)
)

var errNotImplemented = errors.New("fake: not implemented")

type fakeStatusPages struct {
	mu         sync.Mutex
	pages      map[string]*domain.StatusPage
	components map[uuid.UUID][]domain.StatusPageComponent
	err        error
	getCalls   int
}

func (f *fakeStatusPages) GetBySlug(_ context.Context, slug string) (*domain.StatusPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls++
	if f.err != nil {
		return nil, f.err
	}
	page, ok := f.pages[slug]
	if !ok {
		return nil, fmt.Errorf("%w: status page %s", domain.ErrNotFound, slug)
	}
	copied := *page
	return &copied, nil
}

func (f *fakeStatusPages) ListComponents(_ context.Context, page uuid.UUID) ([]domain.StatusPageComponent, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]domain.StatusPageComponent(nil), f.components[page]...), nil
}

func (f *fakeStatusPages) Create(context.Context, *domain.StatusPage) error { return errNotImplemented }
func (f *fakeStatusPages) Update(context.Context, *domain.StatusPage) error { return errNotImplemented }
func (f *fakeStatusPages) Delete(context.Context, uuid.UUID) error          { return errNotImplemented }
func (f *fakeStatusPages) Get(context.Context, uuid.UUID) (*domain.StatusPage, error) {
	return nil, errNotImplemented
}
func (f *fakeStatusPages) List(_ context.Context) ([]domain.StatusPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pages := make([]domain.StatusPage, 0, len(f.pages))
	for _, page := range f.pages {
		pages = append(pages, *page)
	}
	return pages, nil
}
func (f *fakeStatusPages) CreateComponent(context.Context, *domain.StatusPageComponent) error {
	return errNotImplemented
}
func (f *fakeStatusPages) UpdateComponent(context.Context, *domain.StatusPageComponent) error {
	return errNotImplemented
}
func (f *fakeStatusPages) DeleteComponent(context.Context, uuid.UUID, uuid.UUID) error {
	return errNotImplemented
}

type fakeWorkspace struct {
	settings *domain.WorkspaceSettings
	err      error
}

func (f *fakeWorkspace) Get(context.Context) (*domain.WorkspaceSettings, error) {
	if f.err != nil {
		return nil, f.err
	}
	copied := *f.settings
	return &copied, nil
}

func (f *fakeWorkspace) Update(context.Context, *domain.WorkspaceSettings) error {
	return errNotImplemented
}

type fakeMonitors struct {
	mu        sync.Mutex
	monitors  map[uuid.UUID]*domain.Monitor
	err       error
	getCalls  map[uuid.UUID]int
	listCalls int
}

func (f *fakeMonitors) Get(_ context.Context, id uuid.UUID) (*domain.Monitor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getCalls == nil {
		f.getCalls = make(map[uuid.UUID]int)
	}
	f.getCalls[id]++
	if f.err != nil {
		return nil, f.err
	}
	monitor, ok := f.monitors[id]
	if !ok {
		return nil, fmt.Errorf("%w: monitor %s", domain.ErrNotFound, id)
	}
	copied := *monitor
	return &copied, nil
}

func (f *fakeMonitors) List(_ context.Context, filter domain.MonitorFilter) ([]domain.Monitor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.err != nil {
		return nil, f.err
	}
	var result []domain.Monitor
	for _, monitor := range f.monitors {
		if filter.GroupID != nil {
			if monitor.GroupID == nil || *monitor.GroupID != *filter.GroupID {
				continue
			}
		}
		result = append(result, *monitor)
	}
	if filter.Limit > 0 && len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (f *fakeMonitors) Create(context.Context, *domain.Monitor) error { return errNotImplemented }
func (f *fakeMonitors) Update(context.Context, *domain.Monitor) error { return errNotImplemented }
func (f *fakeMonitors) Delete(context.Context, uuid.UUID) error       { return errNotImplemented }
func (f *fakeMonitors) ListDue(context.Context, time.Time, int) ([]domain.Monitor, error) {
	return nil, errNotImplemented
}
func (f *fakeMonitors) UpdateNextRun(context.Context, uuid.UUID, time.Time) error {
	return errNotImplemented
}

type fakeStates struct {
	mu     sync.Mutex
	states map[uuid.UUID]*domain.MonitorState
	err    error
	calls  map[uuid.UUID]int
}

func (f *fakeStates) Get(_ context.Context, id uuid.UUID) (*domain.MonitorState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = make(map[uuid.UUID]int)
	}
	f.calls[id]++
	if f.err != nil {
		return nil, f.err
	}
	state, ok := f.states[id]
	if !ok {
		return nil, fmt.Errorf("%w: monitor state %s", domain.ErrNotFound, id)
	}
	copied := *state
	return &copied, nil
}

func (f *fakeStates) ApplyResult(context.Context, uuid.UUID, domain.CheckResult, int, int, *int) (domain.MonitorState, bool, error) {
	return domain.MonitorState{}, false, errNotImplemented
}

type fakeResults struct {
	mu     sync.Mutex
	uptime map[uuid.UUID][]domain.UptimeDay
	recent map[uuid.UUID][]domain.CheckResult
	err    error
	calls  map[uuid.UUID]int
}

func (f *fakeResults) DailyUptime(_ context.Context, id uuid.UUID, _ int, _ time.Time) ([]domain.UptimeDay, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = make(map[uuid.UUID]int)
	}
	f.calls[id]++
	if f.err != nil {
		return nil, f.err
	}
	return append([]domain.UptimeDay(nil), f.uptime[id]...), nil
}

func (f *fakeResults) Insert(context.Context, *domain.CheckResult) error { return errNotImplemented }
func (f *fakeResults) ListByMonitor(_ context.Context, id uuid.UUID, from, to time.Time, _ int, _ string) ([]domain.CheckResult, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, "", f.err
	}
	samples := make([]domain.CheckResult, 0)
	for _, sample := range f.recent[id] {
		if sample.CheckedAt.Before(from) || sample.CheckedAt.After(to) {
			continue
		}
		samples = append(samples, sample)
	}
	return samples, "", nil
}
func (f *fakeResults) DeleteOlderThan(context.Context, time.Time) (int64, error) {
	return 0, errNotImplemented
}

type fixture struct {
	pages     *fakeStatusPages
	workspace *fakeWorkspace
	monitors  *fakeMonitors
	states    *fakeStates
	results   *fakeResults
	clock     *clock.FakeClock
	handler   http.Handler
}

func newFixture(t *testing.T, opts ...func(*Deps)) *fixture {
	t.Helper()

	page := &domain.StatusPage{
		ID:       pageID,
		Name:     "Acme Status",
		Slug:     "acme",
		IsPublic: true,
		Config: domain.StatusPageConfig{
			Title:        "Acme Status",
			Description:  "Live status of Acme services.",
			LogoURL:      "https://example.com/logo.svg",
			PrimaryColor: "#2563eb",
			ShowUptime:   true,
			UptimeDays:   3,
		},
		UpdatedAt: fixedNow.Add(-time.Hour),
	}
	monitor := &domain.Monitor{ID: monitorID, Name: "API", Description: "Public API", Enabled: true}
	state := &domain.MonitorState{MonitorID: monitorID, Status: domain.StatusUp}

	f := &fixture{
		pages: &fakeStatusPages{
			pages: map[string]*domain.StatusPage{"acme": page},
			components: map[uuid.UUID][]domain.StatusPageComponent{
				pageID: {{
					ID:           uuid.MustParse("33333333-3333-3333-3333-333333333333"),
					StatusPageID: pageID,
					Name:         "API",
					Description:  "Public API",
					MonitorID:    &monitorID,
					SortOrder:    0,
					ShowUptime:   true,
				}},
			},
		},
		workspace: &fakeWorkspace{settings: &domain.WorkspaceSettings{Name: "Acme", Timezone: "UTC", Branding: map[string]any{}}},
		monitors:  &fakeMonitors{monitors: map[uuid.UUID]*domain.Monitor{monitorID: monitor}},
		states:    &fakeStates{states: map[uuid.UUID]*domain.MonitorState{monitorID: state}},
		results: &fakeResults{uptime: map[uuid.UUID][]domain.UptimeDay{
			monitorID: {
				{Day: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), UpChecks: 1440, TotalChecks: 1440},
				{Day: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), UpChecks: 1440, TotalChecks: 1440},
				{Day: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), UpChecks: 720, TotalChecks: 720},
			},
		}},
		clock: clock.NewFakeClock(fixedNow),
	}

	deps := Deps{
		StatusPages:        f.pages,
		Workspace:          f.workspace,
		Monitors:           f.monitors,
		States:             f.states,
		Results:            f.results,
		Clock:              f.clock,
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		CacheTTL:           -1,
		AutoRefreshSeconds: 60,
	}
	for _, opt := range opts {
		opt(&deps)
	}

	handler, err := NewHandler(deps)
	require.NoError(t, err)
	f.handler = handler
	return f
}
