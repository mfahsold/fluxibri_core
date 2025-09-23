// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store abstracts a simple byte cache with expiration.
type Store interface {
	// Get returns the cached value for key or an error.
	Get(ctx context.Context, key string) ([]byte, error)
	// Set stores data under key for the given TTL.
	Set(ctx context.Context, key string, data []byte, ttl time.Duration) error
}

// RedisStore implements Store using go-redis.
type RedisStore struct{ client *redis.Client }

// NewRedisStore wraps a redis client.
func NewRedisStore(c *redis.Client) *RedisStore { return &RedisStore{client: c} }

func (r *RedisStore) Get(ctx context.Context, key string) ([]byte, error) {
	return r.client.Get(ctx, key).Bytes()
}

func (r *RedisStore) Set(ctx context.Context, key string, data []byte, ttl time.Duration) error {
	return r.client.Set(ctx, key, data, ttl).Err()
}
