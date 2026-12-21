package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const protocolVersion = "2024-11-05"

// Config configures the Notification MCP server.
type Config struct {
	BaseURL      string
	APIKey       string
	APIKeys      []string
	GuidePath    string
	MCPGuidePath string
	SchemaPath   string
}

// Server implements a Model Context Protocol (MCP) JSON-RPC 2.0 server over both
// Streamable HTTP (/mcp) and stdio (cmd/mcp) so other AI agents can send emails,
// Discord/Telegram alerts, manage templates, and inspect delivery logs.
type Server struct {
	cfg        Config
	httpClient *http.Client
}

func NewServer(cfg Config, httpClient *http.Client) *Server {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://127.0.0.1:8081"
	}
	if cfg.GuidePath == "" {
		cfg.GuidePath = "AI_GUIDE.md"
	}
	if cfg.MCPGuidePath == "" {
		cfg.MCPGuidePath = "MCP_GUIDE.md"
	}
	if cfg.SchemaPath == "" {
		cfg.SchemaPath = "migrations/001_init_notifications_schema.sql"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Server{cfg: cfg, httpClient: httpClient}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewInProcessClient dispatches MCP HTTP calls directly to the in-process http.Handler.
func NewInProcessClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: inProcessRoundTripper{handler: handler}}
}

type inProcessRoundTripper struct{ handler http.Handler }

func (rt inProcessRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &inMemResponseWriter{header: make(http.Header), code: http.StatusOK}
	r2 := req.Clone(req.Context())
	r2.RequestURI = req.URL.RequestURI()
	rt.handler.ServeHTTP(rec, r2)
	return &http.Response{
		StatusCode: rec.code,
		Status:     fmt.Sprintf("%d %s", rec.code, http.StatusText(rec.code)),
		Header:     rec.header,
		Body:       io.NopCloser(bytes.NewReader(rec.body.Bytes())),
		Request:    req,
	}, nil
}

type inMemResponseWriter struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (w *inMemResponseWriter) Header() http.Header         { return w.header }
func (w *inMemResponseWriter) WriteHeader(statusCode int)  { w.code = statusCode }
func (w *inMemResponseWriter) Write(b []byte) (int, error) { return w.body.Write(b) }

func (s *Server) validToken(provided string) bool {
	if provided == "" {
		return false
	}
	candidates := s.cfg.APIKeys
	if len(candidates) == 0 && s.cfg.APIKey != "" {
		candidates = []string{s.cfg.APIKey}
	}
	if len(candidates) == 0 {
		return true
	}
	pb := []byte(provided)
	for _, k := range candidates {
		if subtle.ConstantTimeCompare(pb, []byte(k)) == 1 {
			return true
		}
	}
	return false
}

// ServeHTTP exposes the MCP server over Streamable HTTP (GET/POST /mcp).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if token == "" {
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if !s.validToken(token) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}

	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":            "notification-service-mcp",
			"protocolVersion": protocolVersion,
			"transport":       "streamable-http",
			"endpoint":        s.cfg.BaseURL + "/mcp",
		})
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error: " + err.Error()}})
		return
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := s.HandleRequest(r.Context(), req)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// ServeStdio runs newline-delimited JSON-RPC 2.0 over stdin/stdout.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error: " + err.Error()}})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		if err := enc.Encode(s.HandleRequest(ctx, req)); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) HandleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
				"serverInfo":      map[string]any{"name": "notification-service-mcp", "version": "1.0.0"},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": toolDefinitions()}}
	case "tools/call":
		return s.handleToolCall(ctx, req)
	case "resources/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": resourceDefinitions()}}
	case "resources/read":
		return s.handleResourceRead(req)
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "check_health",
			"description": "Check Notification Service health, DB connectivity, and active providers per channel (EMAIL: resend/smtp, WEBHOOK: discord/telegram).",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "send_notification",
			"description": "Send a single notification via EMAIL (Resend -> SMTP fallback) or WEBHOOK (Discord / Telegram). Enforces Idempotency-Key.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"idempotency_key": map[string]any{"type": "string", "description": "Unique client retry key"},
					"channel":         map[string]any{"type": "string", "description": "EMAIL | WEBHOOK | PUSH | SMS"},
					"provider":        map[string]any{"type": "string", "description": "Optional override: resend | smtp | discord | telegram"},
					"recipient":       map[string]any{"type": "string", "description": "Email address, Discord webhook URL (or 'default'), or Telegram chat ID"},
					"template_id":     map[string]any{"type": "string", "description": "Optional template ID"},
					"subject":         map[string]any{"type": "string", "description": "Subject or Discord embed title"},
					"body":            map[string]any{"type": "string", "description": "HTML / Markdown / Plaintext body"},
					"format":          map[string]any{"type": "string", "description": "html | markdown | text"},
					"variables":       map[string]any{"type": "object", "description": "Template substitution variables"},
					"sync":            map[string]any{"type": "boolean", "description": "Wait for immediate delivery result"},
				},
				"required": []string{"idempotency_key", "channel", "recipient"},
			},
		},
		{
			"name":        "get_notification",
			"description": "Get delivery status (PENDING, RETRYING, SENT, FAILED) and attempt logs for a notification ID.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"notification_id": map[string]any{"type": "string", "description": "Notification ID (ntf_...)"},
				},
				"required": []string{"notification_id"},
			},
		},
		{
			"name":        "list_templates",
			"description": "List all reusable notification templates stored in Supabase.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "upsert_template",
			"description": "Create or update a reusable {{variable}} notification template.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":      map[string]any{"type": "string"},
					"name":    map[string]any{"type": "string"},
					"channel": map[string]any{"type": "string", "description": "EMAIL | WEBHOOK"},
					"format":  map[string]any{"type": "string", "description": "html | markdown | text"},
					"subject": map[string]any{"type": "string"},
					"body":    map[string]any{"type": "string"},
				},
				"required": []string{"id", "name", "channel", "body"},
			},
		},
		{
			"name":        "get_integration_guide",
			"description": "Return the full AI_GUIDE.md integration specification for this Notification Service.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func resourceDefinitions() []map[string]any {
	return []map[string]any{
		{"uri": "notification://guide/ai", "name": "Notification Service AI Guide", "mimeType": "text/markdown"},
		{"uri": "notification://guide/mcp", "name": "Notification Service MCP Guide", "mimeType": "text/markdown"},
		{"uri": "notification://schema/sql", "name": "Supabase PostgreSQL Schema (notifications)", "mimeType": "text/sql"},
	}
}

func (s *Server) handleResourceRead(req rpcRequest) rpcResponse {
	var params struct{ URI string `json:"uri"` }
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
	}
	var path, mime string
	switch params.URI {
	case "notification://guide/ai":
		path, mime = s.cfg.GuidePath, "text/markdown"
	case "notification://guide/mcp":
		path, mime = s.cfg.MCPGuidePath, "text/markdown"
	case "notification://schema/sql":
		path, mime = s.cfg.SchemaPath, "text/sql"
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown resource URI"}}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32603, Message: err.Error()}}
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]any{"contents": []map[string]any{{"uri": params.URI, "mimeType": mime, "text": string(data)}}},
	}
}

func (s *Server) handleToolCall(ctx context.Context, req rpcRequest) rpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid tool call params"}}
	}

	var text string
	var isErr bool

	switch params.Name {
	case "check_health":
		text, isErr = s.callAPI(ctx, http.MethodGet, "/health", "", nil)
	case "send_notification":
		var args map[string]any
		if err := json.Unmarshal(params.Arguments, &args); err != nil {
			text, isErr = err.Error(), true
		} else {
			idem, _ := args["idempotency_key"].(string)
			delete(args, "idempotency_key")
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/notifications", idem, args)
		}
	case "get_notification":
		var args struct{ NotificationID string `json:"notification_id"` }
		if err := json.Unmarshal(params.Arguments, &args); err != nil || args.NotificationID == "" {
			text, isErr = "notification_id is required", true
		} else {
			text, isErr = s.callAPI(ctx, http.MethodGet, "/api/v1/notifications/"+url.PathEscape(args.NotificationID), "", nil)
		}
	case "list_templates":
		text, isErr = s.callAPI(ctx, http.MethodGet, "/console/api/templates", "", nil)
	case "upsert_template":
		var args map[string]any
		if err := json.Unmarshal(params.Arguments, &args); err != nil {
			text, isErr = err.Error(), true
		} else {
			text, isErr = s.callAPI(ctx, http.MethodPost, "/console/api/templates", "", args)
		}
	case "get_integration_guide":
		data, err := os.ReadFile(s.cfg.GuidePath)
		if err != nil {
			text, isErr = err.Error(), true
		} else {
			text = string(data)
		}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool: " + params.Name}}
	}

	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr},
	}
}

func (s *Server) callAPI(ctx context.Context, method, path, idemKey string, body any) (string, bool) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err.Error(), true
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.BaseURL+path, bodyReader)
	if err != nil {
		return err.Error(), true
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	apiKey := s.cfg.APIKey
	if apiKey == "" && len(s.cfg.APIKeys) > 0 {
		apiKey = s.cfg.APIKeys[0]
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err.Error(), true
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return string(respBytes), resp.StatusCode >= 400
}
