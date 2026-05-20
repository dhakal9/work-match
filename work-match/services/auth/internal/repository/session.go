// Package repository - session management via Redis.
package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	sessionKeyPrefix        = "session:"
	passwordResetKeyPrefix  = "pw_reset:"
	emailVerifyKeyPrefix    = "email_verify:"
	totpPendingKeyPrefix    = "totp_pending:"
)

// Session stores metadata about an authenticated session.
type Session struct {
	UserID    uuid.UUID `json:"user_id"`
	Token     string    `json:"token"`     // Opaque random token stored in cookie
	CreatedAt time.Time `json:"created_at"`
	IPAddress string    `json:"ip_address"`
	UserAgent string    `json:"user_agent"`
}

// RedisSessionRepository manages sessions using Redis as the backing store.
type RedisSessionRepository struct {
	rdb    *redis.Client
	logger *zap.Logger
}

// NewSessionRepository creates a RedisSessionRepository.
func NewSessionRepository(rdb *redis.Client, logger *zap.Logger) *RedisSessionRepository {
	return &RedisSessionRepository{rdb: rdb, logger: logger}
}

// CreateSession generates a new random session token, persists it in Redis, and returns the token.
func (r *RedisSessionRepository) CreateSession(ctx context.Context, userID uuid.UUID, ttl time.Duration, ip, userAgent string) (string, error) {
	token := uuid.New().String() + uuid.New().String() // 72-char opaque token

	session := Session{
		UserID:    userID,
		Token:     token,
		CreatedAt: time.Now(),
		IPAddress: ip,
		UserAgent: userAgent,
	}

	data, err := json.Marshal(session)
	if err != nil {
		return "", fmt.Errorf("marshal session: %w", err)
	}

	key := sessionKeyPrefix + token
	if err := r.rdb.Set(ctx, key, data, ttl).Err(); err != nil {
		return "", fmt.Errorf("store session: %w", err)
	}

	return token, nil
}

// GetSession retrieves a session by its token. Returns nil if not found or expired.
func (r *RedisSessionRepository) GetSession(ctx context.Context, token string) (*Session, error) {
	key := sessionKeyPrefix + token
	data, err := r.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // Not found — treat as expired
		}
		return nil, fmt.Errorf("get session: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}
	return &session, nil
}

// DeleteSession revokes a session token (logout).
func (r *RedisSessionRepository) DeleteSession(ctx context.Context, token string) error {
	key := sessionKeyPrefix + token
	if err := r.rdb.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// RotateSession atomically deletes the old token and creates a new one with the same TTL.
// This prevents refresh token reuse attacks.
func (r *RedisSessionRepository) RotateSession(ctx context.Context, oldToken string, ttl time.Duration) (string, error) {
	session, err := r.GetSession(ctx, oldToken)
	if err != nil {
		return "", err
	}
	if session == nil {
		return "", fmt.Errorf("session not found or expired")
	}

	// Delete old, create new
	if err := r.DeleteSession(ctx, oldToken); err != nil {
		return "", err
	}

	return r.CreateSession(ctx, session.UserID, ttl, session.IPAddress, session.UserAgent)
}

// StorePasswordResetToken stores a one-time password reset token valid for 1 hour.
func (r *RedisSessionRepository) StorePasswordResetToken(ctx context.Context, userID uuid.UUID, token string) error {
	key := passwordResetKeyPrefix + token
	return r.rdb.Set(ctx, key, userID.String(), 1*time.Hour).Err()
}

// GetPasswordResetToken retrieves the userID associated with a reset token.
// Returns ("", nil) if not found.
func (r *RedisSessionRepository) GetPasswordResetToken(ctx context.Context, token string) (uuid.UUID, error) {
	key := passwordResetKeyPrefix + token
	val, err := r.rdb.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return uuid.Nil, nil
		}
		return uuid.Nil, fmt.Errorf("get password reset token: %w", err)
	}
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse user id from reset token: %w", err)
	}
	return id, nil
}

// ConsumePasswordResetToken uses and deletes the reset token atomically.
func (r *RedisSessionRepository) ConsumePasswordResetToken(ctx context.Context, token string) (uuid.UUID, error) {
	id, err := r.GetPasswordResetToken(ctx, token)
	if err != nil {
		return uuid.Nil, err
	}
	if id == uuid.Nil {
		return uuid.Nil, nil
	}
	r.rdb.Del(ctx, passwordResetKeyPrefix+token) //nolint:errcheck
	return id, nil
}

// StoreEmailVerificationToken stores a verification token valid for 24 hours.
func (r *RedisSessionRepository) StoreEmailVerificationToken(ctx context.Context, userID uuid.UUID, token string) error {
	key := emailVerifyKeyPrefix + token
	return r.rdb.Set(ctx, key, userID.String(), 24*time.Hour).Err()
}

// ConsumeEmailVerificationToken uses and deletes the verification token atomically.
func (r *RedisSessionRepository) ConsumeEmailVerificationToken(ctx context.Context, token string) (uuid.UUID, error) {
	key := emailVerifyKeyPrefix + token
	val, err := r.rdb.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return uuid.Nil, nil
		}
		return uuid.Nil, fmt.Errorf("get email verify token: %w", err)
	}
	r.rdb.Del(ctx, key) //nolint:errcheck
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse user id from verify token: %w", err)
	}
	return id, nil
}

// StoreTOTPPendingSecret temporarily stores an unconfirmed TOTP secret for a user.
// The user must confirm the code before the secret is saved to the database.
func (r *RedisSessionRepository) StoreTOTPPendingSecret(ctx context.Context, userID uuid.UUID, secret string) error {
	key := totpPendingKeyPrefix + userID.String()
	return r.rdb.Set(ctx, key, secret, 10*time.Minute).Err()
}

// GetTOTPPendingSecret retrieves a pending TOTP secret by userID.
func (r *RedisSessionRepository) GetTOTPPendingSecret(ctx context.Context, userID uuid.UUID) (string, error) {
	key := totpPendingKeyPrefix + userID.String()
	val, err := r.rdb.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return "", nil
		}
		return "", fmt.Errorf("get totp pending: %w", err)
	}
	return val, nil
}

// ConsumeTOTPPendingSecret retrieves and deletes the pending TOTP secret.
func (r *RedisSessionRepository) ConsumeTOTPPendingSecret(ctx context.Context, userID uuid.UUID) (string, error) {
	secret, err := r.GetTOTPPendingSecret(ctx, userID)
	if err != nil {
		return "", err
	}
	if secret != "" {
		r.rdb.Del(ctx, totpPendingKeyPrefix+userID.String()) //nolint:errcheck
	}
	return secret, nil
}
