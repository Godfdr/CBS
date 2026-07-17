// Package redis provides CBS-specific Redis client wrappers for
// idempotency enforcement, distributed locking, and hot-path caching.
package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Config holds Redis connection configuration.
type Config struct {
	Host     string
	Port     int
	Password string
	DB       int
}

// Client wraps go-redis with CBS-specific operations.
type Client struct {
	rdb *goredis.Client
}

// Connect creates and validates a new Redis client.
func Connect(ctx context.Context, cfg Config) (*Client, error) {
	rdb := goredis.NewClient(&goredis.Options{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     20,
		MinIdleConns: 5,
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis: ping failed: %w", err)
	}

	return &Client{rdb: rdb}, nil
}

// HealthCheck verifies Redis connectivity.
func (c *Client) HealthCheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return c.rdb.Ping(ctx).Err()
}

// ── Idempotency ───────────────────────────────────────────────────────────────

const idempotencyPrefix = "idem:"
const idempotencyTTL    = 24 * time.Hour

// SetIdempotencyKey atomically sets a key if it does not exist.
// Returns (true, nil) if the key was set (first time seeing this request).
// Returns (false, nil) if the key already exists (duplicate request).
func (c *Client) SetIdempotencyKey(ctx context.Context, key, value string) (bool, error) {
	ok, err := c.rdb.SetNX(ctx, idempotencyPrefix+key, value, idempotencyTTL).Result()
	if err != nil {
		return false, fmt.Errorf("redis: set idempotency key: %w", err)
	}
	return ok, nil
}

// GetIdempotencyValue retrieves the stored value for an idempotency key.
// Returns ("", nil) if the key does not exist.
func (c *Client) GetIdempotencyValue(ctx context.Context, key string) (string, error) {
	val, err := c.rdb.Get(ctx, idempotencyPrefix+key).Result()
	if err == goredis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("redis: get idempotency key: %w", err)
	}
	return val, nil
}

// ── Distributed Lock ──────────────────────────────────────────────────────────

const lockPrefix = "lock:"

// AcquireLock attempts to acquire a distributed lock on a resource.
// Returns (true, nil) if acquired, (false, nil) if already held.
// TTL prevents deadlocks if the holder crashes.
func (c *Client) AcquireLock(ctx context.Context, resource, token string, ttl time.Duration) (bool, error) {
	ok, err := c.rdb.SetNX(ctx, lockPrefix+resource, token, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("redis: acquire lock on %s: %w", resource, err)
	}
	return ok, nil
}

// ReleaseLock releases a lock if the caller holds it (token matches).
// Uses a Lua script for atomic check-and-delete.
func (c *Client) ReleaseLock(ctx context.Context, resource, token string) error {
	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`
	err := c.rdb.Eval(ctx, script, []string{lockPrefix + resource}, token).Err()
	if err != nil && err != goredis.Nil {
		return fmt.Errorf("redis: release lock on %s: %w", resource, err)
	}
	return nil
}

// ── Cache ─────────────────────────────────────────────────────────────────────

// Set stores a value with TTL.
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

// Get retrieves a value. Returns ("", nil) if not found.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	val, err := c.rdb.Get(ctx, key).Result()
	if err == goredis.Nil {
		return "", nil
	}
	return val, err
}

// Delete removes a key.
func (c *Client) Delete(ctx context.Context, key string) error {
	return c.rdb.Del(ctx, key).Err()
}

// UnderlyingClient returns the raw go-redis client.
// Used by packages that need direct redis access (e.g. rate limiter with sorted sets).
func (c *Client) UnderlyingClient() *goredis.Client {
	return c.rdb
}
