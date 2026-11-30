package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	LogLevelDebug = "debug"
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"

	LogFormatJSON = "json"
	LogFormatText = "text"

	RoleAllInOne = "all-in-one"
	RoleAPI      = "api"
	RoleWorker   = "worker"
)

const (
	DefaultHTTPAddr                 = ":8080"
	DefaultPublicURL                = "http://localhost:8080"
	DefaultSchedulerTickSeconds     = 5
	DefaultRetentionDays            = 30
	MinSessionSecretLength          = 32
	DefaultLoginRateLimitAttempts   = 5
	DefaultLoginRateLimitWindowSecs = 60
)

const (
	envKey                      = "STATMAN_ENV"
	httpAddrKey                 = "STATMAN_HTTP_ADDR"
	publicURLKey                = "STATMAN_PUBLIC_URL"
	databaseURLKey              = "STATMAN_DATABASE_URL"
	sessionSecretKey            = "STATMAN_SESSION_SECRET"
	cookieSecureKey             = "STATMAN_COOKIE_SECURE"
	logLevelKey                 = "STATMAN_LOG_LEVEL"
	logFormatKey                = "STATMAN_LOG_FORMAT"
	metricsEnabledKey           = "STATMAN_METRICS_ENABLED"
	corsAllowedOriginsKey       = "STATMAN_CORS_ALLOWED_ORIGINS"
	schedulerTickSecondsKey     = "STATMAN_SCHEDULER_TICK_SECONDS"
	retentionDaysKey            = "STATMAN_RETENTION_DAYS"
	ssrfAllowPrivateKey         = "STATMAN_SSRF_ALLOW_PRIVATE"
	autoMigrateKey              = "STATMAN_AUTO_MIGRATE"
	seedAdminEmailKey           = "STATMAN_SEED_ADMIN_EMAIL"
	seedAdminPasswordKey        = "STATMAN_SEED_ADMIN_PASSWORD" // #nosec G101 -- this is an env var name, not a credential.
	roleKey                     = "STATMAN_ROLE"
	loginRateLimitAttemptsKey   = "STATMAN_LOGIN_RATE_LIMIT_ATTEMPTS"
	loginRateLimitWindowSecsKey = "STATMAN_LOGIN_RATE_LIMIT_WINDOW_SECONDS"
)

var ErrInvalid = errors.New("invalid configuration")

type Config struct {
	Env                      string
	HTTPAddr                 string
	PublicURL                string
	DatabaseURL              string
	SessionSecret            string
	CookieSecure             bool
	LogLevel                 string
	LogFormat                string
	MetricsEnabled           bool
	CORSAllowedOrigins       []string
	SchedulerTickSeconds     int
	RetentionDays            int
	SSRFAllowPrivate         bool
	AutoMigrate              bool
	SeedAdminEmail           string
	SeedAdminPassword        string
	Role                     string
	LoginRateLimitAttempts   int
	LoginRateLimitWindowSecs int
}

type LookupFunc func(key string) (string, bool)

func Load() (*Config, error) {
	return LoadFrom(os.LookupEnv)
}

func LoadFrom(lookup LookupFunc) (*Config, error) {
	l := loader{lookup: lookup}
	env := strings.ToLower(l.get(envKey, EnvDevelopment))

	cfg := &Config{
		Env:                env,
		HTTPAddr:           strings.TrimSpace(l.get(httpAddrKey, DefaultHTTPAddr)),
		PublicURL:          strings.TrimSpace(l.get(publicURLKey, DefaultPublicURL)),
		DatabaseURL:        strings.TrimSpace(l.get(databaseURLKey, "")),
		SessionSecret:      l.get(sessionSecretKey, ""),
		LogLevel:           strings.ToLower(l.get(logLevelKey, LogLevelInfo)),
		LogFormat:          strings.ToLower(l.get(logFormatKey, LogFormatJSON)),
		CORSAllowedOrigins: parseList(l.get(corsAllowedOriginsKey, "")),
		SeedAdminEmail:     strings.ToLower(strings.TrimSpace(l.get(seedAdminEmailKey, ""))),
		SeedAdminPassword:  l.get(seedAdminPasswordKey, ""),
		Role:               strings.ToLower(l.get(roleKey, RoleAllInOne)),
	}

	var err error
	if cfg.CookieSecure, err = l.bool(cookieSecureKey, env == EnvProduction); err != nil {
		return nil, err
	}
	if cfg.MetricsEnabled, err = l.bool(metricsEnabledKey, true); err != nil {
		return nil, err
	}
	if cfg.SSRFAllowPrivate, err = l.bool(ssrfAllowPrivateKey, false); err != nil {
		return nil, err
	}
	if cfg.AutoMigrate, err = l.bool(autoMigrateKey, true); err != nil {
		return nil, err
	}
	if cfg.SchedulerTickSeconds, err = l.int(schedulerTickSecondsKey, DefaultSchedulerTickSeconds); err != nil {
		return nil, err
	}
	if cfg.RetentionDays, err = l.int(retentionDaysKey, DefaultRetentionDays); err != nil {
		return nil, err
	}
	if cfg.LoginRateLimitAttempts, err = l.int(loginRateLimitAttemptsKey, DefaultLoginRateLimitAttempts); err != nil {
		return nil, err
	}
	if cfg.LoginRateLimitWindowSecs, err = l.int(loginRateLimitWindowSecsKey, DefaultLoginRateLimitWindowSecs); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) IsProduction() bool {
	return c.Env == EnvProduction
}

func (c *Config) Validate() error {
	switch c.Env {
	case EnvDevelopment, EnvProduction:
	default:
		return fmt.Errorf("%w: STATMAN_ENV must be %q or %q", ErrInvalid, EnvDevelopment, EnvProduction)
	}

	if c.HTTPAddr == "" {
		return fmt.Errorf("%w: STATMAN_HTTP_ADDR is required", ErrInvalid)
	}
	if err := validateAbsoluteURL(c.PublicURL); err != nil {
		return fmt.Errorf("%w: STATMAN_PUBLIC_URL %v", ErrInvalid, err)
	}
	if c.DatabaseURL == "" {
		return fmt.Errorf("%w: STATMAN_DATABASE_URL is required", ErrInvalid)
	}

	if c.IsProduction() && c.SessionSecret == "" {
		return fmt.Errorf("%w: STATMAN_SESSION_SECRET is required in production", ErrInvalid)
	}
	if c.SessionSecret != "" && len(c.SessionSecret) < MinSessionSecretLength {
		return fmt.Errorf("%w: STATMAN_SESSION_SECRET must be at least %d bytes", ErrInvalid, MinSessionSecretLength)
	}

	switch c.LogLevel {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		return fmt.Errorf("%w: STATMAN_LOG_LEVEL must be debug, info, warn or error", ErrInvalid)
	}
	switch c.LogFormat {
	case LogFormatJSON, LogFormatText:
	default:
		return fmt.Errorf("%w: STATMAN_LOG_FORMAT must be json or text", ErrInvalid)
	}

	for _, origin := range c.CORSAllowedOrigins {
		if err := validateAbsoluteURL(origin); err != nil {
			return fmt.Errorf("%w: STATMAN_CORS_ALLOWED_ORIGINS contains an invalid origin: %v", ErrInvalid, err)
		}
	}

	if c.SchedulerTickSeconds <= 0 {
		return fmt.Errorf("%w: STATMAN_SCHEDULER_TICK_SECONDS must be positive", ErrInvalid)
	}
	if c.RetentionDays <= 0 {
		return fmt.Errorf("%w: STATMAN_RETENTION_DAYS must be positive", ErrInvalid)
	}
	if c.LoginRateLimitAttempts <= 0 {
		return fmt.Errorf("%w: STATMAN_LOGIN_RATE_LIMIT_ATTEMPTS must be positive", ErrInvalid)
	}
	if c.LoginRateLimitWindowSecs <= 0 {
		return fmt.Errorf("%w: STATMAN_LOGIN_RATE_LIMIT_WINDOW_SECONDS must be positive", ErrInvalid)
	}

	switch c.Role {
	case RoleAllInOne, RoleAPI, RoleWorker:
	default:
		return fmt.Errorf("%w: STATMAN_ROLE must be all-in-one, api or worker", ErrInvalid)
	}

	if c.SeedAdminPassword != "" {
		if c.IsProduction() {
			return fmt.Errorf("%w: STATMAN_SEED_ADMIN_PASSWORD is not allowed in production", ErrInvalid)
		}
		if c.SeedAdminEmail == "" {
			return fmt.Errorf("%w: STATMAN_SEED_ADMIN_EMAIL is required when STATMAN_SEED_ADMIN_PASSWORD is set", ErrInvalid)
		}
	}
	if c.SeedAdminEmail != "" {
		parsed, err := mail.ParseAddress(c.SeedAdminEmail)
		if err != nil || parsed.Address != c.SeedAdminEmail {
			return fmt.Errorf("%w: STATMAN_SEED_ADMIN_EMAIL is invalid", ErrInvalid)
		}
	}

	return nil
}

func validateAbsoluteURL(raw string) error {
	if raw == "" {
		return errors.New("must not be empty")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("must use http or https")
	}
	if parsed.Host == "" {
		return errors.New("must include a host")
	}
	return nil
}

func parseList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

type loader struct {
	lookup LookupFunc
}

func (l loader) get(key, fallback string) string {
	value, ok := l.lookup(key)
	if !ok {
		return fallback
	}
	return value
}

func (l loader) bool(key string, fallback bool) (bool, error) {
	raw, ok := l.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, fmt.Errorf("%w: %s must be a boolean", ErrInvalid, key)
	}
	return value, nil
}

func (l loader) int(key string, fallback int) (int, error) {
	raw, ok := l.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be an integer", ErrInvalid, key)
	}
	return value, nil
}
