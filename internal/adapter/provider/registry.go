package provider

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"notification-service/internal/domain"
)

type entry struct {
	provider domain.NotificationProvider
	priority int
}

// Registry is the Factory with Priority-Ordered Fallback Support per Channel.
// Lower priority integer = tried first (e.g., Resend priority=10 -> SMTP priority=20).
type Registry struct {
	mu      sync.RWMutex
	byName  map[string]entry
}

// NewRegistry creates an empty ProviderRegistry.
func NewRegistry() *Registry {
	return &Registry{
		byName: make(map[string]entry),
	}
}

// Register registers or updates a NotificationProvider with its fallback priority.
func (r *Registry) Register(p domain.NotificationProvider, priority int) error {
	if p == nil {
		return fmt.Errorf("cannot register nil provider")
	}
	name := strings.ToLower(strings.TrimSpace(p.Name()))
	if name == "" {
		return fmt.Errorf("provider name cannot be empty")
	}
	if priority <= 0 {
		priority = 10
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byName[name] = entry{provider: p, priority: priority}
	return nil
}

// Unregister removes a provider from active routing.
func (r *Registry) Unregister(name string) {
	key := strings.ToLower(strings.TrimSpace(name))
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byName, key)
}

// ResolveChain returns the ordered list of providers to try for a channel.
// If preferredProvider is specified, it is placed first (if registered for that channel),
// followed by remaining providers on the same channel ordered by ascending priority.
func (r *Registry) ResolveChain(channel domain.ChannelType, preferredProvider string) ([]domain.NotificationProvider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	pref := strings.ToLower(strings.TrimSpace(preferredProvider))
	var entries []entry
	var preferred *entry

	for name, e := range r.byName {
		if e.provider.Channel() != channel {
			continue
		}
		if pref != "" && name == pref {
			cp := e
			preferred = &cp
			continue
		}
		entries = append(entries, e)
	}

	if pref != "" && preferred == nil {
		return nil, fmt.Errorf("%w: provider %q not enabled for channel %s", domain.ErrProviderNotFound, preferredProvider, channel)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].priority != entries[j].priority {
			return entries[i].priority < entries[j].priority
		}
		return entries[i].provider.Name() < entries[j].provider.Name()
	})

	chain := make([]domain.NotificationProvider, 0, len(entries)+1)
	if preferred != nil {
		chain = append(chain, preferred.provider)
	}
	for _, e := range entries {
		chain = append(chain, e.provider)
	}

	if len(chain) == 0 {
		return nil, fmt.Errorf("%w: no enabled providers for channel %s", domain.ErrProviderNotFound, channel)
	}
	return chain, nil
}

// ListByChannel returns active provider names grouped by channel.
func (r *Registry) ListByChannel() map[string][]string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	grouped := make(map[string][]entry)
	for _, e := range r.byName {
		ch := string(e.provider.Channel())
		grouped[ch] = append(grouped[ch], e)
	}

	out := make(map[string][]string, len(grouped))
	for ch, list := range grouped {
		sort.Slice(list, func(i, j int) bool {
			if list[i].priority != list[j].priority {
				return list[i].priority < list[j].priority
			}
			return list[i].provider.Name() < list[j].provider.Name()
		})
		names := make([]string, 0, len(list))
		for _, e := range list {
			names = append(names, e.provider.Name())
		}
		out[ch] = names
	}
	return out
}
