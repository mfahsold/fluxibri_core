package redisutil

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// EnsureIndex creates the RediSearch schema when it is missing.
// The index stores a TEXT field "text" and a VECTOR field "content" for
// HNSW-based similarity search.
const embedDim = 384

type cmdAble interface {
	Do(context.Context, ...interface{}) *redis.Cmd
}

func EnsureIndex(ctx context.Context, rdb cmdAble, name string) error {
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
	metric := strings.ToUpper(os.Getenv("RS_DISTANCE_METRIC"))
	if metric == "" {
		metric = "COSINE"
	}
	create := rdb.Do(ctx, "FT.CREATE", name,
		"ON", "HASH", "PREFIX", "1", "doc:",
		"SCHEMA",
		"text", "TEXT",
		"content", "VECTOR", "HNSW", "6",
		"TYPE", "FLOAT32", "DIM", dim,
		"DISTANCE_METRIC", metric)
	if err := create.Err(); err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	return nil
}
