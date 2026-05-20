// Package main is the entry point for the Work Match Users Service.
// Handles seeker profiles, recruiter profiles, company management, and document uploads.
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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	appcfg "github.com/workmatch/users/internal/config"
	"github.com/workmatch/users/internal/handler"
	"github.com/workmatch/users/internal/middleware/authmw"
	"github.com/workmatch/users/internal/repository"
	"github.com/workmatch/users/internal/storage"
)

var BuildSHA = "dev"

func main() {
	logger, _ := buildLogger()
	defer logger.Sync() //nolint:errcheck

	logger.Info("Starting Work Match Users Service", zap.String("sha", BuildSHA))

	cfg, err := appcfg.Load()
	if err != nil {
		logger.Fatal("Config load failed", zap.Error(err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// ── PostgreSQL ────────────────────────────────────────────────
	dbPool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal("DB pool failed", zap.Error(err))
	}
	defer dbPool.Close()
	if err := dbPool.Ping(ctx); err != nil {
		logger.Fatal("DB ping failed", zap.Error(err))
	}

	// ── Redis ─────────────────────────────────────────────────────
	rdbOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		logger.Fatal("Invalid Redis URL", zap.Error(err))
	}
	rdb := redis.NewClient(rdbOpts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		logger.Fatal("Redis ping failed", zap.Error(err))
	}
	defer rdb.Close()

	// ── S3 / MinIO client ─────────────────────────────────────────
	s3Client, err := buildS3Client(ctx, cfg)
	if err != nil {
		logger.Fatal("S3 client build failed", zap.Error(err))
	}

	// ── Repositories & services ───────────────────────────────────
	seekerRepo := repository.NewSeekerRepository(dbPool, logger)
	companyRepo := repository.NewCompanyRepository(dbPool, logger)
	docRepo := repository.NewDocumentRepository(dbPool, logger)
	storeSvc := storage.NewS3StorageService(s3Client, cfg.S3Bucket, cfg.S3PublicURL, logger)

	// ── Handlers ──────────────────────────────────────────────────
	seekerHandler := handler.NewSeekerHandler(seekerRepo, docRepo, storeSvc, rdb, logger)
	recruiterHandler := handler.NewRecruiterHandler(companyRepo, logger)
	adminHandler := handler.NewAdminHandler(seekerRepo, companyRepo, logger)

	// ── Router ────────────────────────────────────────────────────
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Request-ID"},
		AllowCredentials: true,
	}))

	r.Get("/health", healthHandler(BuildSHA))

	// All routes below require a valid JWT
	r.Group(func(r chi.Router) {
		r.Use(authmw.Authenticate(cfg.JWTSecret))

		// Seeker profile routes
		r.Route("/v1/seekers", func(r chi.Router) {
			r.Get("/me", seekerHandler.GetMyProfile)
			r.Put("/me", seekerHandler.UpdateMyProfile)
			r.Post("/me/experiences", seekerHandler.AddExperience)
			r.Put("/me/experiences/{id}", seekerHandler.UpdateExperience)
			r.Delete("/me/experiences/{id}", seekerHandler.DeleteExperience)
			r.Post("/me/education", seekerHandler.AddEducation)
			r.Put("/me/education/{id}", seekerHandler.UpdateEducation)
			r.Delete("/me/education/{id}", seekerHandler.DeleteEducation)
			r.Post("/me/certifications", seekerHandler.AddCertification)
			r.Delete("/me/certifications/{id}", seekerHandler.DeleteCertification)
			r.Post("/me/documents", seekerHandler.UploadDocument)
			r.Get("/me/documents", seekerHandler.ListDocuments)
			r.Delete("/me/documents/{id}", seekerHandler.DeleteDocument)
			// Public seeker profile (for recruiters)
			r.Get("/{id}", seekerHandler.GetPublicProfile)
		})

		// Recruiter / Company routes
		r.Route("/v1/companies", func(r chi.Router) {
			r.Post("/", recruiterHandler.CreateCompany)
			r.Get("/{id}", recruiterHandler.GetCompany)
			r.Put("/{id}", recruiterHandler.UpdateCompany)
			r.Post("/{id}/members", recruiterHandler.InviteMember)
		})

		r.Route("/v1/recruiters", func(r chi.Router) {
			r.Get("/me", recruiterHandler.GetMyProfile)
			r.Put("/me", recruiterHandler.UpdateMyProfile)
		})

		// Admin routes
		r.Route("/v1/admin", func(r chi.Router) {
			r.Use(authmw.RequireRole("admin"))
			r.Get("/users", adminHandler.ListUsers)
			r.Post("/users/{id}/suspend", adminHandler.SuspendUser)
			r.Post("/users/{id}/unsuspend", adminHandler.UnsuspendUser)
			r.Get("/companies", adminHandler.ListCompanies)
			r.Post("/companies/{id}/verify", adminHandler.VerifyCompany)
		})
	})

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("Users service listening", zap.Int("port", cfg.Port))
		serverErrors <- srv.ListenAndServe()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server error", zap.Error(err))
		}
	case sig := <-quit:
		logger.Info("Shutting down", zap.String("signal", sig.String()))
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()
		srv.Shutdown(shutdownCtx) //nolint:errcheck
	}
}

func buildS3Client(ctx context.Context, cfg *appcfg.Config) (*s3.Client, error) {
	customResolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		if cfg.S3Endpoint != "" {
			return aws.Endpoint{
				URL:               cfg.S3Endpoint,
				SigningRegion:     cfg.S3Region,
				HostnameImmutable: true,
			}, nil
		}
		return aws.Endpoint{}, &aws.EndpointNotFoundError{}
	})

	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.S3Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.S3AccessKey, cfg.S3SecretKey, "",
		)),
		config.WithEndpointResolverWithOptions(customResolver),
	)
	if err != nil {
		return nil, err
	}

	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.S3UsePathStyle
	}), nil
}

func healthHandler(sha string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","service":"users","sha":"%s"}`, sha)
	}
}

func buildLogger() (*zap.Logger, error) {
	if os.Getenv("APP_ENV") == "production" {
		return zap.NewProduction()
	}
	return zap.NewDevelopment()
}
