package redisutil

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// EnsureIndex creates the RediSearch schema when it is missing.
// The index stores a TEXT field "text" and a VECTOR field "content" for
// HNSW-based similarity search.
const embedDim = 384

func EnsureIndex(ctx context.Context, rdb *redis.Client, name string) error {
	res := rdb.Do(ctx, "FT._LIST")
	if res.Err() != nil {
		return fmt.Errorf("list indexes: %w", res.Err())
	}
	list, err := res.Slice()
	if err != nil {
		return fmt.Errorf("index slice: %w", err)
	}
	for _, v := range list {
		if name == fmt.Sprint(v) {
			return nil
		}
	}
	dim := strconv.Itoa(embedDim)
	create := rdb.Do(ctx, "FT.CREATE", name,
		"ON", "HASH", "PREFIX", "1", "doc:",
		"SCHEMA",
		"text", "TEXT",
		"content", "VECTOR", "HNSW", "6", "TYPE", "FLOAT32", "DIM", dim)
	if err := create.Err(); err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	return nil
}
