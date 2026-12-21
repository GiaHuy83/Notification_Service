package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"notification-service/internal/adapter/provider"
	"notification-service/internal/adapter/provider/discord"
	"notification-service/internal/adapter/provider/resend"
	"notification-service/internal/adapter/storage/memory"
	"notification-service/internal/domain"
	"notification-service/internal/service"
	"notification-service/internal/template"
)

type stubEmailProvider struct {
	name  string
	calls atomic.Int32
	fn    func(ctx context.Context, p domain.NotificationPayload) (*domain.ProviderResult, error)
}

func (s *stubEmailProvider) Name() string                { return s.name }
func (s *stubEmailProvider) Channel() domain.ChannelType { return domain.ChannelEmail }
func (s *stubEmailProvider) Send(ctx context.Context, p domain.NotificationPayload) (*domain.ProviderResult, error) {
	s.calls.Add(1)
	return s.fn(ctx, p)
}

func TestNotification_StrictIdempotency(t *testing.T) {
	var discordCalls atomic.Int32
	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		discordCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "disc_msg_1001"})
	}))
	defer discordSrv.Close()

	repo := memory.New()
	reg := provider.NewRegistry()
	_ = reg.Register(discord.New(discord.Config{DefaultWebhookURL: discordSrv.URL}, discordSrv.Client()), 10)
	svc := service.NewNotificationService(repo, reg, template.NewEngine(), 2, 5*time.Millisecond, nil)

	req := domain.SendNotificationRequest{
		Channel:   domain.ChannelWebhook,
		Provider:  "discord",
		Recipient: "default",
		Subject:   "Order Paid",
		Body:      "Order #1 succeeded",
		Sync:      true,
	}

	// 1. First send succeeds
	n1, replayed1, err := svc.SendNotification(context.Background(), "idem-disc-1", req)
	if err != nil {
		t.Fatalf("first send failed: %v", err)
	}
	if replayed1 || n1.Status != domain.StatusSent || n1.ExternalID != "disc_msg_1001" {
		t.Fatalf("unexpected first result: replayed=%v status=%s ext=%s", replayed1, n1.Status, n1.ExternalID)
	}

	// 2. Retry with identical key + identical payload -> replayed, Discord NOT called twice!
	n2, replayed2, err := svc.SendNotification(context.Background(), "idem-disc-1", req)
	if err != nil {
		t.Fatalf("second send failed: %v", err)
	}
	if !replayed2 || n2.ID != n1.ID {
		t.Fatalf("expected idempotent replay, got replayed=%v id=%s", replayed2, n2.ID)
	}
	if got := discordCalls.Load(); got != 1 {
		t.Fatalf("Discord webhook called %d times, want 1", got)
	}

	// 3. Same key + different body -> 409 ErrIdempotencyConflict
	modified := req
	modified.Body = "Different message!"
	_, _, err = svc.SendNotification(context.Background(), "idem-disc-1", modified)
	if !errors.Is(err, domain.ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}
}

func TestNotification_ProviderFallbackOnTransient5xx(t *testing.T) {
	// Primary Resend server returns 503 Service Unavailable (transient)
	var resendCalls atomic.Int32
	resendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resendCalls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"upstream overloaded"}`))
	}))
	defer resendSrv.Close()

	// Secondary fallback email provider succeeds immediately
	fallback := &stubEmailProvider{
		name: "smtp",
		fn: func(_ context.Context, p domain.NotificationPayload) (*domain.ProviderResult, error) {
			return &domain.ProviderResult{ExternalID: "smtp_ok_1", HTTPStatus: 250, RawResponse: "250 OK"}, nil
		},
	}

	repo := memory.New()
	reg := provider.NewRegistry()
	_ = reg.Register(resend.New(resend.Config{BaseURL: resendSrv.URL, APIKey: "re_test"}, resendSrv.Client()), 10)
	_ = reg.Register(fallback, 20)

	svc := service.NewNotificationService(repo, reg, template.NewEngine(), 2, 5*time.Millisecond, nil)

	n, _, err := svc.SendNotification(context.Background(), "idem-fallback-1", domain.SendNotificationRequest{
		Channel:   domain.ChannelEmail,
		Recipient: "user@example.com",
		Subject:   "Fallback Test",
		Body:      "<p>Hello</p>",
		Sync:      true,
	})
	if err != nil {
		t.Fatalf("SendNotification error: %v", err)
	}
	if n.Status != domain.StatusSent || n.Provider != "smtp" || n.ExternalID != "smtp_ok_1" {
		t.Fatalf("expected fallback to smtp to succeed; got status=%s provider=%s ext=%s", n.Status, n.Provider, n.ExternalID)
	}
	if resendCalls.Load() != 2 {
		t.Fatalf("expected primary resend retried 2 times before fallback, got %d", resendCalls.Load())
	}
	if fallback.calls.Load() != 1 {
		t.Fatalf("expected fallback smtp called once, got %d", fallback.calls.Load())
	}
	if len(n.Attempts) != 3 {
		t.Fatalf("expected 3 attempt audit rows (2 resend failed + 1 smtp sent), got %d", len(n.Attempts))
	}
}

func TestNotification_Permanent4xxNoRetry(t *testing.T) {
	var resendCalls atomic.Int32
	resendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resendCalls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid email address"}`))
	}))
	defer resendSrv.Close()

	fallback := &stubEmailProvider{
		name: "smtp",
		fn: func(_ context.Context, _ domain.NotificationPayload) (*domain.ProviderResult, error) {
			return &domain.ProviderResult{ExternalID: "should_not_run"}, nil
		},
	}

	repo := memory.New()
	reg := provider.NewRegistry()
	_ = reg.Register(resend.New(resend.Config{BaseURL: resendSrv.URL, APIKey: "re_test"}, resendSrv.Client()), 10)
	_ = reg.Register(fallback, 20)

	svc := service.NewNotificationService(repo, reg, template.NewEngine(), 3, 5*time.Millisecond, nil)

	n, _, err := svc.SendNotification(context.Background(), "idem-4xx-1", domain.SendNotificationRequest{
		Channel:   domain.ChannelEmail,
		Recipient: "bad-email",
		Subject:   "Test",
		Body:      "Body",
		Sync:      true,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if n.Status != domain.StatusFailed {
		t.Fatalf("expected FAILED, got %s", n.Status)
	}
	if resendCalls.Load() != 1 {
		t.Fatalf("permanent 4xx must NOT retry; got %d calls", resendCalls.Load())
	}
	if fallback.calls.Load() != 0 {
		t.Fatalf("permanent 4xx must NOT trigger fallback; got %d calls", fallback.calls.Load())
	}
}

func TestNotification_BatchLimit(t *testing.T) {
	repo := memory.New()
	reg := provider.NewRegistry()
	svc := service.NewNotificationService(repo, reg, template.NewEngine(), 1, time.Millisecond, nil)

	items := make([]domain.SendNotificationRequest, 101)
	_, err := svc.SendBatch(context.Background(), "batch-too-big", domain.BatchNotificationRequest{Items: items})
	if !errors.Is(err, domain.ErrBatchLimitExceeded) {
		t.Fatalf("expected ErrBatchLimitExceeded, got %v", err)
	}
}
