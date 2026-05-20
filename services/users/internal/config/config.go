package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port               int
	AppEnv             string
	DatabaseURL        string
	RedisURL           string
	JWTSecret          string
	S3Endpoint         string
	S3AccessKey        string
	S3SecretKey        string
	S3Bucket           string
	S3Region           string
	S3PublicURL        string
	S3UsePathStyle     bool
	CORSAllowedOrigins []string
}

func Load() (*Config, error) {
	cfg := &Config{}
	var errs []string

	cfg.Port = envInt("PORT", 8002)
	cfg.AppEnv = envStr("APP_ENV", "development")

	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}
	cfg.RedisURL = os.Getenv("REDIS_URL")
	if cfg.RedisURL == "" {
		errs = append(errs, "REDIS_URL is required")
	}
	cfg.JWTSecret = os.Getenv("JWT_SECRET")
	if cfg.JWTSecret == "" {
		errs = append(errs, "JWT_SECRET is required")
	}

	cfg.S3Endpoint = os.Getenv("S3_ENDPOINT")
	cfg.S3AccessKey = envStr("S3_ACCESS_KEY", os.Getenv("R2_ACCESS_KEY_ID"))
	cfg.S3SecretKey = envStr("S3_SECRET_KEY", os.Getenv("R2_SECRET_ACCESS_KEY"))
	cfg.S3Bucket = envStr("S3_BUCKET", "work-match-documents")
	cfg.S3Region = envStr("S3_REGION", "ap-northeast-1")
	cfg.S3PublicURL = os.Getenv("R2_PUBLIC_URL")
	cfg.S3UsePathStyle = envBool("S3_USE_PATH_STYLE", false)

	cfg.CORSAllowedOrigins = strings.Split(envStr("CORS_ALLOWED_ORIGINS", "http://localhost:3000"), ",")

	if len(errs) > 0 {
		return nil, fmt.Errorf("config errors: %s", strings.Join(errs, "; "))
	}
	return cfg, nil
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
