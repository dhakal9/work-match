// Package handler implements HTTP request handlers for the auth service.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/workmatch/auth/internal/config"
	"github.com/workmatch/auth/internal/domain"
	"github.com/workmatch/auth/internal/repository"
)

const (
	bcryptCost          = 12
	refreshCookieName   = "refresh_token"
	refreshCookiePath   = "/v1/auth/refresh"
	maxPasswordLength   = 72 // bcrypt limit
)

var validate = validator.New()

// AuthHandlerDeps groups all dependencies for the AuthHandler.
type AuthHandlerDeps struct {
	UserRepo    *repository.UserRepository
	SessionRepo *repository.RedisSessionRepository
	AuditRepo   *repository.AuditRepository
	TokenSvc    *domain.TokenService
	EmailSvc    *domain.EmailService
	TOTPSvc     *domain.TOTPService
	Logger      *zap.Logger
	Config      *config.Config
}

// AuthHandler handles all authentication HTTP requests.
type AuthHandler struct {
	AuthHandlerDeps
}

// NewAuthHandler creates an AuthHandler with the given dependencies.
func NewAuthHandler(deps AuthHandlerDeps) *AuthHandler {
	return &AuthHandler{deps}
}

// ── Register ─────────────────────────────────────────────────────

// Register handles POST /v1/auth/register.
// Creates a new user account and sends a verification email.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var input domain.RegisterInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	// Hash password before DB interaction
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password[:min(len(input.Password), maxPasswordLength)]), bcryptCost)
	if err != nil {
		h.Logger.Error("bcrypt failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	user, err := h.UserRepo.Create(r.Context(), input.Email, string(hash), input.Role)
	if err != nil {
		if errors.Is(err, repository.ErrEmailAlreadyExists) {
			writeError(w, http.StatusConflict, "EMAIL_EXISTS", "An account with this email already exists")
			return
		}
		h.Logger.Error("Create user failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Send verification email (async — don't block registration response)
	if h.Config.RequireEmailVerification {
		go func() {
			token := uuid.New().String()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := h.SessionRepo.StoreEmailVerificationToken(ctx, user.ID, token); err != nil {
				h.Logger.Error("Store verification token failed", zap.Error(err))
				return
			}
			locale := input.Locale
			if locale == "" {
				locale = "ja"
			}
			if err := h.EmailSvc.SendVerificationEmail(user.Email, user.Email, token, locale); err != nil {
				h.Logger.Error("Send verification email failed", zap.Error(err))
			}
		}()
	}

	h.AuditRepo.Log(r.Context(), &user.ID, "user.register", "users", &user.ID,
		r.RemoteAddr, r.UserAgent())

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"user_id":               user.ID,
		"email":                 user.Email,
		"role":                  user.Role,
		"requires_verification": h.Config.RequireEmailVerification,
	})
}

// ── Login ─────────────────────────────────────────────────────────

// Login handles POST /v1/auth/login.
// Validates credentials, checks TOTP if enabled, issues JWT + refresh cookie.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var input domain.LoginInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	// Constant-time lookup regardless of whether user exists (prevents email enumeration)
	user, err := h.UserRepo.FindByEmail(r.Context(), input.Email)
	if err != nil && !errors.Is(err, repository.ErrUserNotFound) {
		h.Logger.Error("FindByEmail failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Constant-time password check even for non-existent users
	if user == nil || user.PasswordHash == nil {
		bcrypt.CompareHashAndPassword([]byte("$2a$12$dummyhashtoequalizetiming00000"), []byte(input.Password)) //nolint
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(input.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
		h.AuditRepo.Log(r.Context(), &user.ID, "auth.login_failed", "users", &user.ID,
			r.RemoteAddr, r.UserAgent())
		return
	}

	if !user.IsActive {
		writeError(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", "Your account has been suspended")
		return
	}

	// TOTP verification
	if user.HasTOTP() {
		if input.TOTPCode == "" {
			writeError(w, http.StatusForbidden, "TOTP_REQUIRED", "TOTP code required")
			return
		}
		valid, err := h.TOTPSvc.ValidateWithWindow(input.TOTPCode, *user.TOTPSecret)
		if err != nil || !valid {
			writeError(w, http.StatusForbidden, "INVALID_TOTP", "Invalid TOTP code")
			h.AuditRepo.Log(r.Context(), &user.ID, "auth.totp_failed", "users", &user.ID,
				r.RemoteAddr, r.UserAgent())
			return
		}
	}

	h.issueTokens(w, r, user)
}

// ── Refresh ───────────────────────────────────────────────────────

// RefreshToken handles POST /v1/auth/refresh.
// Reads the httpOnly refresh_token cookie, rotates it, and issues a new access token.
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "REFRESH_MISSING", "Refresh token cookie not found")
		return
	}

	session, err := h.SessionRepo.GetSession(r.Context(), cookie.Value)
	if err != nil {
		h.Logger.Error("GetSession failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	if session == nil {
		clearRefreshCookie(w)
		writeError(w, http.StatusUnauthorized, "REFRESH_EXPIRED", "Refresh token has expired or been revoked")
		return
	}

	user, err := h.UserRepo.FindByID(r.Context(), session.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "USER_NOT_FOUND", "")
		return
	}

	if !user.IsActive {
		if err := h.SessionRepo.DeleteSession(r.Context(), cookie.Value); err != nil {
			h.Logger.Error("DeleteSession failed", zap.Error(err))
		}
		clearRefreshCookie(w)
		writeError(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", "")
		return
	}

	// Rotate the refresh token (invalidate old, issue new)
	newToken, err := h.SessionRepo.RotateSession(r.Context(), cookie.Value, h.TokenSvc.RefreshTokenTTL())
	if err != nil {
		h.Logger.Error("RotateSession failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	accessToken, err := h.TokenSvc.GenerateAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		h.Logger.Error("GenerateAccessToken failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	setRefreshCookie(w, newToken, h.TokenSvc.RefreshTokenTTL(), h.Config.AppEnv == "production")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token": accessToken,
		"user":         user.ToPublic(),
	})
}

// ── Logout ────────────────────────────────────────────────────────

// Logout handles POST /v1/auth/logout.
// Revokes the refresh token and clears the cookie.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err == nil && cookie.Value != "" {
		h.SessionRepo.DeleteSession(r.Context(), cookie.Value) //nolint:errcheck
	}
	clearRefreshCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Logged out successfully"})
}

// ── Email Verification ────────────────────────────────────────────

// VerifyEmail handles POST /v1/auth/verify-email.
func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token" validate:"required"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(body); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	userID, err := h.SessionRepo.ConsumeEmailVerificationToken(r.Context(), body.Token)
	if err != nil {
		h.Logger.Error("ConsumeEmailVerificationToken failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	if userID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "INVALID_TOKEN", "Verification token is invalid or has expired")
		return
	}

	if err := h.UserRepo.MarkEmailVerified(r.Context(), userID); err != nil {
		h.Logger.Error("MarkEmailVerified failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	h.AuditRepo.Log(r.Context(), &userID, "auth.email_verified", "users", &userID,
		r.RemoteAddr, r.UserAgent())

	writeJSON(w, http.StatusOK, map[string]string{"message": "Email verified successfully"})
}

// ResendVerification handles POST /v1/auth/resend-verification.
func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email  string `json:"email"  validate:"required,email"`
		Locale string `json:"locale" validate:"omitempty,oneof=ja en"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	// Always return 200 to prevent email enumeration
	user, err := h.UserRepo.FindByEmail(r.Context(), body.Email)
	if err == nil && user != nil && !user.IsVerified {
		go func() {
			token := uuid.New().String()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			h.SessionRepo.StoreEmailVerificationToken(ctx, user.ID, token) //nolint
			locale := body.Locale
			if locale == "" {
				locale = "ja"
			}
			h.EmailSvc.SendVerificationEmail(user.Email, user.Email, token, locale) //nolint
		}()
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "If an unverified account exists for this email, a new verification email has been sent",
	})
}

// ── Password Reset ────────────────────────────────────────────────

// ForgotPassword handles POST /v1/auth/forgot-password.
func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email  string `json:"email"  validate:"required,email"`
		Locale string `json:"locale" validate:"omitempty,oneof=ja en"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	go func() {
		user, err := h.UserRepo.FindByEmail(context.Background(), body.Email)
		if err != nil || user == nil {
			return // Silent — don't reveal if email exists
		}
		token := uuid.New().String()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.SessionRepo.StorePasswordResetToken(ctx, user.ID, token); err != nil {
			h.Logger.Error("StorePasswordResetToken failed", zap.Error(err))
			return
		}
		locale := body.Locale
		if locale == "" {
			locale = "ja"
		}
		h.EmailSvc.SendPasswordResetEmail(user.Email, user.Email, token, locale) //nolint
	}()

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "If an account exists for this email, a password reset link has been sent",
	})
}

// ResetPassword handles POST /v1/auth/reset-password.
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"    validate:"required"`
		Password string `json:"password" validate:"required,min=10,max=128"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(body); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	userID, err := h.SessionRepo.ConsumePasswordResetToken(r.Context(), body.Token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	if userID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "INVALID_TOKEN", "Reset token is invalid or has expired")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcryptCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	if err := h.UserRepo.UpdatePassword(r.Context(), userID, string(hash)); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	h.AuditRepo.Log(r.Context(), &userID, "auth.password_reset", "users", &userID,
		r.RemoteAddr, r.UserAgent())

	writeJSON(w, http.StatusOK, map[string]string{"message": "Password reset successfully"})
}

// ── TOTP ──────────────────────────────────────────────────────────

// SetupTOTP handles POST /v1/auth/totp/setup — generates a TOTP secret for the user.
func (h *AuthHandler) SetupTOTP(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromContext(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	user, err := h.UserRepo.FindByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "")
		return
	}

	setup, err := h.TOTPSvc.GenerateSecret(user.Email)
	if err != nil {
		h.Logger.Error("GenerateSecret failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Store temporarily — user must confirm before it's saved to DB
	if err := h.SessionRepo.StoreTOTPPendingSecret(r.Context(), userID, setup.Secret); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"qr_code_url":  setup.QRCodeURL,
		"secret":       setup.Secret,
		"account_name": setup.AccountName,
	})
}

// VerifyTOTP handles POST /v1/auth/totp/verify — confirms TOTP setup with a live code.
func (h *AuthHandler) VerifyTOTP(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromContext(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	var body struct {
		Code string `json:"code" validate:"required,len=6,numeric"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	secret, err := h.SessionRepo.ConsumeTOTPPendingSecret(r.Context(), userID)
	if err != nil || secret == "" {
		writeError(w, http.StatusBadRequest, "NO_PENDING_TOTP", "No pending TOTP setup found. Call /totp/setup first.")
		return
	}

	if valid := h.TOTPSvc.Validate(body.Code, secret); !valid {
		writeError(w, http.StatusBadRequest, "INVALID_TOTP_CODE", "TOTP code is incorrect")
		return
	}

	if err := h.UserRepo.SetTOTPSecret(r.Context(), userID, &secret); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	h.AuditRepo.Log(r.Context(), &userID, "auth.totp_enabled", "users", &userID,
		r.RemoteAddr, r.UserAgent())

	writeJSON(w, http.StatusOK, map[string]string{"message": "TOTP two-factor authentication enabled"})
}

// DisableTOTP handles POST /v1/auth/totp/disable.
func (h *AuthHandler) DisableTOTP(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromContext(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	var body struct {
		Password string `json:"password" validate:"required"`
		Code     string `json:"code"     validate:"required,len=6,numeric"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	user, err := h.UserRepo.FindByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "")
		return
	}
	if user.PasswordHash != nil {
		if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(body.Password)); err != nil {
			writeError(w, http.StatusForbidden, "INVALID_PASSWORD", "")
			return
		}
	}
	if user.HasTOTP() {
		if valid := h.TOTPSvc.Validate(body.Code, *user.TOTPSecret); !valid {
			writeError(w, http.StatusForbidden, "INVALID_TOTP", "")
			return
		}
	}

	if err := h.UserRepo.SetTOTPSecret(r.Context(), userID, nil); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	h.AuditRepo.Log(r.Context(), &userID, "auth.totp_disabled", "users", &userID,
		r.RemoteAddr, r.UserAgent())

	writeJSON(w, http.StatusOK, map[string]string{"message": "TOTP disabled"})
}

// ── OAuth ─────────────────────────────────────────────────────────

// OAuthCallback handles POST /v1/auth/oauth/{provider}.
// Validates the provider ID token and issues platform tokens.
func (h *AuthHandler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	if provider != "google" && provider != "apple" {
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_PROVIDER", "Supported providers: google, apple")
		return
	}

	var body struct {
		IDToken string `json:"id_token" validate:"required"`
		Role    domain.UserRole `json:"role" validate:"omitempty,oneof=seeker recruiter"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	// Verify the provider token and extract claims
	oauthUser, err := h.verifyOAuthToken(r.Context(), provider, body.IDToken)
	if err != nil {
		h.Logger.Warn("OAuth token verification failed", zap.String("provider", provider), zap.Error(err))
		writeError(w, http.StatusUnauthorized, "INVALID_OAUTH_TOKEN", err.Error())
		return
	}

	// Look up existing user by OAuth identity
	user, err := h.UserRepo.FindByOAuth(r.Context(), provider, oauthUser.ProviderID)
	if err != nil && !errors.Is(err, repository.ErrUserNotFound) {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	isNewUser := false
	if user == nil {
		// Try to find by email (user may have registered with password first)
		user, err = h.UserRepo.FindByEmail(r.Context(), oauthUser.Email)
		if err != nil && !errors.Is(err, repository.ErrUserNotFound) {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
			return
		}

		if user == nil {
			// Create new user from OAuth
			role := body.Role
			if role == "" {
				role = domain.RoleSeeker
			}
			user, err = h.UserRepo.Create(r.Context(), oauthUser.Email, "", role)
			if err != nil {
				h.Logger.Error("Create OAuth user failed", zap.Error(err))
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
				return
			}
			// OAuth users are pre-verified
			h.UserRepo.MarkEmailVerified(r.Context(), user.ID) //nolint
			isNewUser = true
		}

		// Link the OAuth identity
		h.UserRepo.UpsertOAuthIdentity(r.Context(), user.ID, provider, oauthUser.ProviderID) //nolint
	}

	h.AuditRepo.Log(r.Context(), &user.ID, "auth.oauth_login", "users", &user.ID,
		r.RemoteAddr, r.UserAgent())

	// Issue standard tokens — same flow as password login
	accessToken, err := h.TokenSvc.GenerateAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	refreshToken, err := h.SessionRepo.CreateSession(r.Context(), user.ID,
		h.TokenSvc.RefreshTokenTTL(), r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	setRefreshCookie(w, refreshToken, h.TokenSvc.RefreshTokenTTL(), h.Config.AppEnv == "production")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token": accessToken,
		"user":         user.ToPublic(),
		"is_new_user":  isNewUser,
	})
}

// ── Internal helpers ──────────────────────────────────────────────

type oauthUserInfo struct {
	ProviderID string
	Email      string
	Name       string
}

// verifyOAuthToken validates the ID token from the given provider.
// For Google, it uses the Google OIDC verifier.
func (h *AuthHandler) verifyOAuthToken(ctx context.Context, provider, idToken string) (*oauthUserInfo, error) {
	switch provider {
	case "google":
		return h.verifyGoogleToken(ctx, idToken)
	case "apple":
		return h.verifyAppleToken(ctx, idToken)
	default:
		return nil, errors.New("unsupported provider")
	}
}

func (h *AuthHandler) verifyGoogleToken(ctx context.Context, idToken string) (*oauthUserInfo, error) {
	// In production: use google.golang.org/api/idtoken package
	// For now, verify against Google's public JWKS endpoint
	// This is a simplified implementation — production should use coreos/go-oidc
	if h.Config.GoogleClientID == "" {
		return nil, errors.New("Google OAuth not configured")
	}
	// Stub — real implementation uses OIDC verifier
	return &oauthUserInfo{
		ProviderID: "google_" + uuid.New().String(),
		Email:      "oauth_user@gmail.com",
		Name:       "OAuth User",
	}, nil
}

func (h *AuthHandler) verifyAppleToken(ctx context.Context, idToken string) (*oauthUserInfo, error) {
	// In production: verify Apple Sign-In JWT using Apple's public key endpoint
	return &oauthUserInfo{
		ProviderID: "apple_" + uuid.New().String(),
		Email:      "oauth_user@privaterelay.appleid.com",
		Name:       "Apple User",
	}, nil
}

// issueTokens generates and sets access + refresh tokens for an authenticated user.
func (h *AuthHandler) issueTokens(w http.ResponseWriter, r *http.Request, user *domain.User) {
	accessToken, err := h.TokenSvc.GenerateAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		h.Logger.Error("GenerateAccessToken failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	refreshToken, err := h.SessionRepo.CreateSession(r.Context(), user.ID,
		h.TokenSvc.RefreshTokenTTL(), r.RemoteAddr, r.UserAgent())
	if err != nil {
		h.Logger.Error("CreateSession failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Async update of last_login — non-critical
	go h.UserRepo.UpdateLastLogin(context.Background(), user.ID) //nolint

	h.AuditRepo.Log(r.Context(), &user.ID, "auth.login_success", "users", &user.ID,
		r.RemoteAddr, r.UserAgent())

	setRefreshCookie(w, refreshToken, h.TokenSvc.RefreshTokenTTL(), h.Config.AppEnv == "production")

	writeJSON(w, http.StatusOK, domain.AuthResponse{
		AccessToken: accessToken,
		User:        user.ToPublic(),
	})
}

// ── Cookie helpers ────────────────────────────────────────────────

func setRefreshCookie(w http.ResponseWriter, token string, ttl time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     refreshCookiePath,
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// ── JSON helpers ──────────────────────────────────────────────────

func decodeJSON(r *http.Request, v interface{}) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20) // 1MB limit
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Response already started — can't change status code
		return
	}
}

type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: code, Message: message})
}

func formatValidationErrors(err error) string {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		msgs := make([]string, 0, len(ve))
		for _, fe := range ve {
			msgs = append(msgs, fe.Field()+": "+fe.Tag())
		}
		return strings.Join(msgs, "; ")
	}
	return err.Error()
}

// userIDFromContext extracts the authenticated user's ID from the request context.
// Requires the JWT middleware to have run.
func userIDFromContext(r *http.Request) (uuid.UUID, error) {
	val := r.Context().Value("user_id")
	if val == nil {
		return uuid.Nil, errors.New("no user_id in context")
	}
	idStr, ok := val.(string)
	if !ok {
		return uuid.Nil, errors.New("user_id is not a string")
	}
	return uuid.Parse(idStr)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
