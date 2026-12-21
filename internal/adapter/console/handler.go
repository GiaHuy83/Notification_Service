package console

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"notification-service/internal/domain"
	"notification-service/internal/service"
)

// Handler serves the embedded Notification Admin Console (/console) and its
// protected management API (/console/api/*).
type Handler struct {
	svc      *service.NotificationService
	apiKeys  []string
	appURL   string
	dbSchema string
	mux      *http.ServeMux
}

func NewHandler(svc *service.NotificationService, apiKeys []string, appURL, dbSchema string) *Handler {
	h := &Handler{
		svc:      svc,
		apiKeys:  apiKeys,
		appURL:   strings.TrimRight(appURL, "/"),
		dbSchema: dbSchema,
		mux:      http.NewServeMux(),
	}

	h.mux.HandleFunc("GET /console", h.handleUI)
	h.mux.HandleFunc("GET /console/", h.handleUI)
	h.mux.Handle("GET /console/api/overview", h.requireAuth(http.HandlerFunc(h.handleOverview)))
	h.mux.Handle("GET /console/api/notifications", h.requireAuth(http.HandlerFunc(h.handleListNotifications)))
	h.mux.Handle("GET /console/api/providers", h.requireAuth(http.HandlerFunc(h.handleListProviders)))
	h.mux.Handle("PUT /console/api/providers/{provider}", h.requireAuth(http.HandlerFunc(h.handleSaveProvider)))
	h.mux.Handle("GET /console/api/templates", h.requireAuth(http.HandlerFunc(h.handleListTemplates)))
	h.mux.Handle("POST /console/api/templates", h.requireAuth(http.HandlerFunc(h.handleUpsertTemplate)))
	h.mux.Handle("DELETE /console/api/templates/{id}", h.requireAuth(http.HandlerFunc(h.handleDeleteTemplate)))

	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if token == "" {
			auth := r.Header.Get("Authorization")
			if strings.HasPrefix(auth, "Bearer ") {
				token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if token == "" || !h.validKey(token) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized: invalid API key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) validKey(provided string) bool {
	pb := []byte(provided)
	for _, k := range h.apiKeys {
		if subtle.ConstantTimeCompare(pb, []byte(k)) == 1 {
			return true
		}
	}
	return false
}

func (h *Handler) handleUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(consoleHTML))
}

func (h *Handler) handleOverview(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.GetStats(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app_url":          h.appURL,
		"db_schema":        h.dbSchema,
		"active_providers": h.svc.ActiveProvidersByChannel(),
		"stats":            stats,
	})
}

func (h *Handler) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	items, total, err := h.svc.ListNotifications(r.Context(), domain.ListNotificationsFilter{
		Status:  domain.NotificationStatus(strings.ToUpper(strings.TrimSpace(q.Get("status")))),
		Channel: domain.ChannelType(strings.ToUpper(strings.TrimSpace(q.Get("channel")))),
		Search:  strings.TrimSpace(q.Get("search")),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if items == nil {
		items = []*domain.Notification{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *Handler) handleListProviders(w http.ResponseWriter, r *http.Request) {
	configs, err := h.svc.ListProviderConfigs(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": configs})
}

func (h *Handler) handleSaveProvider(w http.ResponseWriter, r *http.Request) {
	providerName := r.PathValue("provider")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "failed to read body"})
		return
	}
	var req struct {
		Enabled  bool              `json:"enabled"`
		Priority int               `json:"priority"`
		Config   map[string]string `json:"config"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	if err := h.svc.SaveProviderConfig(r.Context(), providerName, req.Enabled, req.Priority, req.Config); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":            true,
		"provider":         strings.ToLower(providerName),
		"enabled":          req.Enabled,
		"active_providers": h.svc.ActiveProvidersByChannel(),
	})
}

func (h *Handler) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListTemplates(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.Template{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) handleUpsertTemplate(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "failed to read body"})
		return
	}
	var tpl domain.Template
	if err := json.Unmarshal(body, &tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	if err := h.svc.UpsertTemplate(r.Context(), tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "template": tpl})
}

func (h *Handler) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.DeleteTemplate(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
