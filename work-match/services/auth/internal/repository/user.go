// Package repository implements data access for the auth service.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/workmatch/auth/internal/domain"
)

// UserRepository errors.
var (
	ErrUserNotFound      = errors.New("user not found")
	ErrEmailAlreadyExists = errors.New("email already exists")
)

// UserRepository provides database access for User entities.
type UserRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

// NewUserRepository creates a UserRepository backed by the given connection pool.
func NewUserRepository(db *pgxpool.Pool, logger *zap.Logger) *UserRepository {
	return &UserRepository{db: db, logger: logger}
}

// Create inserts a new user record. Returns ErrEmailAlreadyExists if the email is taken.
func (r *UserRepository) Create(ctx context.Context, email, passwordHash string, role domain.UserRole) (*domain.User, error) {
	const q = `
		INSERT INTO users (id, email, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, password_hash, role, is_verified, is_active, totp_secret,
		          last_login_at, created_at, updated_at, deleted_at`

	id := uuid.New()
	user := &domain.User{}
	err := r.db.QueryRow(ctx, q, id, email, passwordHash, role).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Role,
		&user.IsVerified, &user.IsActive, &user.TOTPSecret,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if isDuplicateKeyError(err) {
			return nil, ErrEmailAlreadyExists
		}
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// FindByID retrieves a user by their UUID. Returns ErrUserNotFound if no active record exists.
func (r *UserRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const q = `
		SELECT id, email, password_hash, role, is_verified, is_active, totp_secret,
		       last_login_at, created_at, updated_at, deleted_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL`

	user := &domain.User{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Role,
		&user.IsVerified, &user.IsActive, &user.TOTPSecret,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	return user, nil
}

// FindByEmail retrieves a user by their email address (case-insensitive).
// Returns ErrUserNotFound if no active record exists.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	const q = `
		SELECT id, email, password_hash, role, is_verified, is_active, totp_secret,
		       last_login_at, created_at, updated_at, deleted_at
		FROM users
		WHERE lower(email) = lower($1) AND deleted_at IS NULL`

	user := &domain.User{}
	err := r.db.QueryRow(ctx, q, email).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Role,
		&user.IsVerified, &user.IsActive, &user.TOTPSecret,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("find user by email: %w", err)
	}
	return user, nil
}

// MarkEmailVerified sets is_verified = true for the given user.
func (r *UserRepository) MarkEmailVerified(ctx context.Context, userID uuid.UUID) error {
	const q = `UPDATE users SET is_verified = true, updated_at = NOW() WHERE id = $1`
	result, err := r.db.Exec(ctx, q, userID)
	if err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// UpdateLastLogin sets the last_login_at timestamp for the given user.
func (r *UserRepository) UpdateLastLogin(ctx context.Context, userID uuid.UUID) error {
	const q = `UPDATE users SET last_login_at = NOW() WHERE id = $1`
	_, err := r.db.Exec(ctx, q, userID)
	if err != nil {
		r.logger.Error("UpdateLastLogin failed", zap.Error(err), zap.String("user_id", userID.String()))
	}
	return err
}

// UpdatePassword sets a new bcrypt password hash for the user.
func (r *UserRepository) UpdatePassword(ctx context.Context, userID uuid.UUID, newHash string) error {
	const q = `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`
	result, err := r.db.Exec(ctx, q, newHash, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// SetTOTPSecret stores (or clears) the TOTP secret for a user.
// Pass nil to disable TOTP.
func (r *UserRepository) SetTOTPSecret(ctx context.Context, userID uuid.UUID, secret *string) error {
	const q = `UPDATE users SET totp_secret = $1, updated_at = NOW() WHERE id = $2`
	result, err := r.db.Exec(ctx, q, secret, userID)
	if err != nil {
		return fmt.Errorf("set totp secret: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// UpsertOAuthIdentity creates or updates an OAuth provider link for a user.
func (r *UserRepository) UpsertOAuthIdentity(ctx context.Context, userID uuid.UUID, provider, providerID string) error {
	const q = `
		INSERT INTO oauth_identities (id, user_id, provider, provider_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, provider_id)
		DO UPDATE SET user_id = EXCLUDED.user_id`
	_, err := r.db.Exec(ctx, q, uuid.New(), userID, provider, providerID)
	if err != nil {
		return fmt.Errorf("upsert oauth identity: %w", err)
	}
	return nil
}

// FindByOAuth looks up a user via their OAuth provider+ID pair.
func (r *UserRepository) FindByOAuth(ctx context.Context, provider, providerID string) (*domain.User, error) {
	const q = `
		SELECT u.id, u.email, u.password_hash, u.role, u.is_verified, u.is_active,
		       u.totp_secret, u.last_login_at, u.created_at, u.updated_at, u.deleted_at
		FROM users u
		JOIN oauth_identities o ON o.user_id = u.id
		WHERE o.provider = $1 AND o.provider_id = $2 AND u.deleted_at IS NULL`

	user := &domain.User{}
	err := r.db.QueryRow(ctx, q, provider, providerID).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Role,
		&user.IsVerified, &user.IsActive, &user.TOTPSecret,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("find by oauth: %w", err)
	}
	return user, nil
}

// SoftDelete sets deleted_at for APPI right-to-erasure compliance.
// Hard deletion is scheduled 30 days after.
func (r *UserRepository) SoftDelete(ctx context.Context, userID uuid.UUID) error {
	const q = `UPDATE users SET deleted_at = NOW(), is_active = false WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, q, userID)
	if err != nil {
		return fmt.Errorf("soft delete user: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// isDuplicateKeyError checks if a pgx error is a unique constraint violation (code 23505).
func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	return err.Error() != "" && containsStr(err.Error(), "23505", "duplicate key")
}

func containsStr(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if len(s) >= len(sub) {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}

// AuditRepository writes immutable audit log entries for APPI compliance.
type AuditRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewAuditRepository(db *pgxpool.Pool, logger *zap.Logger) *AuditRepository {
	return &AuditRepository{db: db, logger: logger}
}

// Log writes a single audit log entry. Non-blocking — failures are logged, not propagated.
func (r *AuditRepository) Log(ctx context.Context, userID *uuid.UUID, action, resource string, resourceID *uuid.UUID, ip, userAgent string) {
	const q = `
		INSERT INTO audit_logs (user_id, action, resource, resource_id, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5::inet, $6)`
	_, err := r.db.Exec(ctx, q, userID, action, resource, resourceID, ip, userAgent)
	if err != nil {
		r.logger.Error("Failed to write audit log", zap.Error(err),
			zap.String("action", action), zap.String("resource", resource))
	}
}

// SessionRepository manages refresh tokens in Redis.
type SessionRepository struct {
	rdb    interface{ Set(ctx context.Context, key string, value interface{}, ttl time.Duration) interface{ Err() error }; Get(ctx context.Context, key string) interface{ Result() (string, error) }; Del(ctx context.Context, keys ...string) interface{ Err() error } }
	logger *zap.Logger
}
