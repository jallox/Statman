//go:build integration

package store_test

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/db"
	"statman/apps/server/internal/platform/migrate"
	"statman/apps/server/internal/store"
)

func TestRepositoriesIntegration(t *testing.T) {
	repos, _ := newTestRepositories(t)

	t.Run("seeded roles", func(t *testing.T) {
		ctx := context.Background()
		owner, err := repos.Roles.GetByName(ctx, "owner")
		require.NoError(t, err)
		assert.Equal(t, []string{"*"}, owner.Permissions)
		assert.True(t, owner.IsSystem)

		roles, err := repos.Roles.List(ctx)
		require.NoError(t, err)
		assert.Len(t, roles, 4)
	})

	t.Run("monitor state and apply result", func(t *testing.T) {
		ctx := context.Background()
		degraded := 100
		monitor := createMonitor(t, repos, "apply-result", 2, 1, &degraded, time.Now().UTC().Add(time.Hour), true)

		initialState, err := repos.States.Get(ctx, monitor.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.StatusUnknown, initialState.Status)

		checkedAt := time.Date(2026, time.November, 13, 10, 0, 0, 0, time.UTC)
		apply := func(result domain.CheckResult) (domain.MonitorState, bool) {
			state, changed, err := repos.States.ApplyResult(ctx, monitor.ID, result, 2, 1, &degraded)
			require.NoError(t, err)
			return state, changed
		}
		result := func(status domain.MonitorStatus, latency int, at time.Time) domain.CheckResult {
			return domain.CheckResult{Status: status, LatencyMS: latency, CheckedAt: at}
		}

		state, changed := apply(result(domain.StatusUp, 50, checkedAt))
		assert.Equal(t, domain.StatusUp, state.Status)
		assert.True(t, changed)

		state, changed = apply(result(domain.StatusDown, 0, checkedAt.Add(time.Minute)))
		assert.Equal(t, domain.StatusUp, state.Status)
		assert.False(t, changed)
		assert.Equal(t, 1, state.ConsecutiveFailures)

		state, changed = apply(result(domain.StatusDown, 0, checkedAt.Add(2*time.Minute)))
		assert.Equal(t, domain.StatusDown, state.Status)
		assert.True(t, changed)
		assert.Equal(t, 2, state.ConsecutiveFailures)

		state, changed = apply(result(domain.StatusDown, 0, checkedAt.Add(3*time.Minute)))
		assert.Equal(t, domain.StatusDown, state.Status)
		assert.False(t, changed)

		state, changed = apply(result(domain.StatusUp, 20, checkedAt.Add(4*time.Minute)))
		assert.Equal(t, domain.StatusUp, state.Status)
		assert.True(t, changed)

		state, changed = apply(result(domain.StatusUp, 150, checkedAt.Add(5*time.Minute)))
		assert.Equal(t, domain.StatusDegraded, state.Status)
		assert.True(t, changed)

		results, next, err := repos.Results.ListByMonitor(ctx, monitor.ID, time.Unix(0, 0), checkedAt.Add(time.Hour), 10, "")
		require.NoError(t, err)
		assert.Empty(t, next)
		assert.Len(t, results, 6)

		uptime, err := repos.Results.DailyUptime(ctx, monitor.ID, 1, checkedAt.Add(time.Hour))
		require.NoError(t, err)
		require.Len(t, uptime, 1)
		assert.Equal(t, 6, uptime[0].TotalChecks)
		assert.Equal(t, 3, uptime[0].UpChecks)
		assert.InDelta(t, 50, uptime[0].UptimePct, 0.01)
	})

	t.Run("result pagination", func(t *testing.T) {
		ctx := context.Background()
		monitor := createMonitor(t, repos, "pagination", 3, 1, nil, time.Now().UTC().Add(time.Hour), true)
		base := time.Date(2026, time.November, 13, 8, 0, 0, 0, time.UTC)

		for i := 0; i < 3; i++ {
			result := domain.CheckResult{
				MonitorID: monitor.ID,
				Status:    domain.StatusUp,
				LatencyMS: i,
				CheckedAt: base.Add(time.Duration(i) * time.Minute),
			}
			require.NoError(t, repos.Results.Insert(ctx, &result))
			assert.NotZero(t, result.ID)
		}

		page, next, err := repos.Results.ListByMonitor(ctx, monitor.ID, time.Unix(0, 0), base.Add(time.Hour), 2, "")
		require.NoError(t, err)
		assert.Len(t, page, 2)
		require.NotEmpty(t, next)

		rest, next, err := repos.Results.ListByMonitor(ctx, monitor.ID, time.Unix(0, 0), base.Add(time.Hour), 2, next)
		require.NoError(t, err)
		assert.Len(t, rest, 1)
		assert.Empty(t, next)
	})

	t.Run("list due monitors", func(t *testing.T) {
		ctx := context.Background()
		now := time.Now().UTC()

		due := createMonitor(t, repos, "due", 3, 1, nil, now.Add(-time.Minute), true)
		createMonitor(t, repos, "future", 3, 1, nil, now.Add(time.Hour), true)
		createMonitor(t, repos, "disabled", 3, 1, nil, now.Add(-time.Minute), false)

		monitors, err := repos.Monitors.ListDue(ctx, now, 10)
		require.NoError(t, err)
		require.Len(t, monitors, 1)
		assert.Equal(t, due.ID, monitors[0].ID)
	})

	t.Run("monitor constraints and filters", func(t *testing.T) {
		ctx := context.Background()
		invalid := domain.Monitor{
			Name:              "invalid",
			Type:              domain.MonitorTypeHTTP,
			IntervalSeconds:   5,
			TimeoutMS:         1000,
			FailureThreshold:  1,
			RecoveryThreshold: 1,
			Enabled:           true,
		}
		err := repos.Monitors.Create(ctx, &invalid)
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrValidation)

		enabled := true
		monitors, err := repos.Monitors.List(ctx, domain.MonitorFilter{Enabled: &enabled, Limit: 100})
		require.NoError(t, err)
		assert.NotEmpty(t, monitors)
	})

	t.Run("users sessions and api tokens", func(t *testing.T) {
		ctx := context.Background()
		owner, err := repos.Roles.GetByName(ctx, "owner")
		require.NoError(t, err)

		user := domain.User{
			Email:        "Owner@Example.com",
			PasswordHash: "hash",
			Name:         "Owner",
			RoleID:       owner.ID,
			IsActive:     true,
		}
		require.NoError(t, repos.Users.Create(ctx, &user))
		assert.NotEqual(t, uuid.Nil, user.ID)
		assert.Equal(t, "owner@example.com", user.Email)

		loaded, err := repos.Users.GetByEmail(ctx, "OWNER@example.com")
		require.NoError(t, err)
		assert.Equal(t, user.ID, loaded.ID)

		count, err := repos.Users.Count(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)

		session := domain.Session{
			UserID:    user.ID,
			TokenHash: "session-hash",
			CSRFHash:  "csrf-hash",
			UserAgent: "test",
			IP:        "127.0.0.1",
			ExpiresAt: time.Now().UTC().Add(time.Hour),
		}
		require.NoError(t, repos.Sessions.Create(ctx, &session))
		foundSession, err := repos.Sessions.GetByTokenHash(ctx, "session-hash")
		require.NoError(t, err)
		assert.Equal(t, session.ID, foundSession.ID)

		token := domain.APIToken{
			UserID:    user.ID,
			Name:      "ci",
			Prefix:    "stm_prefix",
			TokenHash: "token-hash",
			Scopes:    []string{"monitor:read"},
		}
		require.NoError(t, repos.APITokens.Create(ctx, &token))
		tokens, err := repos.APITokens.ListByUser(ctx, user.ID)
		require.NoError(t, err)
		assert.Len(t, tokens, 1)

		require.NoError(t, repos.APITokens.Touch(ctx, token.ID, time.Now().UTC()))
		require.NoError(t, repos.APITokens.Revoke(ctx, token.ID, user.ID))
	})

	t.Run("status pages and workspace", func(t *testing.T) {
		ctx := context.Background()
		page := domain.StatusPage{
			Name:     "Public",
			Slug:     "public",
			IsPublic: true,
			Config:   domain.StatusPageConfig{Title: "Status", ShowUptime: true, UptimeDays: 30},
		}
		require.NoError(t, repos.StatusPages.Create(ctx, &page))

		bySlug, err := repos.StatusPages.GetBySlug(ctx, "public")
		require.NoError(t, err)
		assert.Equal(t, "Status", bySlug.Config.Title)

		component := domain.StatusPageComponent{
			StatusPageID: page.ID,
			Name:         "API",
			SortOrder:    1,
			ShowUptime:   true,
		}
		require.NoError(t, repos.StatusPages.CreateComponent(ctx, &component))
		components, err := repos.StatusPages.ListComponents(ctx, page.ID)
		require.NoError(t, err)
		require.Len(t, components, 1)
		assert.Equal(t, "API", components[0].Name)

		settings, err := repos.Workspace.Get(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Statman", settings.Name)

		settings.Name = "Acme"
		settings.Branding = map[string]any{"color": "#000000"}
		require.NoError(t, repos.Workspace.Update(ctx, settings))
		reloaded, err := repos.Workspace.Get(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Acme", reloaded.Name)
		assert.Equal(t, "#000000", reloaded.Branding["color"])
	})
}

func createMonitor(t *testing.T, repos *store.Repositories, name string, failureThreshold, recoveryThreshold int, degradedLatencyMS *int, nextRunAt time.Time, enabled bool) *domain.Monitor {
	t.Helper()
	monitor := &domain.Monitor{
		Name:              name,
		Type:              domain.MonitorTypeHTTP,
		Config:            []byte(`{"url":"https://example.com"}`),
		IntervalSeconds:   60,
		TimeoutMS:         5000,
		FailureThreshold:  failureThreshold,
		RecoveryThreshold: recoveryThreshold,
		DegradedLatencyMS: degradedLatencyMS,
		Enabled:           enabled,
		Tags:              []string{"test"},
		NextRunAt:         nextRunAt,
	}
	require.NoError(t, repos.Monitors.Create(context.Background(), monitor))
	return monitor
}

func newTestRepositories(t *testing.T) (*store.Repositories, *pgxpool.Pool) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("statman"),
		tcpostgres.WithUsername("statman"),
		tcpostgres.WithPassword("statman"),
		tcpostgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = testcontainers.TerminateContainer(container)
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	migrationsDir := filepath.Join(projectRoot(t), "db", "migrations")
	require.NoError(t, migrate.Run(ctx, dsn, migrationsDir, migrate.Up))

	pool, err := db.NewPool(ctx, db.DefaultConfig(dsn))
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return store.NewRepositories(pool), pool
}

func projectRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}
