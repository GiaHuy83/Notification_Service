package domain

import "time"

// ChannelType enumerates supported notification channels.
type ChannelType string

const (
	ChannelEmail   ChannelType = "EMAIL"
	ChannelWebhook ChannelType = "WEBHOOK"
	ChannelPush    ChannelType = "PUSH"
	ChannelSMS     ChannelType = "SMS"
)

func (c ChannelType) IsValid() bool {
	switch c {
	case ChannelEmail, ChannelWebhook, ChannelPush, ChannelSMS:
		return true
	default:
		return false
	}
}

// NotificationStatus represents the delivery lifecycle state.
type NotificationStatus string

const (
	StatusPending  NotificationStatus = "PENDING"
	StatusRetrying NotificationStatus = "RETRYING"
	StatusSent     NotificationStatus = "SENT"
	StatusFailed   NotificationStatus = "FAILED"
)

// Notification is the core persisted delivery record (`notifications.notifications`).
type Notification struct {
	ID             string                `json:"id"`
	IdempotencyKey string                `json:"idempotency_key"`
	RequestHash    string                `json:"-"`
	Channel        ChannelType           `json:"channel"`
	Provider       string                `json:"provider,omitempty"`
	Recipient      string                `json:"recipient"`
	TemplateID     string                `json:"template_id,omitempty"`
	Subject        string                `json:"subject,omitempty"`
	Body           string                `json:"body"`
	Format         string                `json:"format"` // html | markdown | text
	Metadata       map[string]string     `json:"metadata,omitempty"`
	Status         NotificationStatus    `json:"status"`
	AttemptCount   int                   `json:"attempt_count"`
	ExternalID     string                `json:"external_id,omitempty"`
	LastError      string                `json:"last_error,omitempty"`
	SentAt         *time.Time            `json:"sent_at,omitempty"`
	CreatedAt      time.Time             `json:"created_at"`
	UpdatedAt      time.Time             `json:"updated_at"`
	Attempts       []NotificationAttempt `json:"attempts,omitempty"`
}

// NotificationAttempt records a single provider send attempt (`notifications.notification_attempts`).
type NotificationAttempt struct {
	ID             int64     `json:"id,omitempty"`
	NotificationID string    `json:"notification_id"`
	AttemptNumber  int       `json:"attempt_number"`
	Provider       string    `json:"provider"`
	Status         string    `json:"status"` // SENT | FAILED
	HTTPStatus     int       `json:"http_status"`
	ExternalID     string    `json:"external_id,omitempty"`
	RawResponse    string    `json:"raw_response,omitempty"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	IsTransient    bool      `json:"is_transient"`
	CreatedAt      time.Time `json:"created_at"`
}

// SendNotificationRequest is the inbound API payload for POST /api/v1/notifications.
type SendNotificationRequest struct {
	Channel    ChannelType       `json:"channel"`
	Provider   string            `json:"provider,omitempty"` // Optional override (e.g. "discord", "telegram", "resend", "smtp")
	Recipient  string            `json:"recipient"`
	TemplateID string            `json:"template_id,omitempty"`
	Subject    string            `json:"subject,omitempty"`
	Body       string            `json:"body,omitempty"`
	Format     string            `json:"format,omitempty"` // html | markdown | text
	Variables  map[string]string `json:"variables,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	Sync       bool              `json:"sync,omitempty"` // Optional: wait for immediate delivery result
}

// BatchNotificationRequest is the inbound API payload for POST /api/v1/notifications/batch.
type BatchNotificationRequest struct {
	Items []SendNotificationRequest `json:"items"`
}

// BatchNotificationResponse summarizes a batch enqueue result.
type BatchNotificationResponse struct {
	Total     int             `json:"total"`
	Accepted  int             `json:"accepted"`
	Failed    int             `json:"failed"`
	Items     []*Notification `json:"items"`
	Errors    []BatchItemErr  `json:"errors,omitempty"`
}

type BatchItemErr struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// NotificationPayload is the rendered, provider-ready payload passed to NotificationProvider.Send.
type NotificationPayload struct {
	NotificationID string
	Channel        ChannelType
	Recipient      string
	Subject        string
	Body           string
	Format         string // html | markdown | text
	Metadata       map[string]string
}

// ProviderResult is returned by NotificationProvider.Send on success.
type ProviderResult struct {
	ExternalID  string
	HTTPStatus  int
	RawResponse string
}

// Template is a reusable notification template (`notifications.templates`).
type Template struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Channel     ChannelType `json:"channel"`
	Format      string      `json:"format"`
	Subject     string      `json:"subject"`
	Body        string      `json:"body"`
	Description string      `json:"description,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// ProviderConfigRecord persists dynamic provider credentials (`notifications.provider_configs`).
type ProviderConfigRecord struct {
	Provider  string            `json:"provider"`
	Channel   ChannelType       `json:"channel"`
	Enabled   bool              `json:"enabled"`
	Priority  int               `json:"priority"`
	Config    map[string]string `json:"config"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// ListNotificationsFilter filters delivery logs in the Admin Console.
type ListNotificationsFilter struct {
	Status  NotificationStatus
	Channel ChannelType
	Search  string
	Limit   int
	Offset  int
}

// NotificationStats aggregates delivery metrics for the Admin Console.
type NotificationStats struct {
	TotalCount    int64 `json:"total_count"`
	SentCount     int64 `json:"sent_count"`
	PendingCount  int64 `json:"pending_count"`
	RetryingCount int64 `json:"retrying_count"`
	FailedCount   int64 `json:"failed_count"`
}
