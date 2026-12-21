// Package cache abstracts key/value caching with tag based invalidation
// (ARCHITECTURE.md §8): the in-process memory cache is the default, a
// Redis cache is used when TONKAGO_CACHE_URL is set. The public site
// renderer caches SSR output here and validates its dependencies
// against PostgreSQL before serving a hit.
package cache

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrClosed reports operations on a closed cache.
var ErrClosed = errors.New("cache closed")

// Cache stores string values by key with a TTL and tag based
// invalidation: Set tags the entry, InvalidateTags deletes every entry
// carrying one of the tags. Implementations must be safe for
// concurrent use.
type Cache interface {
	// Get returns the stored value (false when missing or expired).
	Get(ctx context.Context, key string) (string, bool, error)
	// Set stores the value with the TTL under the given tags (one or
	// more; tags drive bulk invalidation).
	Set(ctx context.Context, key, value string, ttl time.Duration, tags ...string) error
	// Delete removes one entry.
	Delete(ctx context.Context, key string) error
	// InvalidateTags deletes every entry tagged with one of the tags.
	InvalidateTags(ctx context.Context, tags ...string) error
	// Clear removes every cache entry.
	Clear(ctx context.Context) error
	// Close releases the underlying connections.
	Close() error
}

// Memory is the in-process cache (default, no external service). A
// janitor goroutine drops expired entries every minute until Close.
type Memory struct {
	mu      sync.RWMutex
	entries map[string]*memoryEntry
	tags    map[string]map[string]struct{}
	done    chan struct{}
	closed  bool
}

type memoryEntry struct {
	value     string
	expiresAt time.Time
}

// NewMemory creates the memory cache and starts the expiry janitor.
func NewMemory() *Memory {
	m := &Memory{
		entries: map[string]*memoryEntry{},
		tags:    map[string]map[string]struct{}{},
		done:    make(chan struct{}),
	}
	go m.janitor()
	return m
}

func (m *Memory) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return "", false, ErrClosed
	}
	entry, ok := m.entries[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return "", false, nil
	}
	return entry.value, true, nil
}

func (m *Memory) Set(_ context.Context, key, value string, ttl time.Duration, tags ...string) error {
	if ttl <= 0 {
		ttl = time.Hour
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	m.entries[key] = &memoryEntry{value: value, expiresAt: time.Now().Add(ttl)}
	for _, tag := range tags {
		set, ok := m.tags[tag]
		if !ok {
			set = map[string]struct{}{}
			m.tags[tag] = set
		}
		set[key] = struct{}{}
	}
	return nil
}

func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	m.remove(key)
	return nil
}

func (m *Memory) InvalidateTags(_ context.Context, tags ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	for _, tag := range tags {
		for key := range m.tags[tag] {
			m.remove(key)
		}
		delete(m.tags, tag)
	}
	return nil
}

func (m *Memory) Clear(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	m.entries = map[string]*memoryEntry{}
	m.tags = map[string]map[string]struct{}{}
	return nil
}

func (m *Memory) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	close(m.done)
	return nil
}

// remove deletes the key and its tag memberships; the caller holds the
// write lock.
func (m *Memory) remove(key string) {
	delete(m.entries, key)
	for tag, members := range m.tags {
		delete(members, key)
		if len(members) == 0 {
			delete(m.tags, tag)
		}
	}
}

func (m *Memory) janitor() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.done:
			return
		case now := <-ticker.C:
			m.mu.Lock()
			for key, entry := range m.entries {
				if now.After(entry.expiresAt) {
					m.remove(key)
				}
			}
			m.mu.Unlock()
		}
	}
}
