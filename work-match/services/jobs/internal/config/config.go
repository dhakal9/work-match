package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                int
	AppEnv              string
	DatabaseURL         string
	RedisURL            string
	JWTSecret           string
	QdrantURL           string
	QdrantAPIKey        string
	EmbeddingServiceURL string
	CORSAllowedOrigins  []string
}

func Load() (*Config, error) {
	cfg := &Config{}
	var errs []string

	cfg.Port = envInt("PORT", 8003)
	cfg.AppEnv = envStr("APP_ENV", "development")
	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL required")
	}
	cfg.RedisURL = envStr("REDIS_URL", "redis://localhost:6379/0")
	cfg.JWTSecret = os.Getenv("JWT_SECRET")
	if cfg.JWTSecret == "" {
		errs = append(errs, "JWT_SECRET required")
	}
	cfg.QdrantURL = envStr("QDRANT_URL", "http://localhost:6333")
	cfg.QdrantAPIKey = os.Getenv("QDRANT_API_KEY")
	cfg.EmbeddingServiceURL = envStr("EMBEDDING_SERVICE_URL", "http://embedding-service:8080")
	cfg.CORSAllowedOrigins = strings.Split(envStr("CORS_ALLOWED_ORIGINS", "http://localhost:3000"), ",")

	if len(errs) > 0 {
		return nil, fmt.Errorf("config: %s", strings.Join(errs, "; "))
	}
	return cfg, nil
}

func envStr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func envInt(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}
