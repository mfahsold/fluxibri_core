package redisutil

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// EnsureIndex creates a simple RediSearch index if it is missing.
// The index will contain a TEXT field named "content".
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
	create := rdb.Do(ctx, "FT.CREATE", name, "SCHEMA", "content", "TEXT")
	if err := create.Err(); err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	return nil
}
