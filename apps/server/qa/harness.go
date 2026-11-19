//go:build integration

package qa

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"golang.org/x/crypto/argon2"

	"statman/apps/server/internal/api"
	"statman/apps/server/internal/auth"
	"statman/apps/server/internal/config"
	"statman/apps/server/internal/domain"
	"statman/apps/server/internal/platform/clock"
	"statman/apps/server/internal/platform/db"
	"statman/apps/server/internal/platform/migrate"
	"statman/apps/server/internal/scheduler"
	"statman/apps/server/internal/statuspage"
	"statman/apps/server/internal/store"
	"statman/pkg/checkers"
)

const (
	defaultPassword = "statman-test-password"
	argonMemory     = 64 * 1024
	argonIterations = 3
	argonParallel   = 2
	argonSaltLength = 16
	argonKeyLength  = 32
)

var userSequence atomic.Uint64

// TestDB owns an isolated PostgreSQL container and its repositories.
//
// Each call starts its own container so tests are independent. This is slower
// than sharing a container per package but avoids cross-test schema pollution
// and keeps failing tests reproducible in isolation.
type TestDB struct {
	Container *tcpostgres.PostgresContainer
	Pool      *pgxpool.Pool
	Repos     *store.Repositories
	DSN       string
}

// TestServer wires the real HTTP router, auth service, scheduler runner and
// status page handler over an isolated database.
type TestServer struct {
	DB         *TestDB
	Config     *config.Config
	Auth       *auth.Service
	Runner     *scheduler.Runner
	Registry   checkers.Registry
	StatusPage http.Handler
	Router     http.Handler
	HTTP       *httptest.Server
	Client     *http.Client
}

// TestUser is a seeded dashboard user.
type TestUser struct {
	User     *domain.User
	Password string
}

// Session is an authenticated browser session.
type Session struct {
	User      *domain.User
	CSRFToken string
}

// MonitorOptions controls CreateMonitor. Zero values fall back to useful
// defaults for a reachable HTTP monitor.
type MonitorOptions struct {
	Type              domain.MonitorType
	Config            json.RawMessage
	IntervalSeconds   int
	TimeoutMS         int
	FailureThreshold  int
	RecoveryThreshold int
	DegradedLatencyMS *int
	Enabled           *bool
	NextRunAt         time.Time
	Tags              []string
}

// Response is a decoded HTTP response from the test server.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// SkipIfDockerUnavailable skips with a clear reason when the environment has no
// usable Docker provider.
func SkipIfDockerUnavailable(t *testing.T) {
	t.Helper()
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TESTCONTAINERS")), "disabled") {
		t.Skip("integration tests skipped: TESTCONTAINERS=disabled")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
}

// NewTestDB starts PostgreSQL 16, applies goose migrations and returns the
// repositories backed by a connection pool.
func NewTestDB(t *testing.T) *TestDB {
	t.Helper()
	SkipIfDockerUnavailable(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("statman"),
		tcpostgres.WithUsername("statman"),
		tcpostgres.WithPassword("statman"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("integration tests skipped: cannot start PostgreSQL container (Docker unavailable?): %v", err)
	}
	t.Cleanup(func() {
		if terminateErr := testcontainers.TerminateContainer(container); terminateErr != nil {
			t.Logf("terminate PostgreSQL container: %v", terminateErr)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	require.NoError(t, migrate.Run(ctx, dsn, migrationsDir(t), migrate.Up))

	pool, err := db.NewPool(ctx, db.DefaultConfig(dsn))
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return &TestDB{Container: container, Pool: pool, Repos: store.NewRepositories(pool), DSN: dsn}
}

// MustMigrate applies all pending migrations.
func (d *TestDB) MustMigrate(t *testing.T) {
	t.Helper()
	require.NoError(t, migrate.Run(context.Background(), d.DSN, migrationsDir(t), migrate.Up))
}

// MigrateDownAll rolls every applied migration back to version zero.
func (d *TestDB) MigrateDownAll(t *testing.T) {
	t.Helper()
	require.NoError(t, migrateDownTo(t, d.DSN, 0))
}

// NewTestServer builds the real components over an isolated database and
// exposes them through an httptest server with a cookie jar.
func NewTestServer(t *testing.T) *TestServer {
	t.Helper()
	database := NewTestDB(t)
	return NewTestServerWithDB(t, database)
}

// NewTestServerWithDB builds the server on top of an existing database.
func NewTestServerWithDB(t *testing.T, database *TestDB) *TestServer {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	systemClock := clock.SystemClock{}
	cfg := testConfig(database.DSN)

	registry := NewRegistry()

	authService := auth.NewService(auth.Deps{
		Users:     database.Repos.Users,
		Sessions:  database.Repos.Sessions,
		APITokens: database.Repos.APITokens,
		Roles:     database.Repos.Roles,
		Audit:     database.Repos.Audit,
		Clock:     systemClock,
	})

	runner := scheduler.NewRunner(scheduler.Deps{
		Monitors: database.Repos.Monitors,
		States:   database.Repos.States,
		Checkers: registry,
		Clock:    systemClock,
	})

	statusPage, err := statuspage.NewHandler(statuspage.Deps{
		StatusPages: database.Repos.StatusPages,
		Workspace:   database.Repos.Workspace,
		Monitors:    database.Repos.Monitors,
		States:      database.Repos.States,
		Results:     database.Repos.Results,
		Clock:       systemClock,
		Logger:      logger,
		CacheTTL:    -1,
	})
	require.NoError(t, err)

	router, err := api.NewRouter(api.Deps{
		Config:      cfg,
		Logger:      logger,
		Clock:       systemClock,
		Auth:        authService,
		Runner:      runner,
		Checkers:    registry,
		Monitors:    database.Repos.Monitors,
		Groups:      database.Repos.Groups,
		Results:     database.Repos.Results,
		States:      database.Repos.States,
		Users:       database.Repos.Users,
		Roles:       database.Repos.Roles,
		APITokens:   database.Repos.APITokens,
		Audit:       database.Repos.Audit,
		StatusPages: database.Repos.StatusPages,
		Workspace:   database.Repos.Workspace,
		StatusPage:  statusPage,
	})
	require.NoError(t, err)

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)

	return &TestServer{
		DB:         database,
		Config:     cfg,
		Auth:       authService,
		Runner:     runner,
		Registry:   registry,
		StatusPage: statusPage,
		Router:     router,
		HTTP:       server,
		Client:     &http.Client{Jar: jar, Timeout: 15 * time.Second},
	}
}

// NewRegistry creates a checker registry with the built-in checkers. Private
// targets are allowed so tests can point monitors at local fixture servers.
func NewRegistry() checkers.Registry {
	return builtInRegistry(true)
}

// NewDefaultRegistry creates the production checker registry, including the
// SSRF-safe default that blocks private network targets.
func NewDefaultRegistry() checkers.Registry {
	return builtInRegistry(false)
}

func builtInRegistry(allowPrivate bool) checkers.Registry {
	registry := checkers.NewRegistry()
	var guard *checkers.Guard
	if allowPrivate {
		guard = checkers.NewGuard(true)
	}
	for _, checker := range []checkers.Checker{
		checkers.NewHTTPChecker(guard),
		checkers.NewTCPChecker(guard),
		checkers.NewICMPChecker(),
	} {
		if err := registry.Register(checker); err != nil {
			panic(fmt.Sprintf("register checker %s: %v", checker.Type(), err))
		}
	}
	return registry
}

// CreateUser inserts an active user with the given built-in role name.
func (s *TestServer) CreateUser(t *testing.T, roleName string) *TestUser {
	t.Helper()
	role, err := s.DB.Repos.Roles.GetByName(context.Background(), roleName)
	require.NoError(t, err)

	email := fmt.Sprintf("qa-%s-%d-%s@example.com", roleName, userSequence.Add(1), uuid.NewString()[:8])
	hash, err := hashPassword(defaultPassword)
	require.NoError(t, err)

	user := &domain.User{
		Email:        email,
		PasswordHash: hash,
		Name:         strings.ToUpper(roleName[:1]) + roleName[1:] + " QA",
		RoleID:       role.ID,
		IsActive:     true,
	}
	require.NoError(t, s.DB.Repos.Users.Create(context.Background(), user))
	return &TestUser{User: user, Password: defaultPassword}
}

// Login authenticates through the HTTP API and returns the CSRF token.
func (s *TestServer) Login(t *testing.T, email, password string) *Session {
	t.Helper()
	response := s.Request(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, "")
	require.Equal(t, http.StatusOK, response.Status, "login response: %s", string(response.Body))

	var payload struct {
		User      domain.User `json:"user"`
		CSRFToken string      `json:"csrf_token"`
	}
	require.NoError(t, json.Unmarshal(response.Body, &payload))
	require.NotEmpty(t, payload.CSRFToken)
	return &Session{User: &payload.User, CSRFToken: payload.CSRFToken}
}

// Request performs an HTTP request against the test server. A JSON body is
// marshalled when provided; csrf is sent as X-CSRF-Token when non-empty.
func (s *TestServer) Request(t *testing.T, method, path string, body any, csrf string) *Response {
	t.Helper()
	return s.RequestWithHeaders(t, method, path, body, map[string]string{"X-CSRF-Token": csrf})
}

// RequestWithHeaders performs an HTTP request with arbitrary headers. Empty
// header values are ignored.
func (s *TestServer) RequestWithHeaders(t *testing.T, method, path string, body any, headers map[string]string) *Response {
	t.Helper()

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, s.HTTP.URL+path, reader)
	require.NoError(t, err)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		if value != "" {
			request.Header.Set(key, value)
		}
	}

	response, err := s.Client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return &Response{Status: response.StatusCode, Header: response.Header.Clone(), Body: payload}
}

// CreateMonitor inserts a monitor directly through the repository.
func (s *TestServer) CreateMonitor(t *testing.T, name string, options MonitorOptions) *domain.Monitor {
	t.Helper()
	monitorType := options.Type
	if monitorType == "" {
		monitorType = domain.MonitorTypeHTTP
	}
	monitorConfig := options.Config
	if len(monitorConfig) == 0 {
		monitorConfig = json.RawMessage(`{"url":"https://example.com"}`)
	}
	interval := options.IntervalSeconds
	if interval == 0 {
		interval = 60
	}
	timeout := options.TimeoutMS
	if timeout == 0 {
		timeout = 5000
	}
	failure := options.FailureThreshold
	if failure == 0 {
		failure = 1
	}
	recovery := options.RecoveryThreshold
	if recovery == 0 {
		recovery = 1
	}
	enabled := true
	if options.Enabled != nil {
		enabled = *options.Enabled
	}
	nextRun := options.NextRunAt
	if nextRun.IsZero() {
		nextRun = time.Now().UTC().Add(time.Minute)
	}

	monitor := &domain.Monitor{
		Name:              name,
		Type:              monitorType,
		Config:            append(json.RawMessage(nil), monitorConfig...),
		IntervalSeconds:   interval,
		TimeoutMS:         timeout,
		FailureThreshold:  failure,
		RecoveryThreshold: recovery,
		DegradedLatencyMS: options.DegradedLatencyMS,
		Enabled:           enabled,
		Tags:              options.Tags,
		NextRunAt:         nextRun,
	}
	require.NoError(t, s.DB.Repos.Monitors.Create(context.Background(), monitor))
	return monitor
}

// WaitForCheck blocks until the monitor has at least one persisted result.
func (s *TestServer) WaitForCheck(t *testing.T, monitorID uuid.UUID) domain.CheckResult {
	t.Helper()
	var latest domain.CheckResult
	require.Eventually(t, func() bool {
		results, _, err := s.DB.Repos.Results.ListByMonitor(
			context.Background(), monitorID, time.Unix(0, 0), time.Now().UTC().Add(time.Hour), 10, "",
		)
		if err != nil || len(results) == 0 {
			return false
		}
		latest = results[0]
		return true
	}, 10*time.Second, 100*time.Millisecond, "monitor %s did not persist a result", monitorID)
	return latest
}

func testConfig(dsn string) *config.Config {
	return &config.Config{
		Env:                  config.EnvDevelopment,
		HTTPAddr:             "127.0.0.1:0",
		PublicURL:            "http://127.0.0.1:8080",
		DatabaseURL:          dsn,
		SessionSecret:        strings.Repeat("s", config.MinSessionSecretLength),
		CookieSecure:         false,
		LogLevel:             config.LogLevelError,
		LogFormat:            config.LogFormatText,
		MetricsEnabled:       false,
		SchedulerTickSeconds: config.DefaultSchedulerTickSeconds,
		RetentionDays:        config.DefaultRetentionDays,
		AutoMigrate:          false,
		Role:                 config.RoleAllInOne,
	}
}

func migrationsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations")
}

func migrateDownTo(t *testing.T, dsn string, version int64) error {
	t.Helper()
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return goose.DownToContext(ctx, pool, migrationsDir(t), version)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallel, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonIterations, argonParallel,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}
