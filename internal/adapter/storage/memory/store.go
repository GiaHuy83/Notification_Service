package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"notification-service/internal/domain"
)

// Store is a thread-safe in-memory implementation of domain.NotificationRepository
// for unit testing and zero-DB local smoke tests.
type Store struct {
	mu              sync.RWMutex
	byID            map[string]*domain.Notification
	byIdemKey       map[string]string
	attempts        map[string][]domain.NotificationAttempt
	templates       map[string]domain.Template
	providerConfigs map[string]domain.ProviderConfigRecord
}

func New() *Store {
	return &Store{
		byID:            make(map[string]*domain.Notification),
		byIdemKey:       make(map[string]string),
		attempts:        make(map[string][]domain.NotificationAttempt),
		templates:       make(map[string]domain.Template),
		providerConfigs: make(map[string]domain.ProviderConfigRecord),
	}
}

func (s *Store) Ping(_ context.Context) error { return nil }

func (s *Store) CreateNotification(_ context.Context, n *domain.Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byIdemKey[n.IdempotencyKey]; exists {
		return domain.ErrIdempotencyConflict
	}
	cp := cloneNotif(n)
	s.byID[cp.ID] = cp
	s.byIdemKey[cp.IdempotencyKey] = cp.ID
	return nil
}

func (s *Store) GetNotificationByID(_ context.Context, id string) (*domain.Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.byID[id]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	return cloneNotif(n), nil
}

func (s *Store) GetNotificationByIdempotencyKey(_ context.Context, key string) (*domain.Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byIdemKey[key]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	return cloneNotif(s.byID[id]), nil
}

func (s *Store) UpdateNotificationStatus(_ context.Context, id string, status domain.NotificationStatus, provider, externalID, lastError string, attemptCount int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.byID[id]
	if !ok {
		return domain.ErrNotificationNotFound
	}
	n.Status = status
	if provider != "" {
		n.Provider = provider
	}
	if externalID != "" {
		n.ExternalID = externalID
	}
	n.LastError = lastError
	n.AttemptCount = attemptCount
	now := time.Now().UTC()
	if status == domain.StatusSent && n.SentAt == nil {
		n.SentAt = &now
	}
	n.UpdatedAt = now
	return nil
}

func (s *Store) RecordAttempt(_ context.Context, a domain.NotificationAttempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	a.ID = int64(len(s.attempts[a.NotificationID]) + 1)
	s.attempts[a.NotificationID] = append(s.attempts[a.NotificationID], a)
	return nil
}

func (s *Store) ListAttempts(_ context.Context, notificationID string) ([]domain.NotificationAttempt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.attempts[notificationID]
	out := make([]domain.NotificationAttempt, len(list))
	copy(out, list)
	return out, nil
}

func (s *Store) ListNotifications(_ context.Context, filter domain.ListNotificationsFilter) ([]*domain.Notification, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	var matched []*domain.Notification
	for _, n := range s.byID {
		if filter.Status != "" && n.Status != filter.Status {
			continue
		}
		if filter.Channel != "" && n.Channel != filter.Channel {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(n.ID), search) &&
			!strings.Contains(strings.ToLower(n.Recipient), search) &&
			!strings.Contains(strings.ToLower(n.Subject), search) &&
			!strings.Contains(strings.ToLower(n.TemplateID), search) {
			continue
		}
		matched = append(matched, cloneNotif(n))
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].CreatedAt.After(matched[j].CreatedAt) })
	total := int64(len(matched))
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(matched) {
		return []*domain.Notification{}, total, nil
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end], total, nil
}

func (s *Store) GetStats(_ context.Context) (*domain.NotificationStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := &domain.NotificationStats{}
	for _, n := range s.byID {
		stats.TotalCount++
		switch n.Status {
		case domain.StatusSent:
			stats.SentCount++
		case domain.StatusPending:
			stats.PendingCount++
		case domain.StatusRetrying:
			stats.RetryingCount++
		case domain.StatusFailed:
			stats.FailedCount++
		}
	}
	return stats, nil
}

func (s *Store) UpsertTemplate(_ context.Context, tpl domain.Template) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if existing, ok := s.templates[tpl.ID]; ok {
		tpl.CreatedAt = existing.CreatedAt
	} else {
		tpl.CreatedAt = now
	}
	tpl.UpdatedAt = now
	s.templates[tpl.ID] = tpl
	return nil
}

func (s *Store) GetTemplate(_ context.Context, id string) (*domain.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.templates[id]
	if !ok {
		return nil, domain.ErrTemplateNotFound
	}
	cp := t
	return &cp, nil
}

func (s *Store) ListTemplates(_ context.Context) ([]domain.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Template, 0, len(s.templates))
	for _, t := range s.templates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) DeleteTemplate(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.templates, id)
	return nil
}

func (s *Store) UpsertProviderConfig(_ context.Context, rec domain.ProviderConfigRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(rec.Provider))
	rec.Provider = key
	rec.UpdatedAt = time.Now().UTC()
	s.providerConfigs[key] = cloneProviderConfig(rec)
	return nil
}

func (s *Store) GetProviderConfig(_ context.Context, provider string) (*domain.ProviderConfigRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.providerConfigs[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return nil, domain.ErrProviderNotFound
	}
	cp := cloneProviderConfig(rec)
	return &cp, nil
}

func (s *Store) ListProviderConfigs(_ context.Context) ([]domain.ProviderConfigRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ProviderConfigRecord, 0, len(s.providerConfigs))
	for _, r := range s.providerConfigs {
		out = append(out, cloneProviderConfig(r))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].Provider < out[j].Provider
	})
	return out, nil
}

func cloneNotif(n *domain.Notification) *domain.Notification {
	cp := *n
	if n.SentAt != nil {
		t := *n.SentAt
		cp.SentAt = &t
	}
	if n.Metadata != nil {
		cp.Metadata = make(map[string]string, len(n.Metadata))
		for k, v := range n.Metadata {
			cp.Metadata[k] = v
		}
	}
	return &cp
}

func cloneProviderConfig(r domain.ProviderConfigRecord) domain.ProviderConfigRecord {
	cp := r
	cp.Config = make(map[string]string, len(r.Config))
	for k, v := range r.Config {
		cp.Config[k] = v
	}
	return cp
}
