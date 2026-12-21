package domain

import "context"

// NotificationProvider is the Hexagonal Port every channel/provider adapter implements.
// Adding Push (FCM) or SMS (Twilio) only requires implementing this interface and
// registering it in ProviderRegistry — zero changes to core service logic.
type NotificationProvider interface {
	Name() string
	Channel() ChannelType
	Send(ctx context.Context, payload NotificationPayload) (*ProviderResult, error)
}

// Dispatcher abstracts async job delivery so the service runs with an in-process worker
// pool today (Render Free compatible) and can swap in Redis/RabbitMQ/Kafka in Phase 2.
type Dispatcher interface {
	Enqueue(ctx context.Context, notificationID string) error
	Close()
}

// NotificationRepository is the persistence Port backed by Supabase PostgreSQL
// (`notifications` schema) or an in-memory store for unit tests.
type NotificationRepository interface {
	Ping(ctx context.Context) error

	CreateNotification(ctx context.Context, n *Notification) error
	GetNotificationByID(ctx context.Context, id string) (*Notification, error)
	GetNotificationByIdempotencyKey(ctx context.Context, key string) (*Notification, error)
	UpdateNotificationStatus(ctx context.Context, id string, status NotificationStatus, provider, externalID, lastError string, attemptCount int) error
	RecordAttempt(ctx context.Context, attempt NotificationAttempt) error
	ListAttempts(ctx context.Context, notificationID string) ([]NotificationAttempt, error)
	ListNotifications(ctx context.Context, filter ListNotificationsFilter) ([]*Notification, int64, error)
	GetStats(ctx context.Context) (*NotificationStats, error)

	// Templates
	UpsertTemplate(ctx context.Context, tpl Template) error
	GetTemplate(ctx context.Context, id string) (*Template, error)
	ListTemplates(ctx context.Context) ([]Template, error)
	DeleteTemplate(ctx context.Context, id string) error

	// Dynamic Provider Configs
	UpsertProviderConfig(ctx context.Context, rec ProviderConfigRecord) error
	GetProviderConfig(ctx context.Context, provider string) (*ProviderConfigRecord, error)
	ListProviderConfigs(ctx context.Context) ([]ProviderConfigRecord, error)
}
