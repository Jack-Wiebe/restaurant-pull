package cache

import (
	"sync"
	"testing"
	"time"
)

func TestCacheTTLAndClear(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	c := New[string, int](4, time.Minute)
	c.now = func() time.Time { return now }

	c.Set("a", 1)
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("Get(a) = %v,%v, want 1,true", got, ok)
	}
	now = now.Add(61 * time.Second)
	if got, ok := c.Get("a"); ok {
		t.Fatalf("Get(a) after TTL = %v,%v, want miss", got, ok)
	}
	c.Set("b", 2)
	c.Clear()
	if got, ok := c.Get("b"); ok {
		t.Fatalf("Get(b) after Clear = %v,%v, want miss", got, ok)
	}
}

func TestCacheEvictsOldestWhenFull(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	c := New[string, int](2, time.Hour)
	c.now = func() time.Time { return now }

	c.Set("a", 1)
	now = now.Add(time.Minute)
	c.Set("b", 2)
	now = now.Add(time.Minute)
	c.Set("c", 3)

	if got, ok := c.Get("a"); ok {
		t.Errorf("Get(a) = %v,%v, want evicted", got, ok)
	}
	if got, ok := c.Get("b"); !ok || got != 2 {
		t.Errorf("Get(b) = %v,%v, want 2,true", got, ok)
	}
	if got, ok := c.Get("c"); !ok || got != 3 {
		t.Errorf("Get(c) = %v,%v, want 3,true", got, ok)
	}
}

func TestCacheNilReceiverAndConcurrentAccess(t *testing.T) {
	var nilCache *Cache[string, int]
	nilCache.Set("a", 1)
	if _, ok := nilCache.Get("a"); ok {
		t.Error("nil cache Get returned hit")
	}
	nilCache.Clear()

	c := New[string, int](64, time.Minute)
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				key := string(rune('a' + i%26))
				c.Set(key, worker+i)
				_, _ = c.Get(key)
			}
		}(worker)
	}
	wg.Wait()
}
