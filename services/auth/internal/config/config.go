// Package config loads and validates the auth service configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all configuration for the auth service.
type Config struct {
	// Server
	Port int
	AppEnv string

	// Database
	DatabaseURL string

	// Redis
	RedisURL string

	// JWT
	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	// TOTP
	TOTPIssuer string

	// OAuth
	GoogleClientID     string
	GoogleClientSecret string

	// Email
	SendGridAPIKey string
	EmailFrom      string
	EmailFromName  string

	// CORS
	CORSAllowedOrigins []string

	// Feature flags
	RequireEmailVerification bool
}

// Load reads environment variables and returns a validated Config.
// Returns an error if any required variable is missing.
func Load() (*Config, error) {
	cfg := &Config{}
	var errs []string

	// Server
	cfg.Port = envInt("PORT", 8001)
	cfg.AppEnv = envStr("APP_ENV", "development")

	// Required: Database
	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}

	// Required: Redis
	cfg.RedisURL = os.Getenv("REDIS_URL")
	if cfg.RedisURL == "" {
		errs = append(errs, "REDIS_URL is required")
	}

	// Required: JWT secret
	cfg.JWTSecret = os.Getenv("JWT_SECRET")
	if cfg.JWTSecret == "" {
		errs = append(errs, "JWT_SECRET is required")
	}
	if len(cfg.JWTSecret) < 32 {
		errs = append(errs, "JWT_SECRET must be at least 32 characters")
	}

	// JWT TTLs
	var err error
	cfg.AccessTokenTTL, err = time.ParseDuration(envStr("JWT_ACCESS_TOKEN_TTL", "15m"))
	if err != nil {
		errs = append(errs, "JWT_ACCESS_TOKEN_TTL is invalid duration")
	}
	cfg.RefreshTokenTTL, err = time.ParseDuration(envStr("JWT_REFRESH_TOKEN_TTL", "168h"))
	if err != nil {
		errs = append(errs, "JWT_REFRESH_TOKEN_TTL is invalid duration")
	}

	// TOTP
	cfg.TOTPIssuer = envStr("TOTP_ISSUER", "WorkMatch")

	// OAuth (optional in dev)
	cfg.GoogleClientID = os.Getenv("GOOGLE_CLIENT_ID")
	cfg.GoogleClientSecret = os.Getenv("GOOGLE_CLIENT_SECRET")

	// Email
	cfg.SendGridAPIKey = os.Getenv("SENDGRID_API_KEY")
	cfg.EmailFrom = envStr("EMAIL_FROM", "noreply@workmatch.jp")
	cfg.EmailFromName = envStr("EMAIL_FROM_NAME", "Work Match")

	// CORS
	originsRaw := envStr("CORS_ALLOWED_ORIGINS", "http://localhost:3000")
	cfg.CORSAllowedOrigins = strings.Split(originsRaw, ",")

	// Feature flags
	cfg.RequireEmailVerification = envBool("REQUIRE_EMAIL_VERIFICATION", cfg.AppEnv == "production")

	if len(errs) > 0 {
		return nil, fmt.Errorf("configuration errors:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return cfg, nil
}

func envStr(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func envInt(key string, defaultValue int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultValue
}

func envBool(key string, defaultValue bool) bool {
	if v := os.Getenv(key); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return defaultValue
}
