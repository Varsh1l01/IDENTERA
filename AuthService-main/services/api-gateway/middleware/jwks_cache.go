package middleware

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// JWKSCache caches the rendered JWKS document per app (internal UUID) in Redis.
// Entries are short-lived and are invalidated explicitly when an app's signing
// keys are rotated, so a newly activated key is published immediately.
type JWKSCache struct {
	redis *redis.Client
	ttl   time.Duration
}

func NewJWKSCache(r *redis.Client, ttl time.Duration) *JWKSCache {
	return &JWKSCache{redis: r, ttl: ttl}
}

func (c *JWKSCache) key(appUUID string) string { return "jwks:" + appUUID }

// Get returns the cached JWKS JSON. Any Redis error is treated as a miss.
func (c *JWKSCache) Get(ctx context.Context, appUUID string) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	b, err := c.redis.Get(ctx, c.key(appUUID)).Bytes()
	if err != nil {
		return nil, false
	}
	return b, true
}

func (c *JWKSCache) Set(ctx context.Context, appUUID string, doc []byte) {
	if c == nil {
		return
	}
	c.redis.Set(ctx, c.key(appUUID), doc, c.ttl)
}

func (c *JWKSCache) Invalidate(ctx context.Context, appUUID string) {
	if c == nil || appUUID == "" {
		return
	}
	c.redis.Del(ctx, c.key(appUUID))
}
