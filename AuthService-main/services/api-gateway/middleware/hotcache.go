package middleware

import (
	"crypto/rsa"
	"sync"
	"time"

	pbDev "github.com/Varsh1l01/IDENTERA/proto/developer"
)

// TTLCache is a small concurrency-safe in-process cache with per-entry expiry.
// It holds data that is read on every request but changes rarely (public keys,
// public app config, API-key checks), so hot paths avoid a gRPC call and a
// database query each time. Entries are bounded in age by the TTL; changes made
// through this gateway also invalidate them immediately.
type TTLCache[V any] struct {
	mu      sync.RWMutex
	ttl     time.Duration
	maxSize int
	items   map[string]ttlEntry[V]
}

type ttlEntry[V any] struct {
	value   V
	expires time.Time
}

func NewTTLCache[V any](ttl time.Duration, maxSize int) *TTLCache[V] {
	return &TTLCache[V]{ttl: ttl, maxSize: maxSize, items: make(map[string]ttlEntry[V])}
}

func (c *TTLCache[V]) Get(key string) (V, bool) {
	c.mu.RLock()
	e, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expires) {
		var zero V
		return zero, false
	}
	return e.value, true
}

func (c *TTLCache[V]) Set(key string, value V) {
	now := time.Now()
	c.mu.Lock()
	if len(c.items) >= c.maxSize {
		// Drop expired entries first; if still full, start over. Simple and bounded.
		for k, e := range c.items {
			if now.After(e.expires) {
				delete(c.items, k)
			}
		}
		if len(c.items) >= c.maxSize {
			c.items = make(map[string]ttlEntry[V])
		}
	}
	c.items[key] = ttlEntry[V]{value: value, expires: now.Add(c.ttl)}
	c.mu.Unlock()
}

func (c *TTLCache[V]) Delete(key string) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

func (c *TTLCache[V]) Clear() {
	c.mu.Lock()
	c.items = make(map[string]ttlEntry[V])
	c.mu.Unlock()
}

// KeySet is an app's parsed RSA public keys, indexed by kid.
type KeySet struct {
	Keys      map[string]*rsa.PublicKey
	FetchedAt time.Time
}

// KeySetRefetchInterval bounds how often an unknown kid may force a reload of an
// app's keys, so tokens with random kids cannot turn every request into a gRPC call.
const KeySetRefetchInterval = 5 * time.Second

// HotCache groups the gateway's in-process caches.
type HotCache struct {
	KeySets    *TTLCache[*KeySet]    // app UUID -> public keys
	JWKS       *TTLCache[[]byte]     // app UUID -> JWKS document
	PublicApps *TTLCache[*pbDev.App] // public app_id or UUID -> app (read-only)
	PublicCfg  *TTLCache[[]byte]     // public app_id -> /public/apps response
	APIKeys    *TTLCache[string]     // app_id|sha256(api key) -> app UUID
}

func NewHotCache() *HotCache {
	return &HotCache{
		KeySets:    NewTTLCache[*KeySet](30*time.Second, 10000),
		JWKS:       NewTTLCache[[]byte](10*time.Second, 10000),
		PublicApps: NewTTLCache[*pbDev.App](15*time.Second, 10000),
		PublicCfg:  NewTTLCache[[]byte](15*time.Second, 10000),
		APIKeys:    NewTTLCache[string](30*time.Second, 10000),
	}
}

// InvalidateSigningKeys drops an app's cached keys and JWKS (after rotation).
func (h *HotCache) InvalidateSigningKeys(appUUID string) {
	if h == nil {
		return
	}
	h.KeySets.Delete(appUUID)
	h.JWKS.Delete(appUUID)
}

// InvalidateApps drops cached app config and API-key checks. App changes are rare,
// so everything is cleared rather than tracking which keys belong to which app.
func (h *HotCache) InvalidateApps() {
	if h == nil {
		return
	}
	h.PublicApps.Clear()
	h.PublicCfg.Clear()
	h.APIKeys.Clear()
}
