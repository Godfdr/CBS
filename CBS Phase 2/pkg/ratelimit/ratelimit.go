// Package ratelimit provides sliding-window rate limiting backed by Redis.
// Limits are enforced per-IP for public endpoints and per-caller for authenticated ones.
package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/cbs/core/pkg/auth"
	goredis "github.com/redis/go-redis/v9"
)

// Config defines rate limit rules for a route group.
type Config struct {
	// Requests allowed per window
	Limit int
	// Size of the sliding window
	Window time.Duration
	// Key prefix to namespace limits (e.g. "transfer", "global")
	KeyPrefix string
}

// Limiter is backed by Redis and uses a sliding window counter.
type Limiter struct {
	rdb *goredis.Client
}

func NewLimiter(rdb *goredis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// Middleware returns HTTP middleware enforcing the given rate limit config.
// Authenticated callers are limited by their subject ID.
// Unauthenticated callers are limited by IP address.
func (l *Limiter) Middleware(cfg Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := l.keyFor(r, cfg.KeyPrefix)

			allowed, remaining, resetAt, err := l.check(r.Context(), key, cfg.Limit, cfg.Window)
			if err != nil {
				// On Redis failure, fail open — don't block requests
				next.ServeHTTP(w, r)
				return
			}

			// Always include rate limit headers so clients can adapt
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(cfg.Limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))

			if !allowed {
				w.Header().Set("Retry-After", strconv.FormatInt(int64(time.Until(resetAt).Seconds()), 10))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprintf(w, `{"error":"rate_limit_exceeded","message":"too many requests — retry after %s","retry_after":"%s"}`,
					resetAt.Format(time.RFC3339), resetAt.Format(time.RFC3339))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// check implements a sliding window rate limit using a Redis sorted set.
// Each request adds a member with score = current timestamp.
// Members older than the window are removed. Count of remaining members = request count.
func (l *Limiter) check(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, remaining int, resetAt time.Time, err error) {
	now := time.Now().UTC()
	windowStart := now.Add(-window)
	resetAt = now.Add(window)

	pipe := l.rdb.Pipeline()
	// Remove old entries outside the window
	pipe.ZRemRangeByScore(ctx, key, "0", strconv.FormatInt(windowStart.UnixNano(), 10))
	// Add current request
	pipe.ZAdd(ctx, key, goredis.Z{Score: float64(now.UnixNano()), Member: now.UnixNano()})
	// Count requests in window
	countCmd := pipe.ZCard(ctx, key)
	// Set expiry to clean up idle keys
	pipe.Expire(ctx, key, window*2)

	if _, err = pipe.Exec(ctx); err != nil {
		return true, limit, resetAt, fmt.Errorf("rate limit: redis pipeline: %w", err)
	}

	count := int(countCmd.Val())
	if count > limit {
		return false, 0, resetAt, nil
	}
	return true, limit - count, resetAt, nil
}

// keyFor builds the rate limit Redis key for a request.
// Authenticated callers get per-subject limits; others get per-IP limits.
func (l *Limiter) keyFor(r *http.Request, prefix string) string {
	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		return fmt.Sprintf("rl:%s:subject:%s", prefix, claims.Subject)
	}
	return fmt.Sprintf("rl:%s:ip:%s", prefix, realIP(r))
}

func realIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}
