// Package provider implements notification delivery channels.
package provider

import (
	"fmt"

	"github.com/sendgrid/sendgrid-go"
	"github.com/sendgrid/sendgrid-go/helpers/mail"
	"go.uber.org/zap"
)

// EmailProvider sends transactional emails via SendGrid.
type EmailProvider struct {
	client   *sendgrid.Client
	fromAddr string
	fromName string
	logger   *zap.Logger
}

func NewEmailProvider(apiKey, fromAddr, fromName string, logger *zap.Logger) *EmailProvider {
	var client *sendgrid.Client
	if apiKey != "" {
		client = sendgrid.NewSendClient(apiKey)
	}
	return &EmailProvider{client: client, fromAddr: fromAddr, fromName: fromName, logger: logger}
}

type EmailMessage struct {
	ToAddr  string
	ToName  string
	Subject string
	HTMLBody string
}

func (p *EmailProvider) Send(msg EmailMessage) error {
	if p.client == nil {
		p.logger.Info("Email (dev — not sent)",
			zap.String("to", msg.ToAddr), zap.String("subject", msg.Subject))
		return nil
	}
	from := mail.NewEmail(p.fromName, p.fromAddr)
	to := mail.NewEmail(msg.ToName, msg.ToAddr)
	m := mail.NewSingleEmail(from, msg.Subject, to, "", msg.HTMLBody)
	resp, err := p.client.Send(m)
	if err != nil {
		return fmt.Errorf("sendgrid: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("sendgrid status %d: %s", resp.StatusCode, resp.Body)
	}
	p.logger.Info("Email sent", zap.String("to", msg.ToAddr))
	return nil
}

// SMSProvider sends SMS via Twilio.
type SMSProvider struct {
	accountSID  string
	authToken   string
	fromNumber  string
	logger      *zap.Logger
}

func NewSMSProvider(accountSID, authToken, fromNumber string, logger *zap.Logger) *SMSProvider {
	return &SMSProvider{accountSID: accountSID, authToken: authToken, fromNumber: fromNumber, logger: logger}
}

type SMSMessage struct {
	To   string
	Body string
}

func (p *SMSProvider) Send(msg SMSMessage) error {
	if p.accountSID == "" {
		p.logger.Info("SMS (dev — not sent)", zap.String("to", msg.To), zap.String("body", msg.Body))
		return nil
	}
	// In production: use the twilio-go SDK
	p.logger.Info("SMS sent (stub)", zap.String("to", msg.To))
	return nil
}

// PushProvider sends Firebase Cloud Messaging push notifications.
type PushProvider struct {
	projectID  string
	serverKey  string
	logger     *zap.Logger
}

func NewPushProvider(projectID, serverKey string, logger *zap.Logger) *PushProvider {
	return &PushProvider{projectID: projectID, serverKey: serverKey, logger: logger}
}

type PushMessage struct {
	DeviceToken string
	Title       string
	Body        string
	Data        map[string]string
}

func (p *PushProvider) Send(msg PushMessage) error {
	if p.serverKey == "" {
		p.logger.Info("Push (dev — not sent)", zap.String("title", msg.Title), zap.String("body", msg.Body))
		return nil
	}
	// In production: use firebase-admin-go SDK
	p.logger.Info("Push sent (stub)", zap.String("title", msg.Title))
	return nil
}
