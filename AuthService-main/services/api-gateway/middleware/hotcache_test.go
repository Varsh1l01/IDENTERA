package middleware

import (
	"testing"
	"time"
)

func TestTTLCacheExpiry(t *testing.T) {
	c := NewTTLCache[string](30*time.Millisecond, 10)
	c.Set("a", "1")
	if v, ok := c.Get("a"); !ok || v != "1" {
		t.Fatalf("expected hit, got %q %v", v, ok)
	}
	time.Sleep(50 * time.Millisecond)
	if _, ok := c.Get("a"); ok {
		t.Fatal("expected entry to expire")
	}
}

func TestTTLCacheDeleteClearAndBound(t *testing.T) {
	c := NewTTLCache[int](time.Minute, 3)
	c.Set("a", 1)
	c.Set("b", 2)
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Fatal("deleted entry still present")
	}
	c.Clear()
	if _, ok := c.Get("b"); ok {
		t.Fatal("cleared entry still present")
	}
	for i, k := range []string{"x", "y", "z", "w"} {
		c.Set(k, i)
	}
	c.mu.RLock()
	n := len(c.items)
	c.mu.RUnlock()
	if n > 3 {
		t.Fatalf("cache exceeded max size: %d", n)
	}
	if _, ok := c.Get("w"); !ok {
		t.Fatal("latest entry missing")
	}
}

func TestHotCacheInvalidation(t *testing.T) {
	h := NewHotCache()
	h.KeySets.Set("app", &KeySet{})
	h.JWKS.Set("app", []byte("{}"))
	h.APIKeys.Set("k", "app")
	h.PublicCfg.Set("pub", []byte("{}"))

	h.InvalidateSigningKeys("app")
	if _, ok := h.KeySets.Get("app"); ok {
		t.Fatal("key set not invalidated")
	}
	if _, ok := h.JWKS.Get("app"); ok {
		t.Fatal("jwks not invalidated")
	}
	h.InvalidateApps()
	if _, ok := h.APIKeys.Get("k"); ok {
		t.Fatal("api key cache not cleared")
	}
	if _, ok := h.PublicCfg.Get("pub"); ok {
		t.Fatal("public config not cleared")
	}
	var nilCache *HotCache
	nilCache.InvalidateApps() // must not panic
	nilCache.InvalidateSigningKeys("x")
}
