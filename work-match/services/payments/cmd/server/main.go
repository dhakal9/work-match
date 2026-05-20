// Package main is the entry point for the Work Match Payments Service.
// Handles Stripe subscription management for recruiter tiers.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/checkout/session"
	"github.com/stripe/stripe-go/v78/webhook"
	"go.uber.org/zap"
)

var BuildSHA = "dev"

// Subscription tier → Stripe price ID mapping.
var tierPriceIDs = map[string]string{
	"starter":      "price_starter",
	"professional": "price_professional",
	"enterprise":   "price_enterprise",
}

func main() {
	logger, _ := buildLogger()
	defer logger.Sync() //nolint:errcheck

	port := envStr("PORT", "8006")
	stripe.Key = os.Getenv("STRIPE_SECRET_KEY")
	webhookSecret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	appURL := envStr("NEXT_PUBLIC_APP_URL", "http://localhost:3000")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		logger.Fatal("DB pool failed", zap.Error(err))
	}
	defer dbPool.Close()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","service":"payments","sha":"%s"}`, BuildSHA)
	})

	// Create a Stripe Checkout session for a subscription tier
	r.Post("/v1/subscriptions/checkout", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tier      string `json:"tier"`
			CompanyID string `json:"company_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		priceID, ok := tierPriceIDs[body.Tier]
		if !ok {
			http.Error(w, `{"error":"INVALID_TIER"}`, http.StatusBadRequest)
			return
		}

		params := &stripe.CheckoutSessionParams{
			Mode: stripe.String(string(stripe.CheckoutSessionModeSubscription)),
			LineItems: []*stripe.CheckoutSessionLineItemParams{
				{Price: stripe.String(priceID), Quantity: stripe.Int64(1)},
			},
			SuccessURL: stripe.String(appURL + "/recruiter/billing/success?session_id={CHECKOUT_SESSION_ID}"),
			CancelURL:  stripe.String(appURL + "/recruiter/billing/cancelled"),
			Metadata:   map[string]string{"company_id": body.CompanyID, "tier": body.Tier},
		}

		s, err := session.New(params)
		if err != nil {
			logger.Error("Stripe session create failed", zap.Error(err))
			http.Error(w, `{"error":"STRIPE_ERROR"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"checkout_url": s.URL}) //nolint:errcheck
	})

	// Stripe webhook receiver
	r.Post("/v1/webhooks/stripe", func(w http.ResponseWriter, r *http.Request) {
		const maxBodyBytes = int64(65536)
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

		payload, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}

		event, err := webhook.ConstructEvent(payload, r.Header.Get("Stripe-Signature"), webhookSecret)
		if err != nil {
			logger.Warn("Stripe webhook signature invalid", zap.Error(err))
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}

		logger.Info("Stripe webhook received", zap.String("type", string(event.Type)))

		switch event.Type {
		case "checkout.session.completed":
			// In production: update companies.subscription_tier in DB
			logger.Info("Checkout completed — subscription activated")
		case "customer.subscription.deleted":
			// In production: downgrade company to free tier
			logger.Info("Subscription cancelled — downgrading company")
		case "invoice.payment_failed":
			// In production: notify company of failed payment
			logger.Info("Invoice payment failed")
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"received":true}`)) //nolint:errcheck
	})

	srv := &http.Server{
		Addr:        ":" + port,
		Handler:     r,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("Payments service listening", zap.String("port", port))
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
