// Package config loads and validates typed API runtime configuration from environment variables.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultEnv                 = "development"
	defaultHTTPAddr            = ":8080"
	defaultHTTPReadTimeout     = 5 * time.Second
	defaultHTTPWriteTimeout    = 10 * time.Second
	defaultHTTPIdleTimeout     = 60 * time.Second
	defaultHTTPShutdownTimeout = 10 * time.Second
	defaultLogLevel            = slog.LevelInfo

	defaultDBPoolMaxConns        int32 = 10
	defaultDBPoolMinConns        int32 = 2
	defaultDBPoolMaxConnLifetime       = time.Hour
	defaultDBPoolMaxConnIdleTime       = 30 * time.Minute
	defaultDBHealthCheckPeriod         = time.Minute

	defaultSessionCookieName     = "arbah_session"
	defaultSessionTTL            = 24 * time.Hour
	defaultSessionActivityWindow = 5 * time.Minute
	defaultCSRFCookieName        = "arbah_csrf"
	defaultAuthRateLimitPerMin   = 10
	defaultAuthRateLimitBurst    = 5
	defaultArgon2MaxConcurrent   = 3
	minCSRFSecretLen             = 32

	defaultDomainVerificationTTL          = 24 * time.Hour
	defaultPublicResolutionCacheTTL       = time.Minute
	defaultDomainVerifyRateLimitPerMinute = 10
	defaultDomainVerifyRateLimitBurst     = 5

	defaultS3Provider          = "minio"
	defaultS3Region            = "us-east-1"
	defaultS3PresignTTL        = 5 * time.Minute
	defaultMediaMaxFileBytes   = int64(10 * 1024 * 1024)
	defaultMediaOptEnabled     = true
	defaultMediaOptWebPQuality = 82
	defaultMediaOptMaxConc     = 2

	defaultCartCookieName       = "arbah_cart"
	defaultCartTTL              = 168 * time.Hour // 7 days
	defaultCartCleanupRetention = time.Duration(0)

	defaultOrdersLookupRateLimitPerMinute = 20
	defaultOrdersLookupRateLimitBurst     = 10

	defaultRedisEnabled      = false
	defaultRedisKeyPrefix    = "arbah"
	defaultRedisDialTimeout  = 2 * time.Second
	defaultRedisReadTimeout  = 500 * time.Millisecond
	defaultRedisWriteTimeout = 500 * time.Millisecond
	defaultRedisPoolSize     = 16
	defaultRedisMinIdleConns = 2

	defaultCacheTTLTheme         = 5 * time.Minute
	defaultCacheTTLCategories    = 3 * time.Minute
	defaultCacheTTLProductDetail = 60 * time.Second
	defaultCacheTTLProductList   = 30 * time.Second

	defaultWorkerConcurrency     = 2
	defaultWorkerPollInterval    = 500 * time.Millisecond
	defaultWorkerLeaseDuration   = 2 * time.Minute
	defaultWorkerRecoveryPeriod  = 30 * time.Second
	defaultWorkerShutdownTimeout = 15 * time.Second
	defaultWorkerMaxAttempts     = 5
	defaultWorkerMetricsAddr     = ""

	defaultMailProvider    = "disabled"
	defaultMailFromAddress = "no-reply@arbah.local"
	defaultMailFromName    = "Arbah"
	defaultMailBaseURL     = "http://localhost:5173"
	defaultSMTPPort        = 587
	defaultSMTPTLSMode     = "starttls"
	defaultSMTPTimeout     = 10 * time.Second
)

var defaultCORSAllowedOrigins = []string{
	"http://localhost:4321",
	"http://localhost:4322",
	"http://localhost:5173",
}

// LookupFunc resolves an environment variable by name, matching os.LookupEnv.
type LookupFunc func(string) (string, bool)

// DatabaseConfig holds validated PostgreSQL connection and pool settings.
type DatabaseConfig struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
}

// AuthConfig holds cookie, session, CSRF, and auth rate-limit settings.
type AuthConfig struct {
	SessionCookieName     string
	SessionCookieSecure   bool
	SessionTTL            time.Duration
	SessionActivityWindow time.Duration
	CSRFCookieName        string
	CSRFSecret            string
	RateLimitPerMinute    int
	RateLimitBurst        int
	Argon2MaxConcurrent   int
}

// CORSConfig holds explicit cross-origin allowlist configuration.
type CORSConfig struct {
	AllowedOrigins []string
}

// DomainConfig holds custom domain verification and public storefront resolution settings.
type DomainConfig struct {
	VerificationTTL          time.Duration
	PublicResolutionCacheTTL time.Duration
	VerifyRateLimitPerMinute int
	VerifyRateLimitBurst     int
	PlatformBaseDomain       string
}

// StorageConfig holds provider-independent S3-compatible object storage configuration.
type StorageConfig struct {
	Provider                  string
	Endpoint                  string
	PresignEndpoint           string
	PublicBaseURL             string
	MediaPublicBaseURL        string
	Bucket                    string
	Region                    string
	AccessKeyID               string
	SecretAccessKey           string
	UsePathStyle              bool
	PresignTTL                time.Duration
	MaxFileSizeBytes          int64
	OptimizationEnabled       bool
	OptimizationWebPQuality   int
	OptimizationMaxConcurrent int
}

// IsConfigured reports whether an object-storage endpoint, bucket, and credentials are configured.
func (s StorageConfig) IsConfigured() bool {
	return s.Endpoint != "" && s.Bucket != "" && s.AccessKeyID != "" && s.SecretAccessKey != ""
}

// CartConfig holds guest shopping cart cookie and expiration settings.
type CartConfig struct {
	CookieName       string
	CookieSecure     bool
	TTL              time.Duration
	CleanupRetention time.Duration
}

// OrderConfig holds rate-limiting settings for public guest order access and lookup endpoints.
type OrderConfig struct {
	LookupRateLimitPerMinute int
	LookupRateLimitBurst     int
}

// RedisConfig holds connection, pool, and timeout settings for the disposable Redis cache.
type RedisConfig struct {
	Enabled      bool
	URL          string
	KeyPrefix    string
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
	MinIdleConns int
}

// CacheConfig holds TTL settings for public storefront cache namespaces.
type CacheConfig struct {
	ThemeTTL         time.Duration
	CategoriesTTL    time.Duration
	ProductDetailTTL time.Duration
	ProductListTTL   time.Duration
}

// WorkerConfig holds settings for the durable PostgreSQL background job worker.
type WorkerConfig struct {
	Concurrency     int
	PollInterval    time.Duration
	LeaseDuration   time.Duration
	RecoveryPeriod  time.Duration
	ShutdownTimeout time.Duration
	MaxAttempts     int
	MetricsAddr     string
}

// MailConfig holds transactional email delivery settings (SMTP relay or disabled in dev/test).
type MailConfig struct {
	Provider    string
	FromAddress string
	FromName    string
	BaseURL     string
	SMTPHost    string
	SMTPPort    int
	SMTPUser    string
	SMTPPass    string
	SMTPTLSMode string
	SMTPTimeout time.Duration
}

// DeliveryConfig holds external encryption key configuration for merchant carrier credentials.
type DeliveryConfig struct {
	CredentialsKey   string
	CredentialsKeyID string
	// Optional comma-separated "keyID:base64Key" pairs for zero-downtime decryption during rotation.
	LegacyKeys map[string]string
}

// Config holds validated runtime settings for the API server.
type Config struct {
	Env                 string
	HTTPAddr            string
	MetricsAddr         string
	HTTPReadTimeout     time.Duration
	HTTPWriteTimeout    time.Duration
	HTTPIdleTimeout     time.Duration
	HTTPShutdownTimeout time.Duration
	LogLevel            slog.Level
	TrustedProxies      []string
	Database            DatabaseConfig
	Auth                AuthConfig
	CORS                CORSConfig
	Domains             DomainConfig
	Storage             StorageConfig
	Cart                CartConfig
	Orders              OrderConfig
	Redis               RedisConfig
	Cache               CacheConfig
	Worker              WorkerConfig
	Delivery            DeliveryConfig
	Mail                MailConfig
}

// LoadOptions controls service-specific validation rules when loading configuration.
type LoadOptions struct {
	RequireMail bool
	RequireCSRF bool
}

// DefaultLoadOptions returns strict validation options for the HTTP API server.
func DefaultLoadOptions() LoadOptions {
	return LoadOptions{
		RequireMail: true,
		RequireCSRF: true,
	}
}

// WorkerLoadOptions returns validation options for the background worker, which never
// serves HTTP CSRF cookies or sends transactional email.
func WorkerLoadOptions() LoadOptions {
	return LoadOptions{
		RequireMail: false,
		RequireCSRF: false,
	}
}

// Load reads and validates configuration from process environment variables for the API server.
func Load() (Config, error) {
	return LoadFromLookupWithOptions(os.LookupEnv, DefaultLoadOptions())
}

// LoadWorker reads and validates configuration from process environment variables for the worker.
func LoadWorker() (Config, error) {
	return LoadFromLookupWithOptions(os.LookupEnv, WorkerLoadOptions())
}

func parseDeliveryLegacyKeys(raw string) (map[string]string, error) {
	out := make(map[string]string)
	for _, entry := range strings.Split(raw, ",") {
		part := strings.TrimSpace(entry)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" || strings.TrimSpace(kv[1]) == "" {
			return nil, errors.New("DELIVERY_CREDENTIALS_LEGACY_KEYS entries must be keyID:base64Key")
		}
		out[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
	}
	return out, nil
}

// LoadFromLookup reads and validates configuration using the provided lookup function
// with strict API server validation rules.
func LoadFromLookup(lookup LookupFunc) (Config, error) {
	return LoadFromLookupWithOptions(lookup, DefaultLoadOptions())
}

// LoadFromLookupWithOptions reads and validates configuration using the provided lookup function
// and service-specific validation options.
func LoadFromLookupWithOptions(lookup LookupFunc, opts LoadOptions) (Config, error) {
	if lookup == nil {
		return Config{}, errors.New("config lookup function is required")
	}

	cfg := Config{
		Env:                 defaultEnv,
		HTTPAddr:            defaultHTTPAddr,
		HTTPReadTimeout:     defaultHTTPReadTimeout,
		HTTPWriteTimeout:    defaultHTTPWriteTimeout,
		HTTPIdleTimeout:     defaultHTTPIdleTimeout,
		HTTPShutdownTimeout: defaultHTTPShutdownTimeout,
		LogLevel:            defaultLogLevel,
		Database: DatabaseConfig{
			MaxConns:          defaultDBPoolMaxConns,
			MinConns:          defaultDBPoolMinConns,
			MaxConnLifetime:   defaultDBPoolMaxConnLifetime,
			MaxConnIdleTime:   defaultDBPoolMaxConnIdleTime,
			HealthCheckPeriod: defaultDBHealthCheckPeriod,
		},
		Auth: AuthConfig{
			SessionCookieName:     defaultSessionCookieName,
			SessionTTL:            defaultSessionTTL,
			SessionActivityWindow: defaultSessionActivityWindow,
			CSRFCookieName:        defaultCSRFCookieName,
			RateLimitPerMinute:    defaultAuthRateLimitPerMin,
			RateLimitBurst:        defaultAuthRateLimitBurst,
			Argon2MaxConcurrent:   defaultArgon2MaxConcurrent,
		},
		CORS: CORSConfig{
			AllowedOrigins: append([]string{}, defaultCORSAllowedOrigins...),
		},
		Domains: DomainConfig{
			VerificationTTL:          defaultDomainVerificationTTL,
			PublicResolutionCacheTTL: defaultPublicResolutionCacheTTL,
			VerifyRateLimitPerMinute: defaultDomainVerifyRateLimitPerMinute,
			VerifyRateLimitBurst:     defaultDomainVerifyRateLimitBurst,
		},
		Storage: StorageConfig{
			Provider:                  defaultS3Provider,
			Region:                    defaultS3Region,
			UsePathStyle:              true,
			PresignTTL:                defaultS3PresignTTL,
			MaxFileSizeBytes:          defaultMediaMaxFileBytes,
			OptimizationEnabled:       defaultMediaOptEnabled,
			OptimizationWebPQuality:   defaultMediaOptWebPQuality,
			OptimizationMaxConcurrent: defaultMediaOptMaxConc,
		},
		Cart: CartConfig{
			CookieName:       defaultCartCookieName,
			TTL:              defaultCartTTL,
			CleanupRetention: defaultCartCleanupRetention,
		},
		Orders: OrderConfig{
			LookupRateLimitPerMinute: defaultOrdersLookupRateLimitPerMinute,
			LookupRateLimitBurst:     defaultOrdersLookupRateLimitBurst,
		},
		Redis: RedisConfig{
			Enabled:      defaultRedisEnabled,
			KeyPrefix:    defaultRedisKeyPrefix,
			DialTimeout:  defaultRedisDialTimeout,
			ReadTimeout:  defaultRedisReadTimeout,
			WriteTimeout: defaultRedisWriteTimeout,
			PoolSize:     defaultRedisPoolSize,
			MinIdleConns: defaultRedisMinIdleConns,
		},
		Cache: CacheConfig{
			ThemeTTL:         defaultCacheTTLTheme,
			CategoriesTTL:    defaultCacheTTLCategories,
			ProductDetailTTL: defaultCacheTTLProductDetail,
			ProductListTTL:   defaultCacheTTLProductList,
		},
		Worker: WorkerConfig{
			Concurrency:     defaultWorkerConcurrency,
			PollInterval:    defaultWorkerPollInterval,
			LeaseDuration:   defaultWorkerLeaseDuration,
			RecoveryPeriod:  defaultWorkerRecoveryPeriod,
			ShutdownTimeout: defaultWorkerShutdownTimeout,
			MaxAttempts:     defaultWorkerMaxAttempts,
			MetricsAddr:     defaultWorkerMetricsAddr,
		},
		Mail: MailConfig{
			Provider:    defaultMailProvider,
			FromAddress: defaultMailFromAddress,
			FromName:    defaultMailFromName,
			BaseURL:     defaultMailBaseURL,
			SMTPPort:    defaultSMTPPort,
			SMTPTLSMode: defaultSMTPTLSMode,
			SMTPTimeout: defaultSMTPTimeout,
		},
	}

	var errs []error

	if raw, ok := lookup("APP_ENV"); ok {
		env, err := parseEnv(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Env = env
		}
	}

	if raw, ok := lookup("HTTP_ADDR"); ok {
		addr, err := parseHTTPAddr(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPAddr = addr
		}
	}

	if raw, ok := lookup("METRICS_ADDR"); ok && strings.TrimSpace(raw) != "" {
		addr, err := parseHTTPAddr(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("METRICS_ADDR: %w", err))
		} else {
			cfg.MetricsAddr = addr
		}
	}

	if raw, ok := lookup("HTTP_READ_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_READ_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPReadTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_WRITE_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_WRITE_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPWriteTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_IDLE_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_IDLE_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPIdleTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_SHUTDOWN_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_SHUTDOWN_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPShutdownTimeout = d
		}
	}

	if raw, ok := lookup("LOG_LEVEL"); ok {
		lvl, err := parseLogLevel(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.LogLevel = lvl
		}
	}

	if raw, ok := lookup("DATABASE_URL"); !ok {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	} else if dbURL, err := parseDatabaseURL(raw); err != nil {
		errs = append(errs, err)
	} else {
		cfg.Database.URL = dbURL
	}

	if raw, ok := lookup("DB_POOL_MAX_CONNS"); ok {
		n, err := parseInt32Range("DB_POOL_MAX_CONNS", raw, 1, math.MaxInt32)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConns = n
		}
	}

	if raw, ok := lookup("DB_POOL_MIN_CONNS"); ok {
		n, err := parseInt32Range("DB_POOL_MIN_CONNS", raw, 0, math.MaxInt32)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MinConns = n
		}
	}

	if cfg.Database.MinConns > cfg.Database.MaxConns {
		errs = append(errs, errors.New("DB_POOL_MIN_CONNS must not exceed DB_POOL_MAX_CONNS"))
	}

	if raw, ok := lookup("DB_POOL_MAX_CONN_LIFETIME"); ok {
		d, err := parsePositiveDuration("DB_POOL_MAX_CONN_LIFETIME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConnLifetime = d
		}
	}

	if raw, ok := lookup("DB_POOL_MAX_CONN_IDLE_TIME"); ok {
		d, err := parsePositiveDuration("DB_POOL_MAX_CONN_IDLE_TIME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConnIdleTime = d
		}
	}

	if raw, ok := lookup("DB_HEALTH_CHECK_PERIOD"); ok {
		d, err := parsePositiveDuration("DB_HEALTH_CHECK_PERIOD", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.HealthCheckPeriod = d
		}
	}

	isDeployed := cfg.Env == "production" || cfg.Env == "staging"
	cfg.Auth.SessionCookieSecure = isDeployed
	cfg.Cart.CookieSecure = isDeployed

	if raw, ok := lookup("SESSION_COOKIE_NAME"); ok {
		name, err := parseCookieName("SESSION_COOKIE_NAME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.SessionCookieName = name
		}
	}

	if raw, ok := lookup("SESSION_COOKIE_SECURE"); ok {
		b, err := parseBool("SESSION_COOKIE_SECURE", raw)
		if err != nil {
			errs = append(errs, err)
		} else if isDeployed && !b {
			errs = append(errs, errors.New("SESSION_COOKIE_SECURE must be true in deployed environments"))
		} else {
			cfg.Auth.SessionCookieSecure = b
			cfg.Cart.CookieSecure = b
		}
	}

	if raw, ok := lookup("CART_COOKIE_NAME"); ok {
		name, err := parseCookieName("CART_COOKIE_NAME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Cart.CookieName = name
		}
	}

	if raw, ok := lookup("CART_COOKIE_SECURE"); ok {
		b, err := parseBool("CART_COOKIE_SECURE", raw)
		if err != nil {
			errs = append(errs, err)
		} else if isDeployed && !b {
			errs = append(errs, errors.New("CART_COOKIE_SECURE must be true in deployed environments"))
		} else {
			cfg.Cart.CookieSecure = b
		}
	}

	if raw, ok := lookup("CART_TTL"); ok {
		d, err := parsePositiveDuration("CART_TTL", raw)
		if err != nil {
			errs = append(errs, err)
		} else if d < time.Minute || d > 90*24*time.Hour {
			errs = append(errs, errors.New("CART_TTL must be between 1m and 2160h"))
		} else {
			cfg.Cart.TTL = d
		}
	}

	if raw, ok := lookup("CART_CLEANUP_RETENTION"); ok {
		d, err := time.ParseDuration(strings.TrimSpace(raw))
		if err != nil || d < 0 || d > 90*24*time.Hour {
			errs = append(errs, errors.New("CART_CLEANUP_RETENTION must be a non-negative duration up to 2160h"))
		} else {
			cfg.Cart.CleanupRetention = d
		}
	}

	if raw, ok := lookup("SESSION_TTL"); ok {
		d, err := parsePositiveDuration("SESSION_TTL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.SessionTTL = d
		}
	}

	if raw, ok := lookup("SESSION_ACTIVITY_UPDATE_INTERVAL"); ok {
		d, err := parsePositiveDuration("SESSION_ACTIVITY_UPDATE_INTERVAL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.SessionActivityWindow = d
		}
	}

	if raw, ok := lookup("CSRF_COOKIE_NAME"); ok {
		name, err := parseCookieName("CSRF_COOKIE_NAME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.CSRFCookieName = name
		}
	}

	if raw, ok := lookup("CSRF_SECRET"); ok {
		secret := strings.TrimSpace(raw)
		if len(secret) < minCSRFSecretLen {
			errs = append(errs, fmt.Errorf("CSRF_SECRET must be at least %d characters", minCSRFSecretLen))
		} else {
			cfg.Auth.CSRFSecret = secret
		}
	} else if isDeployed && opts.RequireCSRF {
		errs = append(errs, errors.New("CSRF_SECRET is required in deployed environments"))
	} else {
		ephemeral, err := randomHexSecret(32)
		if err != nil {
			errs = append(errs, fmt.Errorf("generate ephemeral CSRF secret: %w", err))
		} else {
			cfg.Auth.CSRFSecret = ephemeral
		}
	}

	if raw, ok := lookup("API_CORS_ALLOWED_ORIGINS"); ok {
		origins, err := parseCORSOrigins(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.CORS.AllowedOrigins = origins
		}
	}

	if raw, ok := lookup("AUTH_RATE_LIMIT_PER_MINUTE"); ok {
		n, err := parseInt32Range("AUTH_RATE_LIMIT_PER_MINUTE", raw, 1, 10000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.RateLimitPerMinute = int(n)
		}
	}

	if raw, ok := lookup("AUTH_RATE_LIMIT_BURST"); ok {
		n, err := parseInt32Range("AUTH_RATE_LIMIT_BURST", raw, 1, 1000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.RateLimitBurst = int(n)
		}
	}

	if raw, ok := lookup("ARGON2_MAX_CONCURRENT"); ok {
		n, err := parseInt32Range("ARGON2_MAX_CONCURRENT", raw, 1, 16)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Auth.Argon2MaxConcurrent = int(n)
		}
	}

	if raw, ok := lookup("TRUSTED_PROXIES"); ok {
		proxies, err := parseTrustedProxies(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.TrustedProxies = proxies
		}
	}

	if raw, ok := lookup("DOMAIN_VERIFICATION_TTL"); ok {
		d, err := parsePositiveDuration("DOMAIN_VERIFICATION_TTL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Domains.VerificationTTL = d
		}
	}

	if raw, ok := lookup("PUBLIC_RESOLUTION_CACHE_TTL"); ok {
		d, err := parsePositiveDuration("PUBLIC_RESOLUTION_CACHE_TTL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Domains.PublicResolutionCacheTTL = d
		}
	}

	if raw, ok := lookup("DOMAIN_VERIFY_RATE_LIMIT_PER_MINUTE"); ok {
		n, err := parseInt32Range("DOMAIN_VERIFY_RATE_LIMIT_PER_MINUTE", raw, 1, 10000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Domains.VerifyRateLimitPerMinute = int(n)
		}
	}

	if raw, ok := lookup("DOMAIN_VERIFY_RATE_LIMIT_BURST"); ok {
		n, err := parseInt32Range("DOMAIN_VERIFY_RATE_LIMIT_BURST", raw, 1, 1000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Domains.VerifyRateLimitBurst = int(n)
		}
	}

	if raw, ok := lookup("PLATFORM_BASE_DOMAIN"); ok {
		dom := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		if dom != "" && (strings.ContainsAny(dom, " /\\:@?#") || strings.HasPrefix(dom, ".") || strings.Contains(dom, "..")) {
			errs = append(errs, errors.New("PLATFORM_BASE_DOMAIN must be a valid domain suffix without scheme or path"))
		} else {
			cfg.Domains.PlatformBaseDomain = dom
		}
	} else if !isDeployed {
		cfg.Domains.PlatformBaseDomain = "localhost"
	}

	if raw, ok := lookup("ORDERS_LOOKUP_RATE_LIMIT_PER_MINUTE"); ok {
		n, err := parseInt32Range("ORDERS_LOOKUP_RATE_LIMIT_PER_MINUTE", raw, 1, 10000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Orders.LookupRateLimitPerMinute = int(n)
		}
	}

	if raw, ok := lookup("ORDERS_LOOKUP_RATE_LIMIT_BURST"); ok {
		n, err := parseInt32Range("ORDERS_LOOKUP_RATE_LIMIT_BURST", raw, 1, 1000)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Orders.LookupRateLimitBurst = int(n)
		}
	}

	if raw, ok := lookup("S3_PROVIDER"); ok {
		prov := strings.ToLower(strings.TrimSpace(raw))
		switch prov {
		case "minio", "r2", "s3":
			cfg.Storage.Provider = prov
			if prov == "r2" {
				cfg.Storage.Region = "auto"
				cfg.Storage.UsePathStyle = false
			}
		default:
			errs = append(errs, errors.New("S3_PROVIDER must be one of minio, r2, s3"))
		}
	}

	if raw, ok := lookup("S3_ENDPOINT"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseHTTPURL("S3_ENDPOINT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.Endpoint = u
		}
	}

	if raw, ok := lookup("S3_PRESIGN_ENDPOINT"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseHTTPURL("S3_PRESIGN_ENDPOINT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.PresignEndpoint = u
		}
	}

	if raw, ok := lookup("S3_PUBLIC_BASE_URL"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseHTTPURL("S3_PUBLIC_BASE_URL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.PublicBaseURL = strings.TrimSuffix(u, "/")
		}
	}

	if raw, ok := lookup("MEDIA_PUBLIC_BASE_URL"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseHTTPURL("MEDIA_PUBLIC_BASE_URL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.MediaPublicBaseURL = strings.TrimSuffix(u, "/")
		}
	}

	if raw, ok := lookup("S3_BUCKET"); ok && strings.TrimSpace(raw) != "" {
		bucket := strings.TrimSpace(raw)
		if strings.ContainsAny(bucket, " /\\?#") || len(bucket) < 3 || len(bucket) > 63 {
			errs = append(errs, errors.New("S3_BUCKET must be a valid bucket name between 3 and 63 characters"))
		} else {
			cfg.Storage.Bucket = bucket
		}
	}

	if raw, ok := lookup("S3_REGION"); ok && strings.TrimSpace(raw) != "" {
		cfg.Storage.Region = strings.TrimSpace(raw)
	}

	if raw, ok := lookup("S3_ACCESS_KEY_ID"); ok {
		cfg.Storage.AccessKeyID = strings.TrimSpace(raw)
	}
	if raw, ok := lookup("S3_SECRET_ACCESS_KEY"); ok {
		cfg.Storage.SecretAccessKey = strings.TrimSpace(raw)
	}

	if raw, ok := lookup("S3_USE_PATH_STYLE"); ok {
		b, err := parseBool("S3_USE_PATH_STYLE", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.UsePathStyle = b
		}
	}

	if raw, ok := lookup("S3_PRESIGN_TTL"); ok {
		d, err := parsePositiveDuration("S3_PRESIGN_TTL", raw)
		if err != nil {
			errs = append(errs, err)
		} else if d < 10*time.Second || d > time.Hour {
			errs = append(errs, errors.New("S3_PRESIGN_TTL must be between 10s and 1h"))
		} else {
			cfg.Storage.PresignTTL = d
		}
	}

	if raw, ok := lookup("MEDIA_MAX_FILE_SIZE_BYTES"); ok {
		n, err := parseInt32Range("MEDIA_MAX_FILE_SIZE_BYTES", raw, 1024, 100*1024*1024)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.MaxFileSizeBytes = int64(n)
		}
	}

	if raw, ok := lookup("MEDIA_OPT_ENABLED"); ok {
		b, err := parseBool("MEDIA_OPT_ENABLED", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.OptimizationEnabled = b
		}
	}

	if raw, ok := lookup("MEDIA_OPT_WEBP_QUALITY"); ok {
		n, err := parseInt32Range("MEDIA_OPT_WEBP_QUALITY", raw, 1, 100)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.OptimizationWebPQuality = int(n)
		}
	}

	if raw, ok := lookup("MEDIA_OPT_MAX_CONCURRENCY"); ok {
		n, err := parseInt32Range("MEDIA_OPT_MAX_CONCURRENCY", raw, 1, 16)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Storage.OptimizationMaxConcurrent = int(n)
		}
	}

	anyS3Set := cfg.Storage.Endpoint != "" || cfg.Storage.Bucket != "" || cfg.Storage.AccessKeyID != "" || cfg.Storage.SecretAccessKey != ""
	if isDeployed || anyS3Set {
		if cfg.Storage.Endpoint == "" {
			errs = append(errs, errors.New("S3_ENDPOINT is required when object storage is enabled"))
		}
		if cfg.Storage.Bucket == "" {
			errs = append(errs, errors.New("S3_BUCKET is required when object storage is enabled"))
		}
		if cfg.Storage.AccessKeyID == "" {
			errs = append(errs, errors.New("S3_ACCESS_KEY_ID is required when object storage is enabled"))
		}
		if cfg.Storage.SecretAccessKey == "" {
			errs = append(errs, errors.New("S3_SECRET_ACCESS_KEY is required when object storage is enabled"))
		}
	}

	if raw, ok := lookup("DELIVERY_CREDENTIALS_KEY"); ok && strings.TrimSpace(raw) != "" {
		cfg.Delivery.CredentialsKey = strings.TrimSpace(raw)
	}
	if raw, ok := lookup("DELIVERY_CREDENTIALS_KEY_ID"); ok && strings.TrimSpace(raw) != "" {
		cfg.Delivery.CredentialsKeyID = strings.TrimSpace(raw)
	} else {
		cfg.Delivery.CredentialsKeyID = "k1"
	}
	if raw, ok := lookup("DELIVERY_CREDENTIALS_LEGACY_KEYS"); ok && strings.TrimSpace(raw) != "" {
		parsed, pErr := parseDeliveryLegacyKeys(raw)
		if pErr != nil {
			errs = append(errs, pErr)
		} else {
			cfg.Delivery.LegacyKeys = parsed
		}
	}

	redisEnabledSet := false
	if raw, ok := lookup("REDIS_ENABLED"); ok {
		b, err := parseBool("REDIS_ENABLED", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.Enabled = b
			redisEnabledSet = true
		}
	}
	if raw, ok := lookup("REDIS_URL"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseRedisURL(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.URL = u
			if !redisEnabledSet {
				cfg.Redis.Enabled = true
			}
		}
	}
	if cfg.Redis.Enabled && cfg.Redis.URL == "" {
		errs = append(errs, errors.New("REDIS_URL is required when REDIS_ENABLED is true"))
	}
	if raw, ok := lookup("REDIS_KEY_PREFIX"); ok && strings.TrimSpace(raw) != "" {
		p := strings.TrimSpace(raw)
		if strings.ContainsAny(p, ": \t\r\n") || len(p) > 64 {
			errs = append(errs, errors.New("REDIS_KEY_PREFIX must be <= 64 characters without colons or whitespace"))
		} else {
			cfg.Redis.KeyPrefix = p
		}
	}
	if raw, ok := lookup("REDIS_DIAL_TIMEOUT"); ok {
		if d, err := parsePositiveDuration("REDIS_DIAL_TIMEOUT", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.DialTimeout = d
		}
	}
	if raw, ok := lookup("REDIS_READ_TIMEOUT"); ok {
		if d, err := parsePositiveDuration("REDIS_READ_TIMEOUT", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.ReadTimeout = d
		}
	}
	if raw, ok := lookup("REDIS_WRITE_TIMEOUT"); ok {
		if d, err := parsePositiveDuration("REDIS_WRITE_TIMEOUT", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.WriteTimeout = d
		}
	}
	if raw, ok := lookup("REDIS_POOL_SIZE"); ok {
		if n, err := parseInt32Range("REDIS_POOL_SIZE", raw, 1, 256); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.PoolSize = int(n)
		}
	}
	if raw, ok := lookup("REDIS_MIN_IDLE_CONNS"); ok {
		if n, err := parseInt32Range("REDIS_MIN_IDLE_CONNS", raw, 0, 256); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Redis.MinIdleConns = int(n)
		}
	}
	if cfg.Redis.MinIdleConns > cfg.Redis.PoolSize {
		errs = append(errs, errors.New("REDIS_MIN_IDLE_CONNS must not exceed REDIS_POOL_SIZE"))
	}

	if raw, ok := lookup("CACHE_TTL_THEME"); ok {
		if d, err := parsePositiveDuration("CACHE_TTL_THEME", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Cache.ThemeTTL = d
		}
	}
	if raw, ok := lookup("CACHE_TTL_CATEGORIES"); ok {
		if d, err := parsePositiveDuration("CACHE_TTL_CATEGORIES", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Cache.CategoriesTTL = d
		}
	}
	if raw, ok := lookup("CACHE_TTL_PRODUCT_DETAIL"); ok {
		if d, err := parsePositiveDuration("CACHE_TTL_PRODUCT_DETAIL", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Cache.ProductDetailTTL = d
		}
	}
	if raw, ok := lookup("CACHE_TTL_PRODUCT_LIST"); ok {
		if d, err := parsePositiveDuration("CACHE_TTL_PRODUCT_LIST", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Cache.ProductListTTL = d
		}
	}

	if raw, ok := lookup("WORKER_CONCURRENCY"); ok {
		if n, err := parseInt32Range("WORKER_CONCURRENCY", raw, 1, 32); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Worker.Concurrency = int(n)
		}
	}
	if raw, ok := lookup("WORKER_POLL_INTERVAL"); ok {
		if d, err := parsePositiveDuration("WORKER_POLL_INTERVAL", raw); err != nil {
			errs = append(errs, err)
		} else if d < 50*time.Millisecond || d > time.Minute {
			errs = append(errs, errors.New("WORKER_POLL_INTERVAL must be between 50ms and 1m"))
		} else {
			cfg.Worker.PollInterval = d
		}
	}
	if raw, ok := lookup("WORKER_LEASE_DURATION"); ok {
		if d, err := parsePositiveDuration("WORKER_LEASE_DURATION", raw); err != nil {
			errs = append(errs, err)
		} else if d < 10*time.Second || d > time.Hour {
			errs = append(errs, errors.New("WORKER_LEASE_DURATION must be between 10s and 1h"))
		} else {
			cfg.Worker.LeaseDuration = d
		}
	}
	if raw, ok := lookup("WORKER_RECOVERY_PERIOD"); ok {
		if d, err := parsePositiveDuration("WORKER_RECOVERY_PERIOD", raw); err != nil {
			errs = append(errs, err)
		} else if d < 5*time.Second || d > 15*time.Minute {
			errs = append(errs, errors.New("WORKER_RECOVERY_PERIOD must be between 5s and 15m"))
		} else {
			cfg.Worker.RecoveryPeriod = d
		}
	}
	if raw, ok := lookup("WORKER_SHUTDOWN_TIMEOUT"); ok {
		if d, err := parsePositiveDuration("WORKER_SHUTDOWN_TIMEOUT", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Worker.ShutdownTimeout = d
		}
	}
	if raw, ok := lookup("WORKER_MAX_ATTEMPTS"); ok {
		if n, err := parseInt32Range("WORKER_MAX_ATTEMPTS", raw, 1, 20); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Worker.MaxAttempts = int(n)
		}
	}
	if raw, ok := lookup("WORKER_METRICS_ADDR"); ok && strings.TrimSpace(raw) != "" {
		addr, err := parseHTTPAddr(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("WORKER_METRICS_ADDR: %w", err))
		} else {
			cfg.Worker.MetricsAddr = addr
		}
	}

	mailProviderSet := false
	if raw, ok := lookup("MAIL_PROVIDER"); ok && strings.TrimSpace(raw) != "" {
		prov := strings.ToLower(strings.TrimSpace(raw))
		switch prov {
		case "smtp", "disabled":
			cfg.Mail.Provider = prov
			mailProviderSet = true
		default:
			errs = append(errs, errors.New("MAIL_PROVIDER must be one of smtp, disabled"))
		}
	}
	if raw, ok := lookup("SMTP_HOST"); ok && strings.TrimSpace(raw) != "" {
		cfg.Mail.SMTPHost = strings.TrimSpace(raw)
		if !mailProviderSet {
			cfg.Mail.Provider = "smtp"
		}
	}
	if raw, ok := lookup("SMTP_PORT"); ok && strings.TrimSpace(raw) != "" {
		n, err := parseInt32Range("SMTP_PORT", raw, 1, 65535)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Mail.SMTPPort = int(n)
		}
	}
	if raw, ok := lookup("SMTP_USERNAME"); ok {
		cfg.Mail.SMTPUser = strings.TrimSpace(raw)
	}
	if raw, ok := lookup("SMTP_PASSWORD"); ok {
		cfg.Mail.SMTPPass = raw
	}
	if raw, ok := lookup("SMTP_TLS_MODE"); ok && strings.TrimSpace(raw) != "" {
		mode := strings.ToLower(strings.TrimSpace(raw))
		switch mode {
		case "none", "starttls", "tls":
			cfg.Mail.SMTPTLSMode = mode
		default:
			errs = append(errs, errors.New("SMTP_TLS_MODE must be one of none, starttls, tls"))
		}
	} else if !isDeployed {
		cfg.Mail.SMTPTLSMode = "none"
	}
	if raw, ok := lookup("SMTP_TIMEOUT"); ok && strings.TrimSpace(raw) != "" {
		if d, err := parsePositiveDuration("SMTP_TIMEOUT", raw); err != nil {
			errs = append(errs, err)
		} else {
			cfg.Mail.SMTPTimeout = d
		}
	}
	if raw, ok := lookup("MAIL_FROM_ADDRESS"); ok && strings.TrimSpace(raw) != "" {
		from := strings.TrimSpace(raw)
		if !strings.Contains(from, "@") || strings.ContainsAny(from, "\r\n") {
			errs = append(errs, errors.New("MAIL_FROM_ADDRESS must be a valid email address"))
		} else {
			cfg.Mail.FromAddress = from
		}
	}
	if raw, ok := lookup("MAIL_FROM_NAME"); ok && strings.TrimSpace(raw) != "" {
		if strings.ContainsAny(raw, "\r\n") {
			errs = append(errs, errors.New("MAIL_FROM_NAME must not contain newlines"))
		} else {
			cfg.Mail.FromName = strings.TrimSpace(raw)
		}
	}
	if raw, ok := lookup("MAIL_BASE_URL"); ok && strings.TrimSpace(raw) != "" {
		u, err := parseHTTPURL("MAIL_BASE_URL", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Mail.BaseURL = u
		}
	}

	if opts.RequireMail {
		if cfg.Env == "production" {
			if cfg.Mail.Provider != "smtp" {
				errs = append(errs, errors.New("MAIL_PROVIDER must be smtp in deployed environments"))
			}
			if cfg.Mail.SMTPTLSMode == "none" {
				errs = append(errs, errors.New("SMTP_TLS_MODE must be starttls or tls in deployed environments"))
			}
			if !strings.HasPrefix(cfg.Mail.BaseURL, "https://") {
				errs = append(errs, errors.New("MAIL_BASE_URL must use https:// in deployed environments"))
			}
		}
		if cfg.Mail.Provider == "smtp" {
			if cfg.Mail.SMTPHost == "" {
				errs = append(errs, errors.New("SMTP_HOST is required when MAIL_PROVIDER is smtp"))
			}
			if isDeployed && cfg.Mail.SMTPTLSMode == "none" {
				errs = append(errs, errors.New("SMTP_TLS_MODE must be starttls or tls in deployed environments"))
			}
		}
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}

	return cfg, nil
}

func parseEnv(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "development", "test", "staging", "production":
		return v, nil
	default:
		return "", errors.New("APP_ENV must be one of development, test, staging, production")
	}
}

func parseHTTPAddr(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("HTTP_ADDR must not be empty")
	}

	_, portStr, err := net.SplitHostPort(v)
	if err != nil {
		return "", errors.New("HTTP_ADDR must be a valid host:port address")
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port < 0 || port > 65535 {
		return "", errors.New("HTTP_ADDR must specify a valid port between 0 and 65535")
	}

	return v, nil
}

func parsePositiveDuration(name, raw string) (time.Duration, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0, fmt.Errorf("%s must not be empty", name)
	}

	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration", name)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}

	return d, nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("LOG_LEVEL must be one of debug, info, warn, error")
	}
}

func parseDatabaseURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("DATABASE_URL must not be empty")
	}

	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", errors.New("DATABASE_URL must be a valid postgres:// or postgresql:// URL")
	}

	return v, nil
}

func parseInt32Range(name, raw string, minVal, maxVal int32) (int32, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0, fmt.Errorf("%s must not be empty", name)
	}

	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid integer", name)
	}
	if int32(n) < minVal || int32(n) > maxVal {
		return 0, fmt.Errorf("%s must be between %d and %d", name, minVal, maxVal)
	}

	return int32(n), nil
}

func parseCookieName(name, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || strings.ContainsAny(v, " \t\r\n;=,") {
		return "", fmt.Errorf("%s must be a valid non-empty HTTP cookie name", name)
	}
	return v, nil
}

func parseBool(name, raw string) (bool, error) {
	v := strings.TrimSpace(raw)
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", name)
	}
	return b, nil
}

func parseCORSOrigins(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		if strings.Contains(origin, "*") {
			return nil, errors.New("API_CORS_ALLOWED_ORIGINS must not contain wildcard '*' when credentialed requests are enabled")
		}
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" && u.Path != "/" {
			return nil, errors.New("API_CORS_ALLOWED_ORIGINS entries must be valid http:// or https:// origins")
		}
		origins = append(origins, strings.TrimSuffix(origin, "/"))
	}
	if len(origins) == 0 {
		return nil, errors.New("API_CORS_ALLOWED_ORIGINS must contain at least one explicit origin")
	}
	return origins, nil
}

func randomHexSecret(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseTrustedProxies(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	proxies := make([]string, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if net.ParseIP(p) != nil {
			proxies = append(proxies, p)
			continue
		}
		if _, _, err := net.ParseCIDR(p); err == nil {
			proxies = append(proxies, p)
			continue
		}
		return nil, fmt.Errorf("TRUSTED_PROXIES entry %q must be a valid IP address or CIDR block", p)
	}
	if len(proxies) == 0 {
		return nil, nil
	}
	return proxies, nil
}

func parseHTTPURL(name, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("%s must be a valid http:// or https:// URL", name)
	}
	return strings.TrimSuffix(v, "/"), nil
}

func parseRedisURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "redis" && u.Scheme != "rediss") {
		return "", errors.New("REDIS_URL must be a valid redis:// or rediss:// URL")
	}
	return v, nil
}
