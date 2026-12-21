package httpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"notification-service/internal/adapter/console"
	httpserver "notification-service/internal/adapter/http"
	"notification-service/internal/adapter/mcp"
	"notification-service/internal/adapter/provider"
	"notification-service/internal/adapter/storage/memory"
	"notification-service/internal/service"
	"notification-service/internal/template"
)

func TestHTTP_ConsoleAndMCP(t *testing.T) {
	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "disc_live_42"})
	}))
	defer discordSrv.Close()

	repo := memory.New()
	reg := provider.NewRegistry()
	svc := service.NewNotificationService(repo, reg, template.NewEngine(), 2, 5*time.Millisecond, nil)
	apiSrv := httpserver.New(svc, []string{"notif-key"}, nil)
	apiSrv.MountConsole(console.NewHandler(svc, []string{"notif-key"}, "http://localhost:8081", "notifications"))
	apiSrv.MountMCP(mcp.NewServer(mcp.Config{
		BaseURL: "http://localhost:8081",
		APIKey:  "notif-key",
		APIKeys: []string{"notif-key"},
	}, mcp.NewInProcessClient(apiSrv)))

	// 1. GET /health -> 200 OK
	rec := httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}

	// 2. GET /console -> 200 OK HTML
	rec = httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/console", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /console = %d, want 200", rec.Code)
	}

	// 3. Hot-reload Discord provider via Console API -> 200 OK
	provPayload := `{"enabled":true,"priority":10,"config":{"default_webhook_url":"` + discordSrv.URL + `","username":"AlertBot"}}`
	req := httptest.NewRequest(http.MethodPut, "/console/api/providers/discord", bytes.NewBufferString(provPayload))
	req.Header.Set("X-API-Key", "notif-key")
	rec = httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /console/api/providers/discord = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 4. Create Template via Console API -> 200 OK
	tplPayload := `{"id":"order_alert","name":"Order Alert","channel":"WEBHOOK","format":"markdown","subject":"Order {{order_id}}","body":"Paid by {{user_name}}"}`
	req = httptest.NewRequest(http.MethodPost, "/console/api/templates", bytes.NewBufferString(tplPayload))
	req.Header.Set("X-API-Key", "notif-key")
	rec = httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /console/api/templates = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 5. Send Notification using Template via REST API -> 200 OK (sync=true)
	sendPayload := `{"channel":"WEBHOOK","provider":"discord","recipient":"default","template_id":"order_alert","variables":{"order_id":"ORD-99","user_name":"Huy"},"sync":true}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/notifications", bytes.NewBufferString(sendPayload))
	req.Header.Set("X-API-Key", "notif-key")
	req.Header.Set("Idempotency-Key", "http-test-1")
	rec = httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/notifications = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 6. MCP POST /mcp tools/call check_health -> 200 OK
	mcpReq := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check_health","arguments":{}}}`
	req = httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(mcpReq))
	req.Header.Set("X-API-Key", "notif-key")
	rec = httptest.NewRecorder()
	apiSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /mcp = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}
