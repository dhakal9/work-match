// Package main is the entry point for the Work Match Jobs Service.
// Handles job posting CRUD, hybrid search, and application management.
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

	"github.com/workmatch/jobs/internal/config"
	"github.com/workmatch/jobs/internal/handler"
	authmw "github.com/workmatch/jobs/internal/middleware/authmw"
	"github.com/workmatch/jobs/internal/repository"
	"github.com/workmatch/jobs/internal/search"
)

var BuildSHA = "dev"

func main() {
	logger, _ := buildLogger()
	defer logger.Sync() //nolint:errcheck

	logger.Info("Starting Work Match Jobs Service", zap.String("sha", BuildSHA))

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Config load failed", zap.Error(err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	dbPool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal("DB pool failed", zap.Error(err))
	}
	defer dbPool.Close()

	rdbOpts, _ := redis.ParseURL(cfg.RedisURL)
	rdb := redis.NewClient(rdbOpts)
	defer rdb.Close()

	// Qdrant vector search client
	vectorClient := search.NewQdrantClient(cfg.QdrantURL, cfg.QdrantAPIKey, logger)

	// Repositories
	jobRepo := repository.NewJobRepository(dbPool, logger)
	appRepo := repository.NewApplicationRepository(dbPool, logger)
	recRepo := repository.NewRecommendationRepository(dbPool, logger)

	// Search service (hybrid: PG full-text + Qdrant vector)
	searchSvc := search.NewHybridSearchService(jobRepo, vectorClient, cfg.EmbeddingServiceURL, logger)

	// Handlers
	jobHandler := handler.NewJobHandler(jobRepo, appRepo, recRepo, searchSvc, rdb, logger)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Request-ID"},
		AllowCredentials: true,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","service":"jobs","sha":"%s"}`, BuildSHA)
	})

	// Public routes (no auth)
	r.Route("/v1/jobs", func(r chi.Router) {
		r.Get("/search", jobHandler.Search)
		r.Get("/{id}", jobHandler.GetJob)
	})

	// Authenticated routes
	r.Group(func(r chi.Router) {
		r.Use(authmw.Authenticate(cfg.JWTSecret))

		r.Route("/v1/jobs", func(r chi.Router) {
			r.Post("/", jobHandler.CreateJob)
			r.Put("/{id}", jobHandler.UpdateJob)
			r.Delete("/{id}", jobHandler.DeleteJob)
			r.Post("/{id}/apply", jobHandler.ApplyToJob)
		})

		r.Route("/v1/applications", func(r chi.Router) {
			r.Get("/", jobHandler.ListMyApplications)
			r.Get("/{id}", jobHandler.GetApplication)
			r.Patch("/{id}/status", jobHandler.UpdateApplicationStatus)
		})

		r.Route("/v1/seekers/me/recommendations", func(r chi.Router) {
			r.Get("/", jobHandler.GetRecommendations)
		})

		r.Route("/v1/recruiters/jobs/{job_id}/candidates", func(r chi.Router) {
			r.Get("/", jobHandler.GetCandidatesForJob)
		})
	})

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("Jobs service listening", zap.Int("port", cfg.Port))
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel2 := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel2()
	srv.Shutdown(shutdownCtx) //nolint:errcheck
	logger.Info("Jobs service stopped")
}

func buildLogger() (*zap.Logger, error) {
	if os.Getenv("APP_ENV") == "production" {
		return zap.NewProduction()
	}
	return zap.NewDevelopment()
}
