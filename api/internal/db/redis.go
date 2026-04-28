package db

import (
	"context"
	"fmt"

	goredis "github.com/redis/go-redis/v9"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
)

// RedisClient wraps go-redis to expose a Ping method matching handler.pinger.
type RedisClient struct {
	*goredis.Client
}

func NewRedisClient(cfg config.RedisConfig) (*RedisClient, error) {
	opts, err := goredis.ParseURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}

	client := goredis.NewClient(opts)

	if err := client.Ping(context.Background()).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return &RedisClient{client}, nil
}

// Ping satisfies the handler.pinger interface.
func (r *RedisClient) Ping(ctx context.Context) error {
	return r.Client.Ping(ctx).Err()
}

// Close closes the underlying Redis connection.
func (r *RedisClient) Close() error {
	return r.Client.Close()
}
