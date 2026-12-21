package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"notification-service/internal/domain"
)

// Config holds Discord Webhook settings.
type Config struct {
	DefaultWebhookURL string
	Username          string
	AvatarURL         string
}

// Adapter implements domain.NotificationProvider for Discord Webhooks (ChannelWebhook).
// Recipient can be a full Discord Webhook URL (`https://discord.com/api/webhooks/...`),
// or `"default"` / empty to use `DefaultWebhookURL`.
type Adapter struct {
	cfg        Config
	httpClient *http.Client
}

// New creates a Discord Webhook adapter.
func New(cfg Config, httpClient *http.Client) *Adapter {
	if cfg.Username == "" {
		cfg.Username = "Notification Bot"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Adapter{cfg: cfg, httpClient: httpClient}
}

func (a *Adapter) Name() string {
	return "discord"
}

func (a *Adapter) Channel() domain.ChannelType {
	return domain.ChannelWebhook
}

func (a *Adapter) Send(ctx context.Context, payload domain.NotificationPayload) (*domain.ProviderResult, error) {
	targetURL := strings.TrimSpace(payload.Recipient)
	if targetURL == "" || strings.EqualFold(targetURL, "default") || !strings.HasPrefix(targetURL, "http") {
		targetURL = strings.TrimSpace(a.cfg.DefaultWebhookURL)
	}
	if targetURL == "" {
		return nil, &domain.DeliveryError{
			HTTPStatus: 400,
			Transient:  false,
			Message:    "discord webhook URL is missing (provide full URL as recipient or set DISCORD_DEFAULT_WEBHOOK_URL)",
		}
	}

	// Request ?wait=true so Discord returns the created message object & ID.
	if !strings.Contains(targetURL, "wait=") {
		if strings.Contains(targetURL, "?") {
			targetURL += "&wait=true"
		} else {
			targetURL += "?wait=true"
		}
	}

	body := map[string]any{
		"username": a.cfg.Username,
	}
	if a.cfg.AvatarURL != "" {
		body["avatar_url"] = a.cfg.AvatarURL
	}

	// Send rich embed when a subject is provided; otherwise send plain markdown content.
	if strings.TrimSpace(payload.Subject) != "" {
		body["embeds"] = []map[string]any{
			{
				"title":       payload.Subject,
				"description": payload.Body,
				"color":       3447003, // Discord Blurple/Blue
				"timestamp":   time.Now().UTC().Format(time.RFC3339),
			},
		}
	} else {
		body["content"] = payload.Body
	}

	rawReq, err := json.Marshal(body)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: err.Error(), Cause: err}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(rawReq))
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: err.Error(), Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: true, Message: "discord network error: " + err.Error(), Cause: err}
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	rawResp := string(respBytes)

	if resp.StatusCode >= 400 {
		transient := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, &domain.DeliveryError{
			HTTPStatus:  resp.StatusCode,
			Transient:   transient,
			Message:     fmt.Sprintf("discord HTTP %d: %s", resp.StatusCode, rawResp),
			RawResponse: rawResp,
		}
	}

	var parsed struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(respBytes, &parsed)

	return &domain.ProviderResult{
		ExternalID:  parsed.ID,
		HTTPStatus:  resp.StatusCode,
		RawResponse: rawResp,
	}, nil
}
