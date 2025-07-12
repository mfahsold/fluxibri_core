package workerregistry

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Worker holds registration info.
type Worker struct {
	ModelClass string
	Addr       string
	Status     string
}

func key(id string) string { return fmt.Sprintf("nodes:%s", id) }

// Register creates an entry with the given TTL.
func Register(ctx context.Context, rdb *redis.Client, id string, w Worker, ttl time.Duration) error {
	if w.Status == "" {
		w.Status = "idle"
	}
	fields := map[string]interface{}{
		"modelClass": w.ModelClass,
		"addr":       w.Addr,
		"status":     w.Status,
	}
	if err := rdb.HSet(ctx, key(id), fields).Err(); err != nil {
		return err
	}
	if ttl > 0 {
		return rdb.Expire(ctx, key(id), ttl).Err()
	}
	return nil
}

// Heartbeat refreshes the TTL for the worker entry.
func Heartbeat(ctx context.Context, rdb *redis.Client, id string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	return rdb.Expire(ctx, key(id), ttl).Err()
}

// SetStatus updates the worker status and TTL.
func SetStatus(ctx context.Context, rdb *redis.Client, id, status string, ttl time.Duration) error {
	if err := rdb.HSet(ctx, key(id), "status", status).Err(); err != nil {
		return err
	}
	return Heartbeat(ctx, rdb, id, ttl)
}

// Info retrieves the worker fields.
func Info(ctx context.Context, rdb *redis.Client, id string) (Worker, error) {
	vals, err := rdb.HGetAll(ctx, key(id)).Result()
	if err != nil {
		return Worker{}, err
	}
	return Worker{
		ModelClass: vals["modelClass"],
		Addr:       vals["addr"],
		Status:     vals["status"],
	}, nil
}
