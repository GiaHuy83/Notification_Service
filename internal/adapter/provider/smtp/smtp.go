package smtp

import (
	"context"
	"fmt"
	netsmtp "net/smtp"
	"strings"

	"notification-service/internal/domain"
)

// Config holds SMTP server credentials for Email fallback.
type Config struct {
	Host      string
	Port      string
	Username  string
	Password  string
	FromEmail string
}

// Adapter implements domain.NotificationProvider using Go's standard net/smtp.
type Adapter struct {
	cfg Config
}

// New creates an SMTP email adapter.
func New(cfg Config) *Adapter {
	if cfg.Port == "" {
		cfg.Port = "587"
	}
	if cfg.FromEmail == "" {
		cfg.FromEmail = cfg.Username
	}
	return &Adapter{cfg: cfg}
}

func (a *Adapter) Name() string {
	return "smtp"
}

func (a *Adapter) Channel() domain.ChannelType {
	return domain.ChannelEmail
}

func (a *Adapter) Send(_ context.Context, payload domain.NotificationPayload) (*domain.ProviderResult, error) {
	if a.cfg.Host == "" {
		return nil, &domain.DeliveryError{Transient: false, Message: "smtp host is not configured"}
	}
	if !strings.Contains(payload.Recipient, "@") {
		return nil, &domain.DeliveryError{HTTPStatus: 400, Transient: false, Message: "invalid recipient email address"}
	}

	contentType := "text/html; charset=UTF-8"
	if strings.EqualFold(payload.Format, "text") {
		contentType = "text/plain; charset=UTF-8"
	}

	msg := strings.Join([]string{
		"From: " + a.cfg.FromEmail,
		"To: " + payload.Recipient,
		"Subject: " + payload.Subject,
		"MIME-Version: 1.0",
		"Content-Type: " + contentType,
		"",
		payload.Body,
	}, "\r\n")

	var auth netsmtp.Auth
	if a.cfg.Username != "" {
		auth = netsmtp.PlainAuth("", a.cfg.Username, a.cfg.Password, a.cfg.Host)
	}

	addr := a.cfg.Host + ":" + a.cfg.Port
	if err := netsmtp.SendMail(addr, auth, a.cfg.FromEmail, []string{payload.Recipient}, []byte(msg)); err != nil {
		// SMTP connection/server errors are treated as transient so retries can recover.
		return nil, &domain.DeliveryError{
			Transient: true,
			Message:   fmt.Sprintf("smtp send failed: %v", err),
			Cause:     err,
		}
	}

	return &domain.ProviderResult{
		ExternalID:  "smtp:" + payload.NotificationID,
		HTTPStatus:  250,
		RawResponse: "250 OK",
	}, nil
}
