package ledger

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Incr(ctx context.Context, key string) (int64, error)
	Close() error
}

type RedisCache struct {
	rdb *redis.Client
}

func NewRedisClient(addr, password string, db int) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:                  addr,
		Password:              password,
		DB:                    db,
		DialTimeout:           2 * time.Second,
		ReadTimeout:           500 * time.Millisecond,
		WriteTimeout:          500 * time.Millisecond,
		PoolTimeout:           1 * time.Second,
		MaxRetries:            1,
		MinRetryBackoff:       50 * time.Millisecond,
		MaxRetryBackoff:       200 * time.Millisecond,
		ContextTimeoutEnabled: true,
	})
}

func NewRedisCache(rdb *redis.Client) *RedisCache {
	return &RedisCache{rdb: rdb}
}

func ConnectRedis(ctx context.Context, addr, password string, db int, log *slog.Logger) (*RedisCache, error) {
	rdb := NewRedisClient(addr, password, db)
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis %s: %w", addr, err)
	}
	if log != nil {
		log.Info("redis connected", "addr", addr, "db", db)
	}
	return NewRedisCache(rdb), nil
}

func (c *RedisCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	val, err := c.rdb.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

func (c *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

func (c *RedisCache) Del(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

func (c *RedisCache) Incr(ctx context.Context, key string) (int64, error) {
	return c.rdb.Incr(ctx, key).Result()
}

func (c *RedisCache) Close() error {
	return c.rdb.Close()
}

type NopCache struct {
	ver atomic.Int64
}

func (n *NopCache) Get(context.Context, string) ([]byte, bool, error) { return nil, false, nil }

func (n *NopCache) Set(context.Context, string, []byte, time.Duration) error { return nil }

func (n *NopCache) Del(context.Context, ...string) error { return nil }

func (n *NopCache) Incr(context.Context, string) (int64, error) {
	return n.ver.Add(1), nil
}

func (n *NopCache) Close() error { return nil }
