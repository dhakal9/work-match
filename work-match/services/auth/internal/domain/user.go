// Package domain contains the core business entities and logic for the auth service.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// UserRole defines the access level of a user within the platform.
type UserRole string

const (
	RoleSeeker    UserRole = "seeker"
	RoleRecruiter UserRole = "recruiter"
	RoleAdmin     UserRole = "admin"
)

// IsValid returns true if the role is a recognized value.
func (r UserRole) IsValid() bool {
	switch r {
	case RoleSeeker, RoleRecruiter, RoleAdmin:
		return true
	}
	return false
}

// User is the core identity entity. Passwords are stored hashed (bcrypt cost 12).
// OAuth-only users have a nil PasswordHash.
type User struct {
	ID           uuid.UUID  `db:"id"            json:"id"`
	Email        string     `db:"email"         json:"email"`
	PasswordHash *string    `db:"password_hash" json:"-"`
	Role         UserRole   `db:"role"          json:"role"`
	IsVerified   bool       `db:"is_verified"   json:"is_verified"`
	IsActive     bool       `db:"is_active"     json:"is_active"`
	TOTPSecret   *string    `db:"totp_secret"   json:"-"`
	LastLoginAt  *time.Time `db:"last_login_at" json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `db:"created_at"    json:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"    json:"updated_at"`
	DeletedAt    *time.Time `db:"deleted_at"    json:"-"`
}

// IsPasswordUser returns true if the user authenticates via email/password.
func (u *User) IsPasswordUser() bool {
	return u.PasswordHash != nil
}

// HasTOTP returns true if TOTP two-factor authentication is configured.
func (u *User) HasTOTP() bool {
	return u.TOTPSecret != nil && *u.TOTPSecret != ""
}

// OAuthIdentity links an external OAuth provider account to a User.
type OAuthIdentity struct {
	ID         uuid.UUID `db:"id"`
	UserID     uuid.UUID `db:"user_id"`
	Provider   string    `db:"provider"`   // "google" | "apple"
	ProviderID string    `db:"provider_id"`
	CreatedAt  time.Time `db:"created_at"`
}

// RegisterInput is the validated payload for new user registration.
type RegisterInput struct {
	Email    string   `json:"email"    validate:"required,email,max=255"`
	Password string   `json:"password" validate:"required,min=10,max=128"`
	Role     UserRole `json:"role"     validate:"required,oneof=seeker recruiter"`
	Locale   string   `json:"locale"   validate:"omitempty,oneof=ja en"`
}

// LoginInput is the validated payload for password-based login.
type LoginInput struct {
	Email    string `json:"email"              validate:"required,email"`
	Password string `json:"password"           validate:"required"`
	TOTPCode string `json:"totp_code,omitempty" validate:"omitempty,len=6,numeric"`
}

// AuthResponse is returned on successful authentication.
type AuthResponse struct {
	AccessToken string `json:"access_token"`
	User        UserPublic `json:"user"`
}

// UserPublic is the safe subset of User fields returned to clients.
type UserPublic struct {
	ID              uuid.UUID `json:"id"`
	Email           string    `json:"email"`
	Role            UserRole  `json:"role"`
	IsVerified      bool      `json:"is_verified"`
	HasTOTP         bool      `json:"has_totp"`
}

// ToPublic converts a User to its safe public representation.
func (u *User) ToPublic() UserPublic {
	return UserPublic{
		ID:         u.ID,
		Email:      u.Email,
		Role:       u.Role,
		IsVerified: u.IsVerified,
		HasTOTP:    u.HasTOTP(),
	}
}

// PasswordResetRequest stores a password reset token (persisted in Redis).
type PasswordResetRequest struct {
	UserID    uuid.UUID `json:"user_id"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// EmailVerificationToken stores an email verification token (persisted in Redis).
type EmailVerificationToken struct {
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}
