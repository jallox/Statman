package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"statman/apps/server/internal/api"
	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
	"statman/apps/server/internal/platform/db"
	"statman/apps/server/internal/platform/httpserver"
	"statman/apps/server/internal/platform/logger"
	"statman/apps/server/internal/platform/metrics"
	"statman/apps/server/internal/platform/migrate"
	"statman/apps/server/internal/retention"
	"statman/apps/server/internal/scheduler"
	"statman/apps/server/internal/store"
	"statman/pkg/checkers"
)

const (
	startupPingTimeout   = 2 * time.Second
	readinessPingTimeout = 2 * time.Second
	migrationTimeout     = 30 * time.Second
	shutdownTimeout      = 30 * time.Second
)

type App struct {
	cfg          *config.Config
	logger       *slog.Logger
	clock        domain.Clock
	metrics      *metrics.Metrics
	pool         *pgxpool.Pool
	repos        *store.Repositories
	checkers     checkers.Registry
	auth         *auth.Service
	runner       *scheduler.Runner
	sched        *scheduler.Scheduler
	retentionJob *retention.Job
	router       http.Handler
	server       *httpserver.Server
}

func New(ctx context.Context, cfg *config.Config) (*App, error) {
	a := &App{
		cfg:     cfg,
		logger:  logger.New(logger.Options{Level: cfg.LogLevel, Format: cfg.LogFormat}),
		clock:   clock.SystemClock{},
		metrics: metrics.New(),
	}

	if err := a.buildDatabase(ctx); err != nil {
		return nil, err
	}
	if err := a.buildMigrations(ctx); err != nil {
		a.pool.Close()
		return nil, err
	}
	a.buildStores()
	a.buildCheckers()
	if err := a.buildAuth(ctx); err != nil {
		a.pool.Close()
		return nil, err
	}
	a.buildRunner()
	if err := a.buildScheduler(ctx); err != nil {
		a.pool.Close()
		return nil, err
	}
	if err := a.buildAPI(); err != nil {
		a.pool.Close()
		return nil, err
	}
	a.buildRouter()
	a.buildServer()
	return a, nil
}

func (a *App) Run(ctx context.Context) error {
	if a.sched != nil {
		if err := a.sched.Start(ctx); err != nil {
			return fmt.Errorf("start scheduler: %w", err)
		}
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- a.server.ListenAndServe()
	}()

	var runErr error
	select {
	case runErr = <-errCh:
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := a.Shutdown(shutdownCtx)

	if runErr != nil && !errors.Is(runErr, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", runErr)
	}
	return shutdownErr
}

func (a *App) Shutdown(ctx context.Context) error {
	var errs []error
	if a.sched != nil {
		if err := a.sched.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("stop scheduler: %w", err))
		}
	}
	if a.server != nil {
		if err := a.server.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown http server: %w", err))
		}
	}
	if a.pool != nil {
		a.pool.Close()
	}
	return errors.Join(errs...)
}

func (a *App) Clock() domain.Clock {
	return a.clock
}

func (a *App) buildDatabase(ctx context.Context) error {
	pool, err := db.NewPool(ctx, db.DefaultConfig(a.cfg.DatabaseURL))
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	a.pool = pool

	pingCtx, cancel := context.WithTimeout(ctx, startupPingTimeout)
	defer cancel()
	if err := a.pool.Ping(pingCtx); err != nil {
		a.logger.Warn("database is not reachable at startup", slog.String("error", err.Error()))
	}
	return nil
}

func (a *App) buildMigrations(ctx context.Context) error {
	if !a.cfg.AutoMigrate {
		return nil
	}
	migrationCtx, cancel := context.WithTimeout(ctx, migrationTimeout)
	defer cancel()
	if err := migrate.Run(migrationCtx, a.cfg.DatabaseURL, migrate.DefaultDir, migrate.Up); err != nil {
		return fmt.Errorf("run database migrations: %w", err)
	}
	return nil
}

func (a *App) buildStores() {
	a.repos = store.NewRepositories(a.pool)
}

func (a *App) buildCheckers() {
	a.checkers = checkers.NewRegistryWithGuard(a.cfg.SSRFAllowPrivate)
}

func (a *App) buildAuth(ctx context.Context) error {
	a.auth = auth.NewService(auth.Deps{
		Users: a.repos.Users, Sessions: a.repos.Sessions, APITokens: a.repos.APITokens,
		Roles: a.repos.Roles, Audit: a.repos.Audit, Clock: a.clock,
		LoginRateLimitAttempts: a.cfg.LoginRateLimitAttempts,
		LoginRateLimitWindow:   time.Duration(a.cfg.LoginRateLimitWindowSecs) * time.Second,
	})
	if a.cfg.SeedAdminEmail == "" || a.cfg.SeedAdminPassword == "" {
		return nil
	}
	if err := a.auth.BootstrapAdmin(ctx, a.cfg.SeedAdminEmail, a.cfg.SeedAdminPassword); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	return nil
}

func (a *App) buildRunner() {
	a.runner = scheduler.NewRunner(scheduler.Deps{
		Monitors: a.repos.Monitors,
		States:   a.repos.States,
		Checkers: a.checkers,
		Clock:    a.clock,
		Metrics:  a.metrics,
		Logger:   a.logger,
	})
}

func (a *App) buildScheduler(ctx context.Context) error {
	if !a.runsScheduler() {
		return nil
	}

	if err := a.migrateRiver(ctx); err != nil {
		if a.cfg.AutoMigrate {
			return fmt.Errorf("run River migrations: %w", err)
		}
		a.logger.Warn("River is unavailable; scheduler disabled", slog.String("error", err.Error()))
		return nil
	}

	job, err := retention.New(retention.Deps{
		Results:       a.repos.Results,
		Sessions:      a.repos.Sessions,
		Clock:         a.clock,
		RetentionDays: a.cfg.RetentionDays,
		Logger:        a.logger,
	})
	if err != nil {
		return fmt.Errorf("create retention job: %w", err)
	}
	a.retentionJob = job

	sched, err := scheduler.New(scheduler.Deps{
		Monitors:          a.repos.Monitors,
		States:            a.repos.States,
		Checkers:          a.checkers,
		Clock:             a.clock,
		Metrics:           a.metrics,
		Pool:              a.pool,
		TickInterval:      time.Duration(a.cfg.SchedulerTickSeconds) * time.Second,
		Logger:            a.logger,
		ExtraWorkers:      []scheduler.WorkerRegistrar{a.retentionWorker},
		ExtraPeriodicJobs: []*river.PeriodicJob{job.PeriodicJob()},
	})
	if err != nil {
		return fmt.Errorf("create scheduler: %w", err)
	}
	a.sched = sched
	return nil
}

func (a *App) retentionWorker(workers *river.Workers) error {
	if a.retentionJob == nil {
		return nil
	}
	return river.AddWorkerSafely(workers, a.retentionJob.Worker())
}

func (a *App) migrateRiver(ctx context.Context) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(a.pool), nil)
	if err != nil {
		return err
	}
	migrationCtx, cancel := context.WithTimeout(ctx, migrationTimeout)
	defer cancel()
	if _, err := migrator.Migrate(migrationCtx, rivermigrate.DirectionUp, nil); err != nil {
		return err
	}
	return nil
}

func (a *App) buildAPI() error {
	if !a.runsAPI() {
		return nil
	}

	var metricsHandler http.Handler
	if a.cfg.MetricsEnabled {
		metricsHandler = a.metrics.Handler()
	}

	router, err := api.NewRouter(api.Deps{
		Config:      a.cfg,
		Logger:      a.logger,
		Clock:       a.clock,
		Auth:        a.auth,
		Runner:      a.runner,
		Checkers:    a.checkers,
		Monitors:    a.repos.Monitors,
		Groups:      a.repos.Groups,
		Results:     a.repos.Results,
		States:      a.repos.States,
		Users:       a.repos.Users,
		Roles:       a.repos.Roles,
		APITokens:   a.repos.APITokens,
		Audit:       a.repos.Audit,
		StatusPages: a.repos.StatusPages,
		Workspace:   a.repos.Workspace,
		Health:      http.HandlerFunc(a.handleHealthz),
		Ready:       http.HandlerFunc(a.handleReadyz),
		Metrics:     metricsHandler,
	})
	if err != nil {
		return fmt.Errorf("create API router: %w", err)
	}
	a.router = router
	return nil
}

func (a *App) buildRouter() {
	if a.router != nil {
		return
	}

	router := httpserver.NewRouter(a.logger)
	router.Get("/healthz", a.handleHealthz)
	router.Get("/readyz", a.handleReadyz)
	if a.cfg.MetricsEnabled {
		router.Method(http.MethodGet, "/metrics", a.metrics.Handler())
	}
	a.router = router
}

func (a *App) buildServer() {
	a.server = httpserver.NewServer(httpserver.DefaultConfig(a.cfg.HTTPAddr), a.router)
}

func (a *App) runsAPI() bool {
	return a.cfg.Role != config.RoleWorker
}

func (a *App) runsScheduler() bool {
	return a.cfg.Role != config.RoleAPI
}

func (a *App) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if a.pool == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}

	pingCtx, cancel := context.WithTimeout(r.Context(), readinessPingTimeout)
	defer cancel()
	if err := a.pool.Ping(pingCtx); err != nil {
		a.logger.Warn("readiness check failed", slog.String("error", err.Error()))
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
