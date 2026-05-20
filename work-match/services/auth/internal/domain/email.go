// Package domain - email service wraps SendGrid for transactional emails.
package domain

import (
	"fmt"

	"github.com/sendgrid/sendgrid-go"
	"github.com/sendgrid/sendgrid-go/helpers/mail"
	"go.uber.org/zap"
)

// EmailService sends transactional emails via SendGrid.
type EmailService struct {
	client   *sendgrid.Client
	fromAddr string
	fromName string
	logger   *zap.Logger
}

// NewEmailService creates an EmailService.
// If apiKey is empty, the service logs emails instead of sending (dev mode).
func NewEmailService(apiKey, fromAddr, fromName string, logger *zap.Logger) *EmailService {
	var client *sendgrid.Client
	if apiKey != "" {
		client = sendgrid.NewSendClient(apiKey)
	}
	return &EmailService{
		client:   client,
		fromAddr: fromAddr,
		fromName: fromName,
		logger:   logger,
	}
}

// SendVerificationEmail sends an account verification link to the given address.
func (s *EmailService) SendVerificationEmail(toAddr, toName, token, locale string) error {
	subject := "Work Match — メールアドレスの確認"
	if locale == "en" {
		subject = "Work Match — Verify your email address"
	}
	verifyURL := fmt.Sprintf("https://workmatch.jp/auth/verify-email?token=%s", token)
	body := buildVerificationEmailBody(toName, verifyURL, locale)
	return s.send(toAddr, toName, subject, body)
}

// SendPasswordResetEmail sends a password reset link.
func (s *EmailService) SendPasswordResetEmail(toAddr, toName, token, locale string) error {
	subject := "Work Match — パスワードリセット"
	if locale == "en" {
		subject = "Work Match — Reset your password"
	}
	resetURL := fmt.Sprintf("https://workmatch.jp/auth/reset-password?token=%s", token)
	body := buildPasswordResetEmailBody(toName, resetURL, locale)
	return s.send(toAddr, toName, subject, body)
}

// send is the internal method that actually dispatches the email.
// In development (no API key), it logs the email content instead.
func (s *EmailService) send(toAddr, toName, subject, htmlBody string) error {
	if s.client == nil {
		s.logger.Info("Email send (dev mode — not actually sent)",
			zap.String("to", toAddr),
			zap.String("subject", subject),
		)
		return nil
	}

	from := mail.NewEmail(s.fromName, s.fromAddr)
	to := mail.NewEmail(toName, toAddr)
	message := mail.NewSingleEmail(from, subject, to, "", htmlBody)

	resp, err := s.client.Send(message)
	if err != nil {
		return fmt.Errorf("sendgrid send: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("sendgrid error: status %d, body: %s", resp.StatusCode, resp.Body)
	}

	s.logger.Info("Email sent", zap.String("to", toAddr), zap.String("subject", subject))
	return nil
}

func buildVerificationEmailBody(name, url, locale string) string {
	if locale == "en" {
		return fmt.Sprintf(`
<html><body style="font-family:sans-serif;max-width:600px;margin:0 auto;padding:40px 20px">
<h2 style="color:#1a1916">Verify your email address</h2>
<p>Hi %s,</p>
<p>Click the button below to verify your Work Match account:</p>
<a href="%s" style="display:inline-block;background:#1a1916;color:#fff;padding:12px 24px;text-decoration:none;border-radius:6px;margin:16px 0">Verify Email</a>
<p style="color:#888;font-size:12px">This link expires in 24 hours. If you did not create an account, please ignore this email.</p>
</body></html>`, name, url)
	}
	return fmt.Sprintf(`
<html><body style="font-family:sans-serif;max-width:600px;margin:0 auto;padding:40px 20px">
<h2 style="color:#1a1916">メールアドレスの確認</h2>
<p>%s 様、</p>
<p>以下のボタンをクリックして、Work Match アカウントを確認してください：</p>
<a href="%s" style="display:inline-block;background:#1a1916;color:#fff;padding:12px 24px;text-decoration:none;border-radius:6px;margin:16px 0">メールを確認する</a>
<p style="color:#888;font-size:12px">このリンクは24時間有効です。アカウントを作成した覚えがない場合は、このメールを無視してください。</p>
</body></html>`, name, url)
}

func buildPasswordResetEmailBody(name, url, locale string) string {
	if locale == "en" {
		return fmt.Sprintf(`
<html><body style="font-family:sans-serif;max-width:600px;margin:0 auto;padding:40px 20px">
<h2 style="color:#1a1916">Reset your password</h2>
<p>Hi %s,</p>
<p>Click below to reset your password. This link expires in 1 hour.</p>
<a href="%s" style="display:inline-block;background:#1a1916;color:#fff;padding:12px 24px;text-decoration:none;border-radius:6px;margin:16px 0">Reset Password</a>
<p style="color:#888;font-size:12px">If you did not request a password reset, please ignore this email.</p>
</body></html>`, name, url)
	}
	return fmt.Sprintf(`
<html><body style="font-family:sans-serif;max-width:600px;margin:0 auto;padding:40px 20px">
<h2 style="color:#1a1916">パスワードリセット</h2>
<p>%s 様、</p>
<p>以下のボタンをクリックして、パスワードをリセットしてください。このリンクは1時間有効です。</p>
<a href="%s" style="display:inline-block;background:#1a1916;color:#fff;padding:12px 24px;text-decoration:none;border-radius:6px;margin:16px 0">パスワードをリセット</a>
<p style="color:#888;font-size:12px">パスワードリセットをリクエストした覚えがない場合は、このメールを無視してください。</p>
</body></html>`, name, url)
}
