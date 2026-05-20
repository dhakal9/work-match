// Package main is the entry point for the Work Match Notifications Service.
// Handles push, email, and SMS notification delivery.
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
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/notifications/internal/provider"
	"github.com/workmatch/notifications/internal/worker"
)

var BuildSHA = "dev"

func main() {
	logger, _ := buildLogger()
	defer logger.Sync() //nolint:errcheck

	logger.Info("Starting Work Match Notifications Service", zap.String("sha", BuildSHA))

	port := envStr("PORT", "8004")
	redisURL := envStr("REDIS_URL", "redis://localhost:6379/0")

	rdbOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		logger.Fatal("Invalid Redis URL", zap.Error(err))
	}
	rdb := redis.NewClient(rdbOpts)

	emailProvider := provider.NewEmailProvider(
		os.Getenv("SENDGRID_API_KEY"),
		envStr("EMAIL_FROM", "noreply@workmatch.jp"),
		envStr("EMAIL_FROM_NAME", "Work Match"),
		logger,
	)
	smsProvider := provider.NewSMSProvider(
		os.Getenv("TWILIO_ACCOUNT_SID"),
		os.Getenv("TWILIO_AUTH_TOKEN"),
		os.Getenv("TWILIO_PHONE_NUMBER"),
		logger,
	)
	pushProvider := provider.NewPushProvider(
		os.Getenv("FCM_PROJECT_ID"),
		os.Getenv("FCM_SERVER_KEY"),
		logger,
	)

	// Start background workers consuming from Redis queues
	notifWorker := worker.NewNotificationWorker(rdb, emailProvider, smsProvider, pushProvider, logger)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go notifWorker.Run(ctx)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","service":"notifications","sha":"%s"}`, BuildSHA)
	})

	// Internal API for other services to enqueue notifications
	r.Post("/v1/internal/notify", notifWorker.HandleHTTPNotify)

	srv := &http.Server{
		Addr:        ":" + port,
		Handler:     r,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("Notifications service listening", zap.String("port", port))
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	cancel()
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
