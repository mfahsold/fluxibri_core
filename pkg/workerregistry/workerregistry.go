// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerregistry

import (
    "context"
    "fmt"
    "strings"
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
    Tier       string
    Models     []string
    Backends   []string
    WarmCache  bool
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
    // Join list fields for compact storage
    models := strings.Join(w.Models, ",")
    backs := strings.Join(w.Backends, ",")
    fields := map[string]interface{}{
        "modelClass": w.ModelClass,
        "addr":       w.Addr,
        "status":     w.Status,
        "activeJobs": w.ActiveJobs,
        "lastUpdate": w.LastUpdate.Unix(),
        "tier":       strings.ToLower(strings.TrimSpace(w.Tier)),
        "models":     models,
        "backends":   backs,
        "warmCache":  strconv.FormatBool(w.WarmCache),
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
    // Bound the call so stalled Redis does not hang callers
    c, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    vals, err := rdb.HGetAll(c, key(id)).Result()
    if err != nil {
        return Worker{}, err
    }
    jobs := 0
    if v, ok := vals["activeJobs"]; ok && v != "" {
        if n, err := strconv.Atoi(v); err == nil {
            jobs = n
        }
    }
    var ts int64
    if v, ok := vals["lastUpdate"]; ok && v != "" {
        ts, _ = strconv.ParseInt(v, 10, 64)
    } else {
        ts = time.Now().Unix()
    }
    return Worker{
        ModelClass: vals["modelClass"],
        Addr:       vals["addr"],
        Status:     defaultStatus(vals["status"]),
        ActiveJobs: jobs,
        LastUpdate: time.Unix(ts, 0),
    }, nil
}

func IncActiveJobs(ctx context.Context, rdb *redis.Client, id string) error {
	pipe := rdb.Pipeline()
	pipe.HIncrBy(ctx, key(id), "activeJobs", 1)
	pipe.HSet(ctx, key(id), "lastUpdate", time.Now().Unix())
	_, err := pipe.Exec(ctx)
	return err
}

func DecActiveJobs(ctx context.Context, rdb *redis.Client, id string) error {
    // decrement and clamp to zero if negative
    pipe := rdb.Pipeline()
    pipe.HIncrBy(ctx, key(id), "activeJobs", -1)
    pipe.HSet(ctx, key(id), "lastUpdate", time.Now().Unix())
    _, err := pipe.Exec(ctx)
    if err != nil {
        return err
    }
    if v, err := rdb.HGet(ctx, key(id), "activeJobs").Int(); err == nil && v < 0 {
        return rdb.HSet(ctx, key(id), "activeJobs", 0).Err()
    }
    return nil
}

func defaultStatus(s string) string {
    if strings.TrimSpace(s) == "" {
        return "idle"
    }
    return s
}
