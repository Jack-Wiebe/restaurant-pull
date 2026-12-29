// Package cache provides a tiny bounded in-memory TTL cache used by resolver
// clients for repeated local test-bench lookups.
package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	value     V
	expiresAt time.Time
}

// Cache is a mutex-protected bounded TTL cache. A nil *Cache is a safe no-op.
type Cache[K comparable, V any] struct {
	mu         sync.Mutex
	entries    map[K]entry[V]
	maxEntries int
	ttl        time.Duration
	now        func() time.Time
}

// New creates a cache bounded to maxEntries with the given TTL.
func New[K comparable, V any](maxEntries int, ttl time.Duration) *Cache[K, V] {
	if maxEntries <= 0 {
		maxEntries = 1
	}
	return &Cache[K, V]{
		entries:    make(map[K]entry[V]),
		maxEntries: maxEntries,
		ttl:        ttl,
		now:        time.Now,
	}
}

// Get returns a live cached value, dropping expired entries.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	var zero V
	if c == nil {
		return zero, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.entries[key]
	if !ok {
		return zero, false
	}
	if c.isExpired(item) {
		delete(c.entries, key)
		return zero, false
	}
	return item.value, true
}

// Set stores a value, evicting expired/oldest entries when full.
func (c *Cache[K, V]) Set(key K, value V) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[K]entry[V])
	}
	now := c.now()
	c.evictForInsert(now)
	c.entries[key] = entry[V]{value: value, expiresAt: now.Add(c.ttl)}
}

// Clear removes every cached entry.
func (c *Cache[K, V]) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[K]entry[V])
}

func (c *Cache[K, V]) isExpired(item entry[V]) bool {
	return c.ttl > 0 && !c.now().Before(item.expiresAt)
}

func (c *Cache[K, V]) evictForInsert(now time.Time) {
	if c.ttl > 0 {
		for key, item := range c.entries {
			if !now.Before(item.expiresAt) {
				delete(c.entries, key)
			}
		}
	}
	for len(c.entries) >= c.maxEntries {
		var oldestKey K
		var oldestTime time.Time
		first := true
		for key, item := range c.entries {
			if first || item.expiresAt.Before(oldestTime) {
				oldestKey = key
				oldestTime = item.expiresAt
				first = false
			}
		}
		if first {
			break
		}
		delete(c.entries, oldestKey)
	}
}
