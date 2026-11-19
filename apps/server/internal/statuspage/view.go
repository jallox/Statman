package statuspage

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/status"
)

const (
	DefaultPrimaryColor = "#2563eb"
	DefaultTimezone     = "UTC"
	maxGroupMonitors    = 500
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	colorPattern = regexp.MustCompile(`^(?:#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})|rgba?\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}(?:\s*,\s*(?:0|1|0?\.\d+))?\s*\)|[a-zA-Z]{3,20})$`)

	statusRank = map[domain.MonitorStatus]int{
		domain.StatusUp:       0,
		domain.StatusUnknown:  1,
		domain.StatusDegraded: 2,
		domain.StatusDown:     3,
	}
)

type PageView struct {
	Slug         string                  `json:"slug"`
	Name         string                  `json:"name"`
	IsPublic     bool                    `json:"is_public"`
	Config       domain.StatusPageConfig `json:"config"`
	Status       string                  `json:"status"`
	UpdatedAt    time.Time               `json:"updated_at"`
	Components   []ComponentView         `json:"components"`
	Incidents    []IncidentView          `json:"incidents"`
	Maintenances []MaintenanceView       `json:"maintenances"`

	Standalone         []ComponentView `json:"-"`
	Groups             []ComponentView `json:"-"`
	Title              string          `json:"-"`
	Description        string          `json:"-"`
	LogoURL            string          `json:"-"`
	PrimaryColor       string          `json:"-"`
	StatusLabel        string          `json:"-"`
	StatusClass        string          `json:"-"`
	UpdatedLabel       string          `json:"-"`
	UpdatedAtISO       string          `json:"-"`
	Timezone           string          `json:"-"`
	PoweredBy          string          `json:"-"`
	AutoRefreshSeconds int             `json:"-"`
	ShowUptimeLegend   bool            `json:"-"`
	Styles             template.CSS    `json:"-"`
}

type ComponentView struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Status         string          `json:"status"`
	MonitorID      *string         `json:"monitor_id"`
	MonitorGroupID *string         `json:"monitor_group_id"`
	UptimePct      *float64        `json:"uptime_pct"`
	UptimeDays     *int            `json:"uptime_days"`
	UptimeHistory  []UptimeDayView `json:"uptime_history"`

	DisplayName  string          `json:"-"`
	IsGroup      bool            `json:"-"`
	DefaultOpen  bool            `json:"-"`
	MonitorCount int             `json:"-"`
	Children     []ComponentView `json:"-"`
	StatusLabel  string          `json:"-"`
	StatusClass  string          `json:"-"`
	UptimeLabel  string          `json:"-"`
	Bars         []BarView       `json:"-"`
	ShowUptime   bool            `json:"-"`
}

type UptimeDayView struct {
	Day          string   `json:"day"`
	UptimePct    *float64 `json:"uptime_pct"`
	UpChecks     int      `json:"up_checks"`
	TotalChecks  int      `json:"total_checks"`
	AvgLatencyMS float64  `json:"avg_latency_ms"`
}

type BarView struct {
	Class string
	Title string
	Label string
}

type IncidentView struct {
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Severity  string    `json:"severity"`
	StartedAt time.Time `json:"started_at"`
}

type MaintenanceView struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
}

type builder struct {
	statusPages domain.StatusPageRepository
	workspace   domain.WorkspaceRepository
	monitors    domain.MonitorRepository
	states      domain.MonitorStateRepository
	results     domain.CheckResultRepository
	clock       domain.Clock
	logger      logger
	poweredBy   string
	autoRefresh int
}

type logger interface {
	Warn(msg string, args ...any)
}

type buildState struct {
	now           time.Time
	days          int
	showUptime    bool
	location      *time.Location
	monitors      map[uuid.UUID]*domain.Monitor
	states        map[uuid.UUID]domain.MonitorState
	groupMonitors map[uuid.UUID][]domain.Monitor
	uptime        map[uuid.UUID][]domain.UptimeDay
	branding      map[string]any
}

func validSlug(slug string) bool {
	return slugPattern.MatchString(slug)
}

func (b *builder) Build(ctx context.Context, slug string) (*PageView, error) {
	now := b.clock.Now().UTC()

	page, err := b.statusPages.GetBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("load status page %q: %w", slug, err)
	}
	if !page.IsPublic {
		return nil, fmt.Errorf("%w: status page %q is not public", domain.ErrNotFound, slug)
	}

	components, err := b.statusPages.ListComponents(ctx, page.ID)
	if err != nil {
		return nil, fmt.Errorf("load status page %q components: %w", slug, err)
	}
	sortComponents(components)

	settings := b.loadWorkspace(ctx)
	location := loadLocation(settings.Timezone)
	days := uptimeWindow(page.Config)

	state := &buildState{
		now:           now,
		days:          days,
		showUptime:    page.Config.ShowUptime,
		location:      location,
		monitors:      make(map[uuid.UUID]*domain.Monitor),
		states:        make(map[uuid.UUID]domain.MonitorState),
		groupMonitors: make(map[uuid.UUID][]domain.Monitor),
		uptime:        make(map[uuid.UUID][]domain.UptimeDay),
		branding:      settings.Branding,
	}

	views := make([]ComponentView, 0, len(components))
	statuses := make([]domain.MonitorStatus, 0, len(components))
	showLegend := false
	for _, component := range components {
		view, err := b.buildComponent(ctx, state, component)
		if err != nil {
			return nil, fmt.Errorf("build status page %q component %s: %w", slug, component.ID, err)
		}
		if view.ShowUptime {
			showLegend = true
		}
		statuses = append(statuses, domain.MonitorStatus(view.Status))
		views = append(views, view)
	}

	global := worstStatus(statuses...)
	standalone, groups := partitionViews(views)
	pageView := &PageView{
		Slug:               page.Slug,
		Name:               page.Name,
		IsPublic:           page.IsPublic,
		Config:             page.Config,
		Status:             string(global),
		UpdatedAt:          now,
		Components:         views,
		Standalone:         standalone,
		Groups:             groups,
		Incidents:          []IncidentView{},
		Maintenances:       []MaintenanceView{},
		StatusLabel:        statusLabel(global),
		StatusClass:        statusClass(global),
		UpdatedLabel:       now.In(location).Format("2006-01-02 15:04 MST"),
		UpdatedAtISO:       now.Format(time.RFC3339),
		Timezone:           location.String(),
		AutoRefreshSeconds: b.autoRefresh,
		ShowUptimeLegend:   showLegend,
	}
	applyBranding(pageView, page, settings, b.poweredBy)
	return pageView, nil
}

func (b *builder) buildComponent(ctx context.Context, state *buildState, component domain.StatusPageComponent) (ComponentView, error) {
	view := ComponentView{
		ID:            component.ID.String(),
		Name:          component.Name,
		DisplayName:   component.Name,
		Description:   component.Description,
		DefaultOpen:   true,
		UptimeHistory: []UptimeDayView{},
		UptimeLabel:   "No uptime data",
	}

	var (
		series      [][]domain.UptimeDay
		statuses    []domain.MonitorStatus
		hasMonitors bool
	)

	switch {
	case component.MonitorID != nil:
		view.MonitorID = stringPtr(component.MonitorID.String())
		child, uptime, err := b.buildMonitorView(ctx, state, *component.MonitorID, component.Name, component.Description, component.ShowUptime)
		if err != nil {
			return view, err
		}
		view.DisplayName = child.DisplayName
		view.UptimePct = child.UptimePct
		view.UptimeDays = child.UptimeDays
		view.UptimeHistory = child.UptimeHistory
		view.UptimeLabel = child.UptimeLabel
		view.Bars = child.Bars
		view.ShowUptime = child.ShowUptime
		view.Status = child.Status
		view.StatusLabel = child.StatusLabel
		view.StatusClass = child.StatusClass
		if child.Status != "" {
			statuses = append(statuses, domain.MonitorStatus(child.Status))
			hasMonitors = true
		}
		series = append(series, uptime)
	case component.MonitorGroupID != nil:
		view.MonitorGroupID = stringPtr(component.MonitorGroupID.String())
		view.IsGroup = true
		view.DefaultOpen = groupDefaultOpen(state.branding, component.ID.String())
		monitors, err := b.loadGroupMonitors(ctx, state, *component.MonitorGroupID)
		if err != nil {
			return view, err
		}
		sort.SliceStable(monitors, func(i, j int) bool {
			if monitors[i].Name != monitors[j].Name {
				return monitors[i].Name < monitors[j].Name
			}
			return monitors[i].ID.String() < monitors[j].ID.String()
		})
		view.Children = make([]ComponentView, 0, len(monitors))
		for i := range monitors {
			child, uptime, err := b.buildMonitorView(ctx, state, monitors[i].ID, monitors[i].Name, monitors[i].Description, component.ShowUptime)
			if err != nil {
				return view, err
			}
			view.Children = append(view.Children, child)
			statuses = append(statuses, domain.MonitorStatus(child.Status))
			series = append(series, uptime)
			hasMonitors = true
		}
		view.MonitorCount = len(view.Children)
	}

	aggregated := combineUptime(series)
	if hasMonitors {
		percentage := uptimePercentage(aggregated)
		days := state.days
		view.UptimePct = percentage
		view.UptimeDays = &days
		view.UptimeHistory = uptimeHistory(aggregated)
		view.UptimeLabel = uptimeSummary(percentage, days)
		view.Bars = uptimeBars(aggregated)
		view.ShowUptime = state.showUptime && component.ShowUptime
	}

	componentStatus := worstStatus(statuses...)
	if !hasMonitors {
		componentStatus = domain.StatusUnknown
	}
	view.Status = string(componentStatus)
	view.StatusLabel = statusLabel(componentStatus)
	view.StatusClass = statusClass(componentStatus)
	return view, nil
}

func (b *builder) buildMonitorView(ctx context.Context, state *buildState, id uuid.UUID, fallbackName, description string, showUptime bool) (ComponentView, []domain.UptimeDay, error) {
	view := ComponentView{
		ID:            id.String(),
		Name:          fallbackName,
		DisplayName:   fallbackName,
		Description:   description,
		MonitorID:     stringPtr(id.String()),
		UptimeHistory: []UptimeDayView{},
		UptimeLabel:   "No uptime data",
	}

	monitor, err := b.loadMonitor(ctx, state, id)
	if err != nil {
		return view, nil, err
	}
	if monitor != nil {
		view.DisplayName = monitor.Name
		view.Description = monitor.Description
		current, err := b.loadState(ctx, state, id)
		if err != nil {
			return view, nil, err
		}
		status := normalizeStatus(current.Status)
		view.Status = string(status)
		view.StatusLabel = statusLabel(status)
		view.StatusClass = statusClass(status)
		uptime, err := b.loadUptime(ctx, state, id)
		if err != nil {
			return view, nil, err
		}
		percentage := uptimePercentage(uptime)
		days := state.days
		view.UptimePct = percentage
		view.UptimeDays = &days
		view.UptimeHistory = uptimeHistory(uptime)
		view.UptimeLabel = uptimeSummary(percentage, days)
		view.Bars = uptimeBars(uptime)
		view.ShowUptime = state.showUptime && showUptime
		return view, uptime, nil
	}

	status := domain.StatusUnknown
	view.Status = string(status)
	view.StatusLabel = statusLabel(status)
	view.StatusClass = statusClass(status)
	return view, nil, nil
}

func (b *builder) loadWorkspace(ctx context.Context) *domain.WorkspaceSettings {
	settings, err := b.workspace.Get(ctx)
	if err != nil {
		b.logger.Warn("load workspace settings for status page", "error", err.Error())
		return &domain.WorkspaceSettings{Timezone: DefaultTimezone, Branding: map[string]any{}}
	}
	if settings == nil {
		return &domain.WorkspaceSettings{Timezone: DefaultTimezone, Branding: map[string]any{}}
	}
	return settings
}

func (b *builder) loadMonitor(ctx context.Context, state *buildState, id uuid.UUID) (*domain.Monitor, error) {
	if monitor, ok := state.monitors[id]; ok {
		return monitor, nil
	}
	monitor, err := b.monitors.Get(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			state.monitors[id] = nil
			return nil, nil
		}
		return nil, fmt.Errorf("load monitor %s: %w", id, err)
	}
	state.monitors[id] = monitor
	return monitor, nil
}

func (b *builder) loadState(ctx context.Context, state *buildState, id uuid.UUID) (domain.MonitorState, error) {
	if current, ok := state.states[id]; ok {
		return current, nil
	}
	current, err := b.states.Get(ctx, id)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.MonitorState{}, fmt.Errorf("load monitor state %s: %w", id, err)
		}
		current = &domain.MonitorState{MonitorID: id}
	}
	state.states[id] = *current
	return *current, nil
}

func (b *builder) loadGroupMonitors(ctx context.Context, state *buildState, id uuid.UUID) ([]domain.Monitor, error) {
	if monitors, ok := state.groupMonitors[id]; ok {
		return monitors, nil
	}
	monitors, err := b.monitors.List(ctx, domain.MonitorFilter{GroupID: &id, Limit: maxGroupMonitors})
	if err != nil {
		return nil, fmt.Errorf("load monitors for group %s: %w", id, err)
	}
	state.groupMonitors[id] = monitors
	for i := range monitors {
		if _, ok := state.monitors[monitors[i].ID]; !ok {
			state.monitors[monitors[i].ID] = &monitors[i]
		}
	}
	return monitors, nil
}

func (b *builder) loadUptime(ctx context.Context, state *buildState, id uuid.UUID) ([]domain.UptimeDay, error) {
	if series, ok := state.uptime[id]; ok {
		return series, nil
	}
	series, err := status.DailyUptime(ctx, b.results, id, state.days, state.now)
	if err != nil {
		return nil, fmt.Errorf("load uptime for monitor %s: %w", id, err)
	}
	state.uptime[id] = series
	return series, nil
}

func applyBranding(view *PageView, page *domain.StatusPage, settings *domain.WorkspaceSettings, poweredBy string) {
	branding := settings.Branding

	view.Title = firstNonEmpty(page.Config.Title, page.Name, brandingString(branding, "title"), settings.Name, "Status")
	view.Description = firstNonEmpty(page.Config.Description, brandingString(branding, "description"))
	view.LogoURL = sanitizeLogoURL(firstNonEmpty(page.Config.LogoURL, brandingString(branding, "logo_url")))
	view.PrimaryColor = sanitizeColor(firstNonEmpty(page.Config.PrimaryColor, brandingString(branding, "primary_color")))
	view.PoweredBy = poweredBy
	if override := brandingString(branding, "powered_by"); override != "" {
		view.PoweredBy = override
	}
	if brandingBool(branding, "hide_powered_by") {
		view.PoweredBy = ""
	}
}

func sortComponents(components []domain.StatusPageComponent) {
	sort.SliceStable(components, func(i, j int) bool {
		if components[i].SortOrder != components[j].SortOrder {
			return components[i].SortOrder < components[j].SortOrder
		}
		if components[i].Name != components[j].Name {
			return components[i].Name < components[j].Name
		}
		return components[i].ID.String() < components[j].ID.String()
	})
}

func partitionViews(views []ComponentView) ([]ComponentView, []ComponentView) {
	standalone := make([]ComponentView, 0, len(views))
	groups := make([]ComponentView, 0)
	for _, view := range views {
		if view.IsGroup {
			groups = append(groups, view)
			continue
		}
		standalone = append(standalone, view)
	}
	return standalone, groups
}

func groupDefaultOpen(branding map[string]any, componentID string) bool {
	defaults, ok := branding["status_page_group_defaults"].(map[string]any)
	if !ok {
		return true
	}
	value, ok := defaults[componentID]
	if !ok {
		return true
	}
	switch current := value.(type) {
	case bool:
		return current
	case string:
		normalized := strings.ToLower(strings.TrimSpace(current))
		return normalized == "open" || normalized == "true" || normalized == "1"
	case float64:
		return current != 0
	default:
		return true
	}
}

func (b *builder) ResolveDefaultSlug(ctx context.Context) (string, error) {
	settings := b.loadWorkspace(ctx)
	if slug := brandingString(settings.Branding, "default_status_page_slug"); validSlug(slug) {
		page, err := b.statusPages.GetBySlug(ctx, slug)
		if err == nil && page.IsPublic {
			return page.Slug, nil
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return "", fmt.Errorf("load default status page %q: %w", slug, err)
		}
	}

	if raw := brandingString(settings.Branding, "default_monitor_id"); raw != "" {
		monitorID, err := uuid.Parse(raw)
		if err == nil {
			slug, err := b.findPageForMonitor(ctx, monitorID)
			if err != nil {
				return "", err
			}
			if slug != "" {
				return slug, nil
			}
		}
	}

	pages, err := b.statusPages.List(ctx)
	if err != nil {
		return "", fmt.Errorf("list status pages: %w", err)
	}
	for _, page := range pages {
		if page.IsPublic {
			return page.Slug, nil
		}
	}
	return "", domain.ErrNotFound
}

func (b *builder) findPageForMonitor(ctx context.Context, monitorID uuid.UUID) (string, error) {
	pages, err := b.statusPages.List(ctx)
	if err != nil {
		return "", fmt.Errorf("list status pages for default monitor: %w", err)
	}
	sort.SliceStable(pages, func(i, j int) bool {
		if pages[i].Name != pages[j].Name {
			return pages[i].Name < pages[j].Name
		}
		return pages[i].Slug < pages[j].Slug
	})
	for _, page := range pages {
		if !page.IsPublic {
			continue
		}
		components, err := b.statusPages.ListComponents(ctx, page.ID)
		if err != nil {
			return "", fmt.Errorf("list components for default status page %q: %w", page.Slug, err)
		}
		for _, component := range components {
			if component.MonitorID != nil && *component.MonitorID == monitorID {
				return page.Slug, nil
			}
			if component.MonitorGroupID == nil {
				continue
			}
			monitors, err := b.monitors.List(ctx, domain.MonitorFilter{GroupID: component.MonitorGroupID, Limit: maxGroupMonitors})
			if err != nil {
				return "", fmt.Errorf("list group monitors for default status page %q: %w", page.Slug, err)
			}
			for i := range monitors {
				if monitors[i].ID == monitorID {
					return page.Slug, nil
				}
			}
		}
	}
	return "", nil
}

func combineUptime(series [][]domain.UptimeDay) []domain.UptimeDay {
	if len(series) == 0 {
		return nil
	}
	byDay := make(map[time.Time]*domain.UptimeDay)
	order := make([]time.Time, 0)
	for _, days := range series {
		for _, day := range days {
			key := day.Day.UTC()
			aggregated, ok := byDay[key]
			if !ok {
				aggregated = &domain.UptimeDay{Day: key}
				byDay[key] = aggregated
				order = append(order, key)
			}
			aggregated.UpChecks += day.UpChecks
			aggregated.TotalChecks += day.TotalChecks
			aggregated.AvgLatencyMS += day.AvgLatencyMS * float64(day.TotalChecks)
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })

	result := make([]domain.UptimeDay, 0, len(order))
	for _, day := range order {
		aggregated := *byDay[day]
		if aggregated.TotalChecks > 0 {
			aggregated.AvgLatencyMS = round2(aggregated.AvgLatencyMS / float64(aggregated.TotalChecks))
		}
		result = append(result, aggregated)
	}
	return result
}

func uptimePercentage(days []domain.UptimeDay) *float64 {
	var up, total int
	for _, day := range days {
		up += day.UpChecks
		total += day.TotalChecks
	}
	if total == 0 {
		return nil
	}
	value := round2(float64(up) / float64(total) * 100)
	return &value
}

func uptimeHistory(days []domain.UptimeDay) []UptimeDayView {
	history := make([]UptimeDayView, 0, len(days))
	for _, day := range days {
		entry := UptimeDayView{
			Day:          day.Day.UTC().Format("2006-01-02"),
			UpChecks:     day.UpChecks,
			TotalChecks:  day.TotalChecks,
			AvgLatencyMS: round2(day.AvgLatencyMS),
		}
		if day.TotalChecks > 0 {
			percentage := round2(float64(day.UpChecks) / float64(day.TotalChecks) * 100)
			entry.UptimePct = &percentage
		}
		history = append(history, entry)
	}
	return history
}

func uptimeBars(days []domain.UptimeDay) []BarView {
	bars := make([]BarView, 0, len(days))
	for _, day := range days {
		date := day.Day.UTC().Format("2006-01-02")
		switch {
		case day.TotalChecks == 0:
			bars = append(bars, BarView{
				Class: "is-no-data",
				Title: date + ": no data",
				Label: "No data on " + date,
			})
		default:
			percentage := round2(float64(day.UpChecks) / float64(day.TotalChecks) * 100)
			bars = append(bars, BarView{
				Class: barClass(percentage),
				Title: fmt.Sprintf("%s: %.2f%% uptime (%d checks)", date, percentage, day.TotalChecks),
				Label: fmt.Sprintf("%s, %.2f%% uptime, %d checks", date, percentage, day.TotalChecks),
			})
		}
	}
	return bars
}

func barClass(percentage float64) string {
	switch {
	case percentage >= 99.9:
		return "is-up"
	case percentage >= 95:
		return "is-degraded"
	default:
		return "is-down"
	}
}

func uptimeSummary(percentage *float64, days int) string {
	if percentage == nil {
		return fmt.Sprintf("No uptime data over the last %d %s", days, dayWord(days))
	}
	return fmt.Sprintf("%.2f%% uptime over the last %d %s", *percentage, days, dayWord(days))
}

func uptimeWindow(config domain.StatusPageConfig) int {
	days := config.UptimeDays
	if days <= 0 {
		days = status.DefaultUptimeDays
	}
	if days > status.MaxUptimeDays {
		days = status.MaxUptimeDays
	}
	return days
}

func worstStatus(statuses ...domain.MonitorStatus) domain.MonitorStatus {
	worst := ""
	for _, raw := range statuses {
		current := normalizeStatus(raw)
		if worst == "" || statusRank[current] > statusRank[domain.MonitorStatus(worst)] {
			worst = string(current)
		}
	}
	if worst == "" {
		return domain.StatusUnknown
	}
	return domain.MonitorStatus(worst)
}

func normalizeStatus(status domain.MonitorStatus) domain.MonitorStatus {
	switch status {
	case domain.StatusUp, domain.StatusDegraded, domain.StatusDown:
		return status
	default:
		return domain.StatusUnknown
	}
}

func statusLabel(status domain.MonitorStatus) string {
	switch normalizeStatus(status) {
	case domain.StatusUp:
		return "Operational"
	case domain.StatusDegraded:
		return "Degraded"
	case domain.StatusDown:
		return "Outage"
	default:
		return "Unknown"
	}
}

func statusClass(status domain.MonitorStatus) string {
	return string(normalizeStatus(status))
}

func loadLocation(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return location
}

func sanitizeColor(value string) string {
	value = strings.TrimSpace(value)
	if colorPattern.MatchString(value) {
		return value
	}
	return DefaultPrimaryColor
}

func sanitizeLogoURL(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 2048 {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return ""
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ""
	}
	return parsed.String()
}

func brandingString(branding map[string]any, key string) string {
	if branding == nil {
		return ""
	}
	value, ok := branding[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

func brandingBool(branding map[string]any, key string) bool {
	if branding == nil {
		return false
	}
	value, ok := branding[key].(bool)
	return ok && value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func stringPtr(value string) *string {
	return &value
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func dayWord(days int) string {
	if days == 1 {
		return "day"
	}
	return "days"
}
