package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"notification-service/internal/domain"
)

// Config holds Telegram Bot API credentials.
type Config struct {
	APIBaseURL    string
	BotToken      string
	DefaultChatID string
}

// Adapter implements domain.NotificationProvider for Telegram Bot API (ChannelWebhook).
type Adapter struct {
	cfg        Config
	httpClient *http.Client
}

// New creates a Telegram Bot adapter.
func New(cfg Config, httpClient *http.Client) *Adapter {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "https://api.telegram.org"
	}
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Adapter{cfg: cfg, httpClient: httpClient}
}

func (a *Adapter) Name() string {
	return "telegram"
}

func (a *Adapter) Channel() domain.ChannelType {
	return domain.ChannelWebhook
}

func (a *Adapter) Send(ctx context.Context, payload domain.NotificationPayload) (*domain.ProviderResult, error) {
	if a.cfg.BotToken == "" {
		return nil, &domain.DeliveryError{HTTPStatus: 400, Transient: false, Message: "telegram bot_token is not configured"}
	}
	chatID := strings.TrimSpace(payload.Recipient)
	if chatID == "" || strings.EqualFold(chatID, "default") || strings.HasPrefix(chatID, "http") {
		chatID = strings.TrimSpace(a.cfg.DefaultChatID)
	}
	if chatID == "" {
		return nil, &domain.DeliveryError{HTTPStatus: 400, Transient: false, Message: "telegram chat_id is missing"}
	}

	text := payload.Body
	if strings.TrimSpace(payload.Subject) != "" {
		if strings.EqualFold(payload.Format, "html") {
			text = "<b>" + payload.Subject + "</b>\n\n" + payload.Body
		} else {
			text = payload.Subject + "\n\n" + payload.Body
		}
	}

	reqBody := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	switch strings.ToLower(payload.Format) {
	case "html":
		reqBody["parse_mode"] = "HTML"
	case "markdown":
		reqBody["parse_mode"] = "Markdown"
	}

	rawReq, err := json.Marshal(reqBody)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: err.Error(), Cause: err}
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", a.cfg.APIBaseURL, a.cfg.BotToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: err.Error(), Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: true, Message: "telegram network error: " + err.Error(), Cause: err}
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	rawResp := string(respBytes)

	if resp.StatusCode >= 400 {
		transient := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, &domain.DeliveryError{
			HTTPStatus:  resp.StatusCode,
			Transient:   transient,
			Message:     fmt.Sprintf("telegram HTTP %d: %s", resp.StatusCode, rawResp),
			RawResponse: rawResp,
		}
	}

	var parsed struct {
		OK     bool `json:"ok"`
		Result struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	_ = json.Unmarshal(respBytes, &parsed)

	extID := ""
	if parsed.Result.MessageID > 0 {
		extID = strconv.FormatInt(parsed.Result.MessageID, 10)
	}

	return &domain.ProviderResult{
		ExternalID:  extID,
		HTTPStatus:  resp.StatusCode,
		RawResponse: rawResp,
	}, nil
}
