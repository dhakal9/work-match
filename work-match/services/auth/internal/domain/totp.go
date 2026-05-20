// Package domain - TOTP service for two-factor authentication.
package domain

import (
	"fmt"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// TOTPService manages TOTP (Time-Based One-Time Password) operations.
type TOTPService struct {
	issuer string
}

// NewTOTPService creates a TOTPService with the given issuer name.
// The issuer appears in authenticator apps (e.g., Google Authenticator).
func NewTOTPService(issuer string) *TOTPService {
	return &TOTPService{issuer: issuer}
}

// TOTPSetup contains the data needed for a user to set up their authenticator app.
type TOTPSetup struct {
	Secret      string `json:"secret"`       // Base32-encoded secret (store encrypted in DB)
	QRCodeURL   string `json:"qr_code_url"`  // otpauth:// URL — pass to QR code generator
	AccountName string `json:"account_name"` // e.g. user@example.com
}

// GenerateSecret creates a new TOTP secret for the given account (email).
// The returned TOTPSetup must be shown to the user ONCE for them to scan.
func (s *TOTPService) GenerateSecret(accountName string) (*TOTPSetup, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      s.issuer,
		AccountName: accountName,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return nil, fmt.Errorf("generate TOTP key: %w", err)
	}
	return &TOTPSetup{
		Secret:      key.Secret(),
		QRCodeURL:   key.URL(),
		AccountName: accountName,
	}, nil
}

// Validate checks whether the provided code matches the current TOTP for the given secret.
// The window allows ±1 period (30s) to account for clock skew.
func (s *TOTPService) Validate(code, secret string) bool {
	return totp.Validate(code, secret)
}

// ValidateWithWindow validates the code with extended clock-skew tolerance (±1 step).
func (s *TOTPService) ValidateWithWindow(code, secret string) (bool, error) {
	valid, err := totp.ValidateCustom(code, secret, totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return valid, err
}
