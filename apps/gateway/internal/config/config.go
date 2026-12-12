package config

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	Version             = "0.1.1"
	DefaultHTTPAddr     = ":8080"
	DefaultPublicOrigin = "http://localhost:8088"
)

// Config holds gateway configuration loaded from the environment. Secrets are
// intentionally kept out of log output.
type Config struct {
	Env                     string
	HTTPAddr                string
	PublicOrigin            string
	DatabaseURL             string
	RuntimeDatabaseURL      string
	RuntimeRole             string
	LogLevel                slog.Level
	SessionIdle             time.Duration
	SessionMax              time.Duration
	SecureCookies           bool
	TrustProxy              bool
	BootstrapAdminEmail     string
	BootstrapAdminPass      string
	ManifestsDir            string
	APIKeyPepper            string
	EncryptionKey           []byte
	RequireAdminMFA         bool
	MaxReportSizeMB         int
	ReportSigningSecret     string
	ReportSignatureRequired bool
	WorkerConcurrency       int
	WorkerName              string
	OTLPEndpoint            string
	LabEnabled              bool
	LabControllerURL        string
	LabControllerToken      string
	JuiceShopURL            string
	ArtexURL                string
	LabAllowedTargets       []string
	OIDC                    OIDCConfig
	SMTP                    SMTPConfig
}

type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	DefaultRole  string
	AutoCreate   bool
	Scopes       []string
}

type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

func Load() (Config, error) {
	cfg := Config{
		Env:                     getenv("MONARCH_ENV", "development"),
		HTTPAddr:                ":" + getenv("MONARCH_HTTP_PORT", "8080"),
		PublicOrigin:            strings.TrimRight(getenv("MONARCH_PUBLIC_ORIGIN", DefaultPublicOrigin), "/"),
		DatabaseURL:             os.Getenv("MONARCH_DATABASE_URL"),
		RuntimeDatabaseURL:      strings.TrimSpace(os.Getenv("MONARCH_RUNTIME_DATABASE_URL")),
		RuntimeRole:             getenv("MONARCH_RUNTIME_ROLE", "monarch_runtime"),
		BootstrapAdminEmail:     strings.TrimSpace(getenv("MONARCH_BOOTSTRAP_ADMIN_EMAIL", "admin@monarch.local")),
		BootstrapAdminPass:      os.Getenv("MONARCH_BOOTSTRAP_ADMIN_PASSWORD"),
		ManifestsDir:            getenv("MONARCH_MANIFESTS_DIR", "../../integrations/manifests"),
		APIKeyPepper:            getenv("MONARCH_API_KEY_PEPPER", "monarch-development-api-key-pepper-change-me"),
		ReportSigningSecret:     strings.TrimSpace(os.Getenv("MONARCH_REPORT_SIGNING_SECRET")),
		ReportSignatureRequired: getenvBool("MONARCH_REPORT_SIGNATURE_REQUIRED", false),
		WorkerName:              getenv("MONARCH_WORKER_NAME", "monarch-worker"),
		OTLPEndpoint:            os.Getenv("MONARCH_OTLP_ENDPOINT"),
		LabEnabled:              getenvBool("MONARCH_LAB_ENABLED", true),
		LabControllerURL:        getenv("MONARCH_LAB_CONTROLLER_URL", "http://lab-controller:8090"),
		LabControllerToken:      getenv("MONARCH_LAB_CONTROLLER_TOKEN", "monarch-lab-development-token"),
		JuiceShopURL:            getenv("MONARCH_LAB_JUICE_SHOP_URL", "http://localhost:3001"),
		ArtexURL:                getenv("MONARCH_LAB_ARTEX_URL", "http://localhost:8787"),
		LabAllowedTargets:       splitList(getenv("MONARCH_LAB_ALLOWED_TARGETS", "http://juice-shop:3000")),
		OIDC: OIDCConfig{
			Issuer:       os.Getenv("MONARCH_OIDC_ISSUER"),
			ClientID:     os.Getenv("MONARCH_OIDC_CLIENT_ID"),
			ClientSecret: os.Getenv("MONARCH_OIDC_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("MONARCH_OIDC_REDIRECT_URL"),
			DefaultRole:  getenv("MONARCH_OIDC_DEFAULT_ROLE", "viewer"),
			AutoCreate:   getenvBool("MONARCH_OIDC_AUTO_CREATE", false),
			Scopes:       splitList(getenv("MONARCH_OIDC_SCOPES", "openid,email,profile")),
		},
		SMTP: SMTPConfig{
			Host:     os.Getenv("MONARCH_SMTP_HOST"),
			Port:     getenvIntFallback("MONARCH_SMTP_PORT", 587),
			Username: os.Getenv("MONARCH_SMTP_USERNAME"),
			Password: os.Getenv("MONARCH_SMTP_PASSWORD"),
			From:     os.Getenv("MONARCH_SMTP_FROM"),
		},
	}

	level, err := parseLogLevel(getenv("MONARCH_LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}
	cfg.LogLevel = level

	if cfg.DatabaseURL == "" && cfg.RuntimeDatabaseURL == "" {
		return Config{}, errors.New("MONARCH_DATABASE_URL or MONARCH_RUNTIME_DATABASE_URL is required")
	}

	idleMinutes, err := getenvInt("MONARCH_SESSION_IDLE_MINUTES", 30)
	if err != nil {
		return Config{}, err
	}
	maxHours, err := getenvInt("MONARCH_SESSION_MAX_HOURS", 12)
	if err != nil {
		return Config{}, err
	}
	if idleMinutes < 5 || idleMinutes > 24*60 {
		return Config{}, errors.New("MONARCH_SESSION_IDLE_MINUTES must be between 5 and 1440")
	}
	if maxHours < 1 || maxHours > 24*30 {
		return Config{}, errors.New("MONARCH_SESSION_MAX_HOURS must be between 1 and 720")
	}
	cfg.SessionIdle = time.Duration(idleMinutes) * time.Minute
	cfg.SessionMax = time.Duration(maxHours) * time.Hour

	cfg.SecureCookies = cfg.Env == "production"
	if raw := os.Getenv("MONARCH_COOKIE_SECURE"); raw != "" {
		cfg.SecureCookies, err = strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("MONARCH_COOKIE_SECURE must be a boolean: %w", err)
		}
	}
	cfg.TrustProxy = getenvBool("MONARCH_TRUST_PROXY", true)
	cfg.RequireAdminMFA = getenvBool("MONARCH_REQUIRE_ADMIN_MFA", false)

	cfg.MaxReportSizeMB, err = getenvInt("MONARCH_MAX_REPORT_SIZE_MB", 25)
	if err != nil {
		return Config{}, err
	}
	if cfg.MaxReportSizeMB < 1 || cfg.MaxReportSizeMB > 100 {
		return Config{}, errors.New("MONARCH_MAX_REPORT_SIZE_MB must be between 1 and 100")
	}
	if cfg.ReportSignatureRequired && cfg.ReportSigningSecret == "" {
		return Config{}, errors.New("MONARCH_REPORT_SIGNATURE_REQUIRED requires MONARCH_REPORT_SIGNING_SECRET")
	}
	if cfg.ReportSigningSecret != "" && len(cfg.ReportSigningSecret) < 16 {
		return Config{}, errors.New("MONARCH_REPORT_SIGNING_SECRET must be at least 16 characters")
	}
	cfg.WorkerConcurrency, err = getenvInt("MONARCH_WORKER_CONCURRENCY", 4)
	if err != nil {
		return Config{}, err
	}
	if cfg.WorkerConcurrency < 1 || cfg.WorkerConcurrency > 32 {
		return Config{}, errors.New("MONARCH_WORKER_CONCURRENCY must be between 1 and 32")
	}

	if raw := os.Getenv("MONARCH_ENCRYPTION_KEY"); raw != "" {
		key, decodeErr := base64.StdEncoding.DecodeString(raw)
		if decodeErr != nil || len(key) != 32 {
			return Config{}, errors.New("MONARCH_ENCRYPTION_KEY must be base64-encoded 32 bytes")
		}
		cfg.EncryptionKey = key
	} else {
		sum := sha256.Sum256([]byte(cfg.APIKeyPepper))
		cfg.EncryptionKey = sum[:]
	}

	if cfg.Env == "production" && cfg.APIKeyPepper == "monarch-development-api-key-pepper-change-me" {
		return Config{}, errors.New("MONARCH_API_KEY_PEPPER must be changed in production")
	}
	if cfg.Env == "production" && os.Getenv("MONARCH_ENCRYPTION_KEY") == "" {
		return Config{}, errors.New("MONARCH_ENCRYPTION_KEY is required in production")
	}

	if cfg.OIDC.Issuer != "" {
		if cfg.OIDC.ClientID == "" || cfg.OIDC.ClientSecret == "" || cfg.OIDC.RedirectURL == "" {
			return Config{}, errors.New("MONARCH_OIDC_ISSUER requires client ID, client secret and redirect URL")
		}
		switch cfg.OIDC.DefaultRole {
		case "super_admin", "admin", "analyst", "viewer", "auditor":
		default:
			return Config{}, errors.New("MONARCH_OIDC_DEFAULT_ROLE must be a seeded role")
		}
	}

	origin, err := url.Parse(cfg.PublicOrigin)
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return Config{}, fmt.Errorf("MONARCH_PUBLIC_ORIGIN must be an absolute URL, got %q", cfg.PublicOrigin)
	}
	if cfg.Env == "production" && origin.Scheme != "https" {
		return Config{}, errors.New("MONARCH_PUBLIC_ORIGIN must use https in production")
	}
	if cfg.Env == "production" && !cfg.SecureCookies {
		return Config{}, errors.New("MONARCH_COOKIE_SECURE cannot be disabled in production")
	}

	return cfg, nil
}

func (c Config) IsDevelopment() bool {
	return c.Env == "development" || c.Env == "test"
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return value, nil
}

func getenvBool(key string, fallback bool) bool {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func getenvIntFallback(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("unknown log level %q", raw)
	}
}
