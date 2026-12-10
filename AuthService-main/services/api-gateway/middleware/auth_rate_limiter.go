package middleware

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateLimits holds per-15-minute limits per app + client IP.
type RateLimits struct {
	Register int
	Forgot   int
	Login    int
}

// AuthRateLimiter applies fixed-window request limits keyed by app + client IP.
type AuthRateLimiter struct {
	redis  *redis.Client
	limits RateLimits
}

func NewAuthRateLimiter(r *redis.Client, limits RateLimits) *AuthRateLimiter {
	return &AuthRateLimiter{redis: r, limits: limits}
}

func (l *AuthRateLimiter) allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	script := `
		local c = redis.call('INCR', KEYS[1])
		if c == 1 then
			redis.call('EXPIRE', KEYS[1], ARGV[1])
		end
		return c
	`
	count, err := l.redis.Eval(ctx, script, []string{key}, int(window.Seconds())).Int()
	if err != nil {
		return false, err
	}
	return count <= limit, nil
}

func (l *AuthRateLimiter) key(kind, appID, ip string) string {
	return fmt.Sprintf("auth_rl:%s:%s:%s", kind, appID, ip)
}

// AllowRegister caps register attempts per app+IP (default 20 / 15 min).
func (l *AuthRateLimiter) AllowRegister(ctx context.Context, appID, ip string) (bool, error) {
	return l.allow(ctx, l.key("register", appID, ip), l.limits.Register, 15*time.Minute)
}

// AllowForgotPassword caps forgot-password attempts per app+IP (default 5 / 15 min).
func (l *AuthRateLimiter) AllowForgotPassword(ctx context.Context, appID, ip string) (bool, error) {
	return l.allow(ctx, l.key("forgot", appID, ip), l.limits.Forgot, 15*time.Minute)
}

// AllowLogin caps email/password login attempts per app+IP (default 50 / 15 min).
// Complements the per-email lockout in user-service: it throttles password
// spraying across many accounts from one client.
func (l *AuthRateLimiter) AllowLogin(ctx context.Context, appID, ip string) (bool, error) {
	return l.allow(ctx, l.key("login", appID, ip), l.limits.Login, 15*time.Minute)
}
