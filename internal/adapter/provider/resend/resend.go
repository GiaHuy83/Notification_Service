package resend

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

// Config holds Resend API credentials.
type Config struct {
	BaseURL   string
	APIKey    string
	FromEmail string
}

// Adapter implements domain.NotificationProvider for Resend Email API.
type Adapter struct {
	cfg        Config
	httpClient *http.Client
}

// New creates a Resend adapter.
func New(cfg Config, httpClient *http.Client) *Adapter {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.resend.com"
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.FromEmail == "" {
		cfg.FromEmail = "onboarding@resend.dev"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Adapter{cfg: cfg, httpClient: httpClient}
}

func (a *Adapter) Name() string {
	return "resend"
}

func (a *Adapter) Channel() domain.ChannelType {
	return domain.ChannelEmail
}

func (a *Adapter) Send(ctx context.Context, payload domain.NotificationPayload) (*domain.ProviderResult, error) {
	bodyMap := map[string]any{
		"from":    a.cfg.FromEmail,
		"to":      []string{payload.Recipient},
		"subject": payload.Subject,
	}
	if strings.EqualFold(payload.Format, "text") {
		bodyMap["text"] = payload.Body
	} else {
		bodyMap["html"] = payload.Body
	}

	rawReq, err := json.Marshal(bodyMap)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: "marshal resend payload: " + err.Error(), Cause: err}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.BaseURL+"/emails", bytes.NewReader(rawReq))
	if err != nil {
		return nil, &domain.DeliveryError{Transient: false, Message: err.Error(), Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, &domain.DeliveryError{Transient: true, Message: "resend network error: " + err.Error(), Cause: err}
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	rawResp := string(respBytes)

	if resp.StatusCode >= 400 {
		transient := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, &domain.DeliveryError{
			HTTPStatus:  resp.StatusCode,
			Transient:   transient,
			Message:     fmt.Sprintf("resend HTTP %d: %s", resp.StatusCode, rawResp),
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
