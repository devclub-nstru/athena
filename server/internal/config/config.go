package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	Env         string
	FrontendURL string
	HTTP        HTTPConfig
	Database    DatabaseConfig
	Kael        KaelConfig
	Auth        AuthConfig
	RateLimit   RateLimitConfig
	Docker      DockerConfig
	Secrets     SecretsConfig
}

// DockerConfig holds Docker Engine runtime and scheduler settings.
type DockerConfig struct {
	Host              string
	Network           string
	ReconcileInterval time.Duration
}

// SecretsConfig holds the path to Athena's dedicated env-var encryption key PEM.
type SecretsConfig struct {
	KeyPath string
}

// RateLimitConfig holds in-memory token bucket rate limit settings.
type RateLimitConfig struct {
	UnauthRPS        float64
	UnauthBurst      int
	UnauthMaxBuckets int
	AuthRPS          float64
	AuthBurst        int
	AuthMaxBuckets   int
	IdleTTL          time.Duration
	CleanupInterval  time.Duration
}

// KaelConfig holds OpenID Connect settings for the Kael auth provider.
// Values other than Issuer are optional so Athena can boot before Kael is deployed.
type KaelConfig struct {
	Issuer                string
	ClientID              string
	ClientSecret          string
	RedirectURI           string
	PostLogoutRedirectURI string
}

// AuthMode describes which authentication mechanisms are active.
type AuthMode string

const (
	// AuthModeDisabled refuses all auth and API requests because no signing
	// private key path is configured.
	AuthModeDisabled AuthMode = "disabled"
	// AuthModeKeyOnly allows login via signed backup PEM keys only.
	AuthModeKeyOnly AuthMode = "key_only"
	// AuthModeBoth allows login via both backup PEM keys and Kael OIDC.
	AuthModeBoth AuthMode = "both"
)

// AuthConfig holds local backup authentication settings.
type AuthConfig struct {
	PrivateKeyPath          string
	PreviousPublicKeyPaths  []string
}

// IsConfigured reports whether all required Kael OIDC settings are present.
func (c KaelConfig) IsConfigured() bool {
	return c.Issuer != "" &&
		c.ClientID != "" &&
		c.ClientSecret != "" &&
		c.RedirectURI != ""
}

// HasPrivateKey reports whether a backup signing private key path is configured.
func (c AuthConfig) HasPrivateKey() bool {
	return c.PrivateKeyPath != ""
}

// AuthMode returns the effective authentication mode derived from env vars:
// - no AUTH_PRIVATE_KEY_PATH -> disabled (refuse everything)
// - AUTH_PRIVATE_KEY_PATH only -> key_only
// - AUTH_PRIVATE_KEY_PATH + full Kael config -> both
func (c *Config) AuthMode() AuthMode {
	if c == nil || !c.Auth.HasPrivateKey() {
		return AuthModeDisabled
	}
	if c.Kael.IsConfigured() {
		return AuthModeBoth
	}
	return AuthModeKeyOnly
}

// AllowsBackupKeyAuth reports whether backup PEM key login is enabled.
func (c *Config) AllowsBackupKeyAuth() bool {
	mode := c.AuthMode()
	return mode == AuthModeKeyOnly || mode == AuthModeBoth
}

// AllowsKaelAuth reports whether Kael OIDC login is enabled.
func (c *Config) AllowsKaelAuth() bool {
	return c.AuthMode() == AuthModeBoth
}

// HTTPConfig holds HTTP server and timeout settings.
type HTTPConfig struct {
	Port            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
}

// DatabaseConfig holds PostgreSQL connection and pool settings.
type DatabaseConfig struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	ConnectTimeout  time.Duration
}

// Addr returns the listen address formatted for net/http.Server.
func (c HTTPConfig) Addr() string {
	return ":" + c.Port
}

// Load reads variables from .env (if present) and the process environment.
func Load() (*Config, error) {
	// Ignore errors when .env is absent so production environments using
	// real environment variables work without a file on disk.
	_ = godotenv.Load()

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	readTimeout, err := getDurationEnv("HTTP_READ_TIMEOUT", 15*time.Second)
	if err != nil {
		return nil, err
	}
	writeTimeout, err := getDurationEnv("HTTP_WRITE_TIMEOUT", 15*time.Second)
	if err != nil {
		return nil, err
	}
	idleTimeout, err := getDurationEnv("HTTP_IDLE_TIMEOUT", 60*time.Second)
	if err != nil {
		return nil, err
	}
	requestTimeout, err := getDurationEnv("REQUEST_TIMEOUT", 30*time.Second)
	if err != nil {
		return nil, err
	}
	shutdownTimeout, err := getDurationEnv("HTTP_SHUTDOWN_TIMEOUT", 15*time.Second)
	if err != nil {
		return nil, err
	}

	maxConns, err := getInt32Env("DB_MAX_CONNS", 25)
	if err != nil {
		return nil, err
	}
	minConns, err := getInt32Env("DB_MIN_CONNS", 5)
	if err != nil {
		return nil, err
	}
	if maxConns < minConns {
		return nil, fmt.Errorf("DB_MAX_CONNS (%d) must be >= DB_MIN_CONNS (%d)", maxConns, minConns)
	}

	maxConnLifetime, err := getDurationEnv("DB_MAX_CONN_LIFETIME", time.Hour)
	if err != nil {
		return nil, err
	}
	maxConnIdleTime, err := getDurationEnv("DB_MAX_CONN_IDLE_TIME", 30*time.Minute)
	if err != nil {
		return nil, err
	}
	connectTimeout, err := getDurationEnv("DB_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}

	unauthRPS, err := getInt32Env("RATE_LIMIT_UNAUTH_RPS", 500)
	if err != nil {
		return nil, err
	}
	unauthBurst, err := getInt32Env("RATE_LIMIT_UNAUTH_BURST", unauthRPS)
	if err != nil {
		return nil, err
	}
	unauthMaxBuckets, err := getInt32Env("RATE_LIMIT_UNAUTH_MAX_BUCKETS", 50000)
	if err != nil {
		return nil, err
	}
	authRPS, err := getInt32Env("RATE_LIMIT_AUTH_RPS", 100)
	if err != nil {
		return nil, err
	}
	authBurst, err := getInt32Env("RATE_LIMIT_AUTH_BURST", authRPS)
	if err != nil {
		return nil, err
	}
	authMaxBuckets, err := getInt32Env("RATE_LIMIT_AUTH_MAX_BUCKETS", 50000)
	if err != nil {
		return nil, err
	}
	rlIdleTTL, err := getDurationEnv("RATE_LIMIT_IDLE_TTL", 5*time.Minute)
	if err != nil {
		return nil, err
	}
	rlCleanupInterval, err := getDurationEnv("RATE_LIMIT_CLEANUP_INTERVAL", time.Minute)
	if err != nil {
		return nil, err
	}
	reconcileInterval, err := getDurationEnv("RECONCILE_INTERVAL", 10*time.Second)
	if err != nil {
		return nil, err
	}

	port := getEnv("PORT", "8080")
	if _, err := strconv.Atoi(port); err != nil {
		return nil, fmt.Errorf("invalid PORT %q: %w", port, err)
	}

	return &Config{
		Env:         getEnv("APP_ENV", "development"),
		FrontendURL: strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/"),
		HTTP: HTTPConfig{
			Port:            port,
			ReadTimeout:     readTimeout,
			WriteTimeout:    writeTimeout,
			IdleTimeout:     idleTimeout,
			RequestTimeout:  requestTimeout,
			ShutdownTimeout: shutdownTimeout,
		},
		Database: DatabaseConfig{
			URL:             databaseURL,
			MaxConns:        maxConns,
			MinConns:        minConns,
			MaxConnLifetime: maxConnLifetime,
			MaxConnIdleTime: maxConnIdleTime,
			ConnectTimeout:  connectTimeout,
		},
		Kael: KaelConfig{
			Issuer:                getEnv("KAEL_ISSUER", "https://api.kael.devclubxnst.com"),
			ClientID:              strings.TrimSpace(os.Getenv("KAEL_CLIENT_ID")),
			ClientSecret:          strings.TrimSpace(os.Getenv("KAEL_CLIENT_SECRET")),
			RedirectURI:           strings.TrimSpace(os.Getenv("KAEL_REDIRECT_URI")),
			PostLogoutRedirectURI: strings.TrimSpace(os.Getenv("KAEL_POST_LOGOUT_REDIRECT_URI")),
		},
		Auth: AuthConfig{
			PrivateKeyPath:         strings.TrimSpace(os.Getenv("AUTH_PRIVATE_KEY_PATH")),
			PreviousPublicKeyPaths: getCSVEnv("AUTH_PREVIOUS_PUBLIC_KEY_PATHS"),
		},
		RateLimit: RateLimitConfig{
			UnauthRPS:        float64(unauthRPS),
			UnauthBurst:      int(unauthBurst),
			UnauthMaxBuckets: int(unauthMaxBuckets),
			AuthRPS:          float64(authRPS),
			AuthBurst:        int(authBurst),
			AuthMaxBuckets:   int(authMaxBuckets),
			IdleTTL:          rlIdleTTL,
			CleanupInterval:  rlCleanupInterval,
		},
		Docker: DockerConfig{
			Host:              strings.TrimSpace(os.Getenv("DOCKER_HOST")),
			Network:           getEnv("DOCKER_NETWORK", "athena-net"),
			ReconcileInterval: reconcileInterval,
		},
		Secrets: SecretsConfig{
			KeyPath: strings.TrimSpace(os.Getenv("ATHENA_SECRETS_KEY_PATH")),
		},
	}, nil
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getCSVEnv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func getInt32Env(key string, fallback int32) (int32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return int32(parsed), nil
}

func getDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return parsed, nil
}
