package workerregistry

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Worker holds registration info.
type Worker struct {
	ModelClass string
	Addr       string
	Status     string
	ActiveJobs int
	LastUpdate time.Time
}

func key(id string) string { return fmt.Sprintf("nodes:%s", id) }

// Register creates an entry with the given TTL.
func Register(ctx context.Context, rdb *redis.Client, id string, w Worker, ttl time.Duration) error {
	if w.Status == "" {
		w.Status = "idle"
	}
	if w.LastUpdate.IsZero() {
		w.LastUpdate = time.Now()
	}
	fields := map[string]interface{}{
		"modelClass": w.ModelClass,
		"addr":       w.Addr,
		"status":     w.Status,
		"activeJobs": w.ActiveJobs,
		"lastUpdate": w.LastUpdate.Unix(),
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
	pipe := rdb.Pipeline()
	pipe.HSet(ctx, key(id), "status", status)
	pipe.HSet(ctx, key(id), "lastUpdate", time.Now().Unix())
	if ttl > 0 {
		pipe.Expire(ctx, key(id), ttl)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// Info retrieves the worker fields.
func Info(ctx context.Context, rdb *redis.Client, id string) (Worker, error) {
	vals, err := rdb.HGetAll(ctx, key(id)).Result()
	if err != nil {
		return Worker{}, err
	}
	jobs, _ := strconv.Atoi(vals["activeJobs"])
	ts, _ := strconv.ParseInt(vals["lastUpdate"], 10, 64)
	return Worker{
		ModelClass: vals["modelClass"],
		Addr:       vals["addr"],
		Status:     vals["status"],
		ActiveJobs: jobs,
		LastUpdate: time.Unix(ts, 0),
	}, nil
}

// IncActiveJobs increments the active job counter and updates the timestamp.
func IncActiveJobs(ctx context.Context, rdb *redis.Client, id string) error {
	pipe := rdb.Pipeline()
	pipe.HIncrBy(ctx, key(id), "activeJobs", 1)
	pipe.HSet(ctx, key(id), "lastUpdate", time.Now().Unix())
	_, err := pipe.Exec(ctx)
	return err
}

// DecActiveJobs decrements the active job counter and updates the timestamp.
func DecActiveJobs(ctx context.Context, rdb *redis.Client, id string) error {
	pipe := rdb.Pipeline()
	pipe.HIncrBy(ctx, key(id), "activeJobs", -1)
	pipe.HSet(ctx, key(id), "lastUpdate", time.Now().Unix())
	_, err := pipe.Exec(ctx)
	return err
}
