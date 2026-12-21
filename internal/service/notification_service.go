package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"notification-service/internal/adapter/provider"
	"notification-service/internal/adapter/provider/discord"
	"notification-service/internal/adapter/provider/resend"
	"notification-service/internal/adapter/provider/smtp"
	"notification-service/internal/adapter/provider/telegram"
	"notification-service/internal/domain"
	"notification-service/internal/template"
)

const MaxBatchSize = 100

// NotificationService orchestrates strict idempotency, template rendering, async
// dispatch, bounded exponential backoff retries, automatic provider fallback,
// dynamic provider credentials, and template CRUD.
type NotificationService struct {
	repo           domain.NotificationRepository
	registry       *provider.Registry
	tplEngine      *template.Engine
	dispatcher     domain.Dispatcher
	maxAttempts    int
	retryBaseDelay time.Duration
	logger         *slog.Logger
}

// NewNotificationService constructs the core NotificationService.
func NewNotificationService(
	repo domain.NotificationRepository,
	registry *provider.Registry,
	tplEngine *template.Engine,
	maxAttempts int,
	retryBaseDelay time.Duration,
	logger *slog.Logger,
) *NotificationService {
	if tplEngine == nil {
		tplEngine = template.NewEngine()
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	if retryBaseDelay <= 0 {
		retryBaseDelay = 500 * time.Millisecond
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &NotificationService{
		repo:           repo,
		registry:       registry,
		tplEngine:      tplEngine,
		maxAttempts:    maxAttempts,
		retryBaseDelay: retryBaseDelay,
		logger:         logger,
	}
}

// SetDispatcher binds the async Dispatcher (in-process WorkerPool or external queue).
func (s *NotificationService) SetDispatcher(d domain.Dispatcher) {
	s.dispatcher = d
}

func (s *NotificationService) HealthCheck(ctx context.Context) error {
	return s.repo.Ping(ctx)
}

func (s *NotificationService) ActiveProvidersByChannel() map[string][]string {
	return s.registry.ListByChannel()
}

// SendNotification enforces strict Idempotency-Key, renders templates with strict
// missing-variable validation, persists PENDING status, and dispatches asynchronously
// (or synchronously if req.Sync == true).
func (s *NotificationService) SendNotification(ctx context.Context, idempotencyKey string, req domain.SendNotificationRequest) (*domain.Notification, bool, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return nil, false, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidInput)
	}
	if err := normalizeSendRequest(&req); err != nil {
		return nil, false, err
	}

	reqHash := hashSendRequest(req)

	// 1. Check strict idempotency BEFORE rendering or dispatching
	existing, err := s.repo.GetNotificationByIdempotencyKey(ctx, idempotencyKey)
	if err == nil {
		if existing.RequestHash != reqHash {
			return nil, false, domain.ErrIdempotencyConflict
		}
		attempts, _ := s.repo.ListAttempts(ctx, existing.ID)
		existing.Attempts = attempts
		return existing, true, nil
	}
	if !errors.Is(err, domain.ErrNotificationNotFound) {
		return nil, false, err
	}

	// 2. Verify at least one provider exists for the requested channel/provider
	if _, err := s.registry.ResolveChain(req.Channel, req.Provider); err != nil {
		return nil, false, err
	}

	// 3. Resolve & render template (strict missing-variable validation)
	subject := req.Subject
	body := req.Body
	format := req.Format

	if req.TemplateID != "" {
		tpl, err := s.repo.GetTemplate(ctx, req.TemplateID)
		if err != nil {
			return nil, false, err
		}
		subject, body, err = s.tplEngine.Render(tpl.Subject, tpl.Body, req.Variables)
		if err != nil {
			return nil, false, err
		}
		if format == "" {
			format = tpl.Format
		}
	} else if len(req.Variables) > 0 {
		subject, body, err = s.tplEngine.Render(subject, body, req.Variables)
		if err != nil {
			return nil, false, err
		}
	}

	if format == "" {
		format = "html"
	}
	if strings.TrimSpace(body) == "" {
		return nil, false, fmt.Errorf("%w: body or template_id is required", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	notif := &domain.Notification{
		ID:             "ntf_" + randomHex(12),
		IdempotencyKey: idempotencyKey,
		RequestHash:    reqHash,
		Channel:        req.Channel,
		Provider:       req.Provider,
		Recipient:      req.Recipient,
		TemplateID:     req.TemplateID,
		Subject:        subject,
		Body:           body,
		Format:         format,
		Metadata:       req.Metadata,
		Status:         domain.StatusPending,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.CreateNotification(ctx, notif); err != nil {
		if errors.Is(err, domain.ErrIdempotencyConflict) {
			winner, getErr := s.repo.GetNotificationByIdempotencyKey(ctx, idempotencyKey)
			if getErr == nil {
				if winner.RequestHash != reqHash {
					return nil, false, domain.ErrIdempotencyConflict
				}
				return winner, true, nil
			}
		}
		return nil, false, err
	}

	// Log with sensitive OTP/token variables strictly masked!
	s.logger.Info("notification queued",
		"notification_id", notif.ID,
		"channel", notif.Channel,
		"recipient", notif.Recipient,
		"template_id", notif.TemplateID,
		"variables", template.MaskVariablesForLog(req.Variables),
		"subject_preview", template.MaskSensitiveText(notif.Subject),
	)

	// 4. Dispatch either synchronously or via async worker pool
	if req.Sync || s.dispatcher == nil {
		s.DeliverByID(ctx, notif.ID)
		updated, err := s.GetNotification(ctx, notif.ID)
		if err == nil {
			return updated, false, nil
		}
		return notif, false, nil
	}

	if err := s.dispatcher.Enqueue(ctx, notif.ID); err != nil {
		return nil, false, err
	}
	return notif, false, nil
}

// SendBatch enqueues up to 100 notifications in a single request.
func (s *NotificationService) SendBatch(ctx context.Context, baseIdempotencyKey string, req domain.BatchNotificationRequest) (*domain.BatchNotificationResponse, error) {
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: items array cannot be empty", domain.ErrInvalidInput)
	}
	if len(req.Items) > MaxBatchSize {
		return nil, domain.ErrBatchLimitExceeded
	}
	if strings.TrimSpace(baseIdempotencyKey) == "" {
		return nil, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidInput)
	}

	resp := &domain.BatchNotificationResponse{
		Total: len(req.Items),
		Items: make([]*domain.Notification, 0, len(req.Items)),
	}

	for i, item := range req.Items {
		itemKey := fmt.Sprintf("%s:%d", baseIdempotencyKey, i)
		n, _, err := s.SendNotification(ctx, itemKey, item)
		if err != nil {
			resp.Failed++
			resp.Errors = append(resp.Errors, domain.BatchItemErr{Index: i, Error: err.Error()})
			continue
		}
		resp.Accepted++
		resp.Items = append(resp.Items, n)
	}
	return resp, nil
}

// GetNotification retrieves a notification and its attempt logs.
func (s *NotificationService) GetNotification(ctx context.Context, id string) (*domain.Notification, error) {
	n, err := s.repo.GetNotificationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	attempts, err := s.repo.ListAttempts(ctx, n.ID)
	if err == nil {
		n.Attempts = attempts
	}
	return n, nil
}

// DeliverByID executes delivery with Provider Fallback (Primary -> Secondary) and
// bounded exponential backoff retries for transient errors only (429/5xx/network).
// Permanent 4xx errors fail immediately without retrying.
func (s *NotificationService) DeliverByID(ctx context.Context, notificationID string) {
	notif, err := s.repo.GetNotificationByID(ctx, notificationID)
	if err != nil {
		s.logger.Error("worker failed to load notification", "notification_id", notificationID, "err", err)
		return
	}

	chain, err := s.registry.ResolveChain(notif.Channel, notif.Provider)
	if err != nil {
		_ = s.repo.UpdateNotificationStatus(ctx, notif.ID, domain.StatusFailed, "", "", err.Error(), 0)
		return
	}

	payload := domain.NotificationPayload{
		NotificationID: notif.ID,
		Channel:        notif.Channel,
		Recipient:      notif.Recipient,
		Subject:        notif.Subject,
		Body:           notif.Body,
		Format:         notif.Format,
		Metadata:       notif.Metadata,
	}

	totalAttempts := 0
	var lastErrMsg string
	var lastProvider string

	for pIdx, prov := range chain {
		lastProvider = prov.Name()
		for retry := 1; retry <= s.maxAttempts; retry++ {
			if retry > 1 {
				_ = s.repo.UpdateNotificationStatus(ctx, notif.ID, domain.StatusRetrying, prov.Name(), "", lastErrMsg, totalAttempts)
				delay := s.retryBaseDelay * time.Duration(1<<(retry-2))
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}

			totalAttempts++
			res, sendErr := prov.Send(ctx, payload)
			if sendErr == nil {
				_ = s.repo.RecordAttempt(ctx, domain.NotificationAttempt{
					NotificationID: notif.ID,
					AttemptNumber:  totalAttempts,
					Provider:       prov.Name(),
					Status:         "SENT",
					HTTPStatus:     res.HTTPStatus,
					ExternalID:     res.ExternalID,
					RawResponse:    truncate(res.RawResponse, 1024),
				})
				_ = s.repo.UpdateNotificationStatus(ctx, notif.ID, domain.StatusSent, prov.Name(), res.ExternalID, "", totalAttempts)
				s.logger.Info("notification delivered",
					"notification_id", notif.ID,
					"provider", prov.Name(),
					"attempt", totalAttempts,
					"external_id", res.ExternalID,
				)
				return
			}

			transient := domain.IsTransientError(sendErr)
			httpStatus := 0
			rawResp := ""
			var de *domain.DeliveryError
			if errors.As(sendErr, &de) {
				httpStatus = de.HTTPStatus
				rawResp = de.RawResponse
			}
			lastErrMsg = sendErr.Error()

			_ = s.repo.RecordAttempt(ctx, domain.NotificationAttempt{
				NotificationID: notif.ID,
				AttemptNumber:  totalAttempts,
				Provider:       prov.Name(),
				Status:         "FAILED",
				HTTPStatus:     httpStatus,
				RawResponse:    truncate(rawResp, 1024),
				ErrorMessage:   lastErrMsg,
				IsTransient:    transient,
			})

			s.logger.Warn("notification delivery attempt failed",
				"notification_id", notif.ID,
				"provider", prov.Name(),
				"attempt", totalAttempts,
				"transient", transient,
				"http_status", httpStatus,
			)

			// Permanent 4xx error: DO NOT retry and DO NOT spam fallback providers!
			if !transient {
				_ = s.repo.UpdateNotificationStatus(ctx, notif.ID, domain.StatusFailed, prov.Name(), "", lastErrMsg, totalAttempts)
				return
			}
		}

		if pIdx+1 < len(chain) {
			s.logger.Warn("primary provider exhausted retries; falling back to secondary provider",
				"notification_id", notif.ID,
				"failed_provider", prov.Name(),
				"next_provider", chain[pIdx+1].Name(),
			)
		}
	}

	_ = s.repo.UpdateNotificationStatus(ctx, notif.ID, domain.StatusFailed, lastProvider, "", lastErrMsg, totalAttempts)
}

// --- Console & Management Methods ---

func (s *NotificationService) ListNotifications(ctx context.Context, filter domain.ListNotificationsFilter) ([]*domain.Notification, int64, error) {
	return s.repo.ListNotifications(ctx, filter)
}

func (s *NotificationService) GetStats(ctx context.Context) (*domain.NotificationStats, error) {
	return s.repo.GetStats(ctx)
}

func (s *NotificationService) UpsertTemplate(ctx context.Context, tpl domain.Template) error {
	tpl.ID = strings.TrimSpace(tpl.ID)
	tpl.Name = strings.TrimSpace(tpl.Name)
	tpl.Channel = domain.ChannelType(strings.ToUpper(strings.TrimSpace(string(tpl.Channel))))
	if tpl.Format == "" {
		tpl.Format = "html"
	}
	if tpl.ID == "" || tpl.Name == "" || !tpl.Channel.IsValid() || strings.TrimSpace(tpl.Body) == "" {
		return fmt.Errorf("%w: id, name, valid channel, and body are required", domain.ErrInvalidInput)
	}
	return s.repo.UpsertTemplate(ctx, tpl)
}

func (s *NotificationService) ListTemplates(ctx context.Context) ([]domain.Template, error) {
	return s.repo.ListTemplates(ctx)
}

func (s *NotificationService) DeleteTemplate(ctx context.Context, id string) error {
	return s.repo.DeleteTemplate(ctx, id)
}

var secretKeys = map[string]bool{
	"api_key":             true,
	"password":            true,
	"bot_token":           true,
	"default_webhook_url": true,
}

func (s *NotificationService) ListProviderConfigs(ctx context.Context) ([]domain.ProviderConfigRecord, error) {
	saved, err := s.repo.ListProviderConfigs(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]domain.ProviderConfigRecord, len(saved))
	for _, r := range saved {
		byName[r.Provider] = r
	}

	activeMap := make(map[string]bool)
	for _, list := range s.registry.ListByChannel() {
		for _, p := range list {
			activeMap[p] = true
		}
	}

	supported := []struct {
		name     string
		channel  domain.ChannelType
		priority int
	}{
		{"resend", domain.ChannelEmail, 10},
		{"smtp", domain.ChannelEmail, 20},
		{"discord", domain.ChannelWebhook, 10},
		{"telegram", domain.ChannelWebhook, 20},
	}

	out := make([]domain.ProviderConfigRecord, 0, len(supported))
	for _, sp := range supported {
		rec, ok := byName[sp.name]
		if !ok {
			rec = domain.ProviderConfigRecord{
				Provider: sp.name,
				Channel:  sp.channel,
				Enabled:  activeMap[sp.name],
				Priority: sp.priority,
				Config:   defaultProviderFields(sp.name),
			}
		}
		masked := make(map[string]string, len(rec.Config))
		for k, v := range rec.Config {
			if secretKeys[k] && v != "" {
				masked[k] = maskSecret(v)
			} else {
				masked[k] = v
			}
		}
		rec.Config = masked
		out = append(out, rec)
	}
	return out, nil
}

// SaveProviderConfig persists provider credentials to `notifications.provider_configs`
// and hot-reloads the adapter in ProviderRegistry immediately.
func (s *NotificationService) SaveProviderConfig(ctx context.Context, providerName string, enabled bool, priority int, incoming map[string]string) error {
	name := strings.ToLower(strings.TrimSpace(providerName))
	ch, defPrio, ok := providerMeta(name)
	if !ok {
		return fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidInput, providerName)
	}
	if priority <= 0 {
		priority = defPrio
	}

	merged := defaultProviderFields(name)
	if existing, err := s.repo.GetProviderConfig(ctx, name); err == nil {
		for k, v := range existing.Config {
			merged[k] = v
		}
	}
	for k, v := range incoming {
		trimmed := strings.TrimSpace(v)
		if secretKeys[k] && (trimmed == "" || strings.Contains(trimmed, "••••")) {
			continue
		}
		merged[k] = trimmed
	}

	rec := domain.ProviderConfigRecord{
		Provider: name,
		Channel:  ch,
		Enabled:  enabled,
		Priority: priority,
		Config:   merged,
	}
	if err := s.repo.UpsertProviderConfig(ctx, rec); err != nil {
		return err
	}
	s.applyProviderConfig(rec)
	return nil
}

// LoadProvidersFromDB loads persisted provider credentials at startup.
func (s *NotificationService) LoadProvidersFromDB(ctx context.Context) error {
	configs, err := s.repo.ListProviderConfigs(ctx)
	if err != nil {
		return err
	}
	for _, rec := range configs {
		s.applyProviderConfig(rec)
	}
	return nil
}

func (s *NotificationService) applyProviderConfig(rec domain.ProviderConfigRecord) {
	if !rec.Enabled {
		s.registry.Unregister(rec.Provider)
		s.logger.Info("notification provider disabled", "provider", rec.Provider)
		return
	}
	httpClient := &http.Client{Timeout: 10 * time.Second}
	switch rec.Provider {
	case "resend":
		_ = s.registry.Register(resend.New(resend.Config{
			BaseURL:   rec.Config["base_url"],
			APIKey:    rec.Config["api_key"],
			FromEmail: rec.Config["from_email"],
		}, httpClient), rec.Priority)
	case "smtp":
		_ = s.registry.Register(smtp.New(smtp.Config{
			Host:      rec.Config["host"],
			Port:      rec.Config["port"],
			Username:  rec.Config["username"],
			Password:  rec.Config["password"],
			FromEmail: rec.Config["from_email"],
		}), rec.Priority)
	case "discord":
		_ = s.registry.Register(discord.New(discord.Config{
			DefaultWebhookURL: rec.Config["default_webhook_url"],
			Username:          rec.Config["username"],
			AvatarURL:         rec.Config["avatar_url"],
		}, httpClient), rec.Priority)
	case "telegram":
		_ = s.registry.Register(telegram.New(telegram.Config{
			APIBaseURL:    rec.Config["api_base_url"],
			BotToken:      rec.Config["bot_token"],
			DefaultChatID: rec.Config["default_chat_id"],
		}, httpClient), rec.Priority)
	}
	s.logger.Info("notification provider hot-reloaded", "provider", rec.Provider, "priority", rec.Priority)
}

func providerMeta(name string) (domain.ChannelType, int, bool) {
	switch name {
	case "resend":
		return domain.ChannelEmail, 10, true
	case "smtp":
		return domain.ChannelEmail, 20, true
	case "discord":
		return domain.ChannelWebhook, 10, true
	case "telegram":
		return domain.ChannelWebhook, 20, true
	default:
		return "", 0, false
	}
}

func defaultProviderFields(name string) map[string]string {
	switch name {
	case "resend":
		return map[string]string{"base_url": "https://api.resend.com", "api_key": "", "from_email": "onboarding@resend.dev"}
	case "smtp":
		return map[string]string{"host": "smtp.gmail.com", "port": "587", "username": "", "password": "", "from_email": ""}
	case "discord":
		return map[string]string{"default_webhook_url": "", "username": "Notification Bot", "avatar_url": ""}
	case "telegram":
		return map[string]string{"api_base_url": "https://api.telegram.org", "bot_token": "", "default_chat_id": ""}
	default:
		return map[string]string{}
	}
}

func normalizeSendRequest(req *domain.SendNotificationRequest) error {
	req.Channel = domain.ChannelType(strings.ToUpper(strings.TrimSpace(string(req.Channel))))
	req.Provider = strings.ToLower(strings.TrimSpace(req.Provider))
	req.Recipient = strings.TrimSpace(req.Recipient)
	req.TemplateID = strings.TrimSpace(req.TemplateID)
	if !req.Channel.IsValid() {
		return fmt.Errorf("%w: channel must be one of EMAIL, WEBHOOK, PUSH, SMS", domain.ErrInvalidInput)
	}
	if req.Recipient == "" && req.Channel != domain.ChannelWebhook {
		return fmt.Errorf("%w: recipient is required", domain.ErrInvalidInput)
	}
	if req.Recipient == "" && req.Channel == domain.ChannelWebhook {
		req.Recipient = "default"
	}
	return nil
}

func hashSendRequest(req domain.SendNotificationRequest) string {
	b, _ := json.Marshal(req)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func maskSecret(s string) string {
	if len(s) <= 8 {
		return "••••••••"
	}
	return s[:4] + "••••" + s[len(s)-4:]
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func randomHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
