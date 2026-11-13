package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
	"statman/apps/server/internal/platform/db"
	"statman/apps/server/internal/platform/httpserver"
	"statman/apps/server/internal/platform/logger"
	"statman/apps/server/internal/platform/metrics"
	"statman/apps/server/internal/platform/migrate"
)

const (
	startupPingTimeout   = 2 * time.Second
	readinessPingTimeout = 2 * time.Second
	migrationTimeout     = 30 * time.Second
)

type App struct {
	cfg     *config.Config
	logger  *slog.Logger
	clock   domain.Clock
	metrics *metrics.Metrics
	pool    *pgxpool.Pool
	router  chi.Router
	server  *httpserver.Server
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
	a.buildAuth()
	a.buildScheduler()
	a.buildAPI()
	a.buildRouter()
	a.buildServer()
	return a, nil
}

func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- a.server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.server.ShutdownTimeout())
	defer cancel()
	if err := a.Shutdown(shutdownCtx); err != nil {
		return err
	}

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	default:
	}
	return nil
}

func (a *App) Shutdown(ctx context.Context) error {
	var errs []error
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

func (a *App) buildStores() {}

func (a *App) buildAuth() {}

func (a *App) buildScheduler() {}

func (a *App) buildAPI() {}

func (a *App) buildRouter() {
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
