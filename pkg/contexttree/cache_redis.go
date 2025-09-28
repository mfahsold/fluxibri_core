// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import (
    "context"
    "encoding/json"
    "fmt"
    "strconv"
    "time"

    "github.com/redis/go-redis/v9"
)

// RedisCache implements SummaryCache backed by Redis string keys.
//
// Keys:
//   <prefix>summary:node:<id>   -> string (float value)
//   <prefix>leaf:tokens:<id>    -> JSON array of ints
type RedisCache struct {
    rdb    *redis.Client
    prefix string
    ttl    time.Duration
}

func NewRedisCache(rdb *redis.Client, prefix string, ttl time.Duration) *RedisCache {
    if prefix == "" {
        prefix = "ctx:"
    }
    return &RedisCache{rdb: rdb, prefix: prefix, ttl: ttl}
}

func (c *RedisCache) keySummary(id int) string { return fmt.Sprintf("%ssummary:node:%d", c.prefix, id) }
func (c *RedisCache) keyLeaf(id int) string    { return fmt.Sprintf("%sleaf:tokens:%d", c.prefix, id) }

func (c *RedisCache) GetSummary(id int) ([]float32, bool) {
    if c == nil || c.rdb == nil {
        return nil, false
    }
    ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
    defer cancel()
    s, err := c.rdb.Get(ctx, c.keySummary(id)).Result()
    if err != nil {
        return nil, false
    }
    f, err := strconv.ParseFloat(s, 32)
    if err != nil {
        return nil, false
    }
    return []float32{float32(f)}, true
}

func (c *RedisCache) SetSummary(id int, summary []float32) error {
    if c == nil || c.rdb == nil || len(summary) == 0 {
        return nil
    }
    ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
    defer cancel()
    val := strconv.FormatFloat(float64(summary[0]), 'g', -1, 32)
    if c.ttl > 0 {
        return c.rdb.Set(ctx, c.keySummary(id), val, c.ttl).Err()
    }
    return c.rdb.Set(ctx, c.keySummary(id), val, 0).Err()
}

func (c *RedisCache) GetLeafTokens(id int) ([]int, bool) {
    if c == nil || c.rdb == nil {
        return nil, false
    }
    ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
    defer cancel()
    s, err := c.rdb.Get(ctx, c.keyLeaf(id)).Result()
    if err != nil {
        return nil, false
    }
    var out []int
    if err := json.Unmarshal([]byte(s), &out); err != nil {
        return nil, false
    }
    return out, true
}

func (c *RedisCache) SetLeafTokens(id int, tokens []int) error {
    if c == nil || c.rdb == nil || len(tokens) == 0 {
        return nil
    }
    ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
    defer cancel()
    b, _ := json.Marshal(tokens)
    if c.ttl > 0 {
        return c.rdb.Set(ctx, c.keyLeaf(id), b, c.ttl).Err()
    }
    return c.rdb.Set(ctx, c.keyLeaf(id), b, 0).Err()
}

