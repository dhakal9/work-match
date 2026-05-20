// Package main is the entry point for the Work Match Chat Service.
// Provides real-time WebSocket messaging between seekers and recruiters.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/chat/internal/repository"
	"github.com/workmatch/chat/internal/ws"
)

var BuildSHA = "dev"

func main() {
	logger, _ := buildLogger()
	defer logger.Sync() //nolint:errcheck

	port := envStr("PORT", "8005")
	dbURL := os.Getenv("DATABASE_URL")
	redisURL := envStr("REDIS_URL", "redis://localhost:6379/0")
	jwtSecret := os.Getenv("JWT_SECRET")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	dbPool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		logger.Fatal("DB pool failed", zap.Error(err))
	}
	defer dbPool.Close()

	rdbOpts, _ := redis.ParseURL(redisURL)
	rdb := redis.NewClient(rdbOpts)
	defer rdb.Close()

	msgRepo := repository.NewMessageRepository(dbPool, logger)
	hub := ws.NewHub(rdb, msgRepo, logger)
	go hub.Run()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: true,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","service":"chat","sha":"%s"}`, BuildSHA)
	})

	r.Get("/v1/conversations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"conversations":[]}`)
	})

	r.Get("/v1/conversations/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		convID := chi.URLParam(r, "id")
		msgs, _ := msgRepo.ListByConversation(r.Context(), convID, 50)
		w.Header().Set("Content-Type", "application/json")
		data, _ := msgs.MarshalJSON()
		w.Write(data) //nolint:errcheck
	})

	// WebSocket endpoint — auth via ?token= query param
	r.Get("/v1/ws/chat", func(w http.ResponseWriter, r *http.Request) {
		hub.ServeWS(w, r, jwtSecret)
	})

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("Chat service listening", zap.String("port", port))
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
	defer c()
	srv.Shutdown(shutdownCtx) //nolint:errcheck
}

func buildLogger() (*zap.Logger, error) {
	if os.Getenv("APP_ENV") == "production" {
		return zap.NewProduction()
	}
	return zap.NewDevelopment()
}

func envStr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
