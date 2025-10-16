// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerregistry

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Worker holds registration info.
const keyPrefix = "nodes:"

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

const redisCallTimeout = 2 * time.Second

var (
	incActiveJobsScript = redis.NewScript(`
local key = KEYS[1]
local ts = ARGV[1]
local val = redis.call('HINCRBY', key, 'activeJobs', 1)
redis.call('HSET', key, 'lastUpdate', ts)
return val
`)

	decActiveJobsScript = redis.NewScript(`
local key = KEYS[1]
local ts = ARGV[1]
local val = redis.call('HINCRBY', key, 'activeJobs', -1)
if val < 0 then
  val = 0
  redis.call('HSET', key, 'activeJobs', 0)
end
redis.call('HSET', key, 'lastUpdate', ts)
return val
`)
)

func key(id string) string { return keyPrefix + id }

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
	hsetCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	if err := rdb.HSet(hsetCtx, key(id), fields).Err(); err != nil {
		cancel()
		return err
	}
	cancel()
	if ttl > 0 {
		expCtx, expCancel := context.WithTimeout(ctx, redisCallTimeout)
		err := rdb.Expire(expCtx, key(id), ttl).Err()
		expCancel()
		return err
	}
	return nil
}

// Heartbeat refreshes the TTL for the worker entry.
func Heartbeat(ctx context.Context, rdb *redis.Client, id string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	return rdb.Expire(callCtx, key(id), ttl).Err()
}

// SetStatus updates the worker status and TTL.
func SetStatus(ctx context.Context, rdb *redis.Client, id, status string, ttl time.Duration) error {
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	pipe := rdb.Pipeline()
	pipe.HSet(callCtx, key(id), "status", status)
	pipe.HSet(callCtx, key(id), "lastUpdate", time.Now().Unix())
	if ttl > 0 {
		pipe.Expire(callCtx, key(id), ttl)
	}
	_, err := pipe.Exec(callCtx)
	return err
}

// Info retrieves the worker fields.
func Info(ctx context.Context, rdb *redis.Client, id string) (Worker, error) {
	// Bound the call so stalled Redis does not hang callers
	c, cancel := context.WithTimeout(ctx, redisCallTimeout)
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
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	_, err := incActiveJobsScript.Run(callCtx, rdb, []string{key(id)}, time.Now().Unix()).Result()
	return err
}

func DecActiveJobs(ctx context.Context, rdb *redis.Client, id string) error {
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	_, err := decActiveJobsScript.Run(callCtx, rdb, []string{key(id)}, time.Now().Unix()).Result()
	return err
}

// ActiveIDs returns the IDs for workers that currently have registry entries.
// Entries expire automatically when heartbeats stop, so the result represents
// workers seen within the configured TTL window.
func ActiveIDs(ctx context.Context, rdb *redis.Client) ([]string, error) {
	if rdb == nil {
		return nil, errors.New("redis client is nil")
	}
	iter := rdb.Scan(ctx, 0, keyPrefix+"*", 128).Iterator()
	var ids []string
	for iter.Next(ctx) {
		key := iter.Val()
		if !strings.HasPrefix(key, keyPrefix) {
			continue
		}
		ids = append(ids, strings.TrimPrefix(key, keyPrefix))
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// ActiveJobCounts returns the active job counts for the requested worker IDs.
// Missing workers resolve to zero and do not cause an error. The call batches
// lookups into a single pipeline to reduce Redis round-trips for scheduling
// decisions.
func ActiveJobCounts(ctx context.Context, rdb *redis.Client, ids []string) (map[string]int, error) {
	if len(ids) == 0 {
		return map[string]int{}, nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	pipe := rdb.Pipeline()
	cmds := make(map[string]*redis.StringCmd, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		cmds[id] = pipe.HGet(lookupCtx, key(id), "activeJobs")
	}
	if len(cmds) == 0 {
		return map[string]int{}, nil
	}
	if _, err := pipe.Exec(lookupCtx); err != nil && err != redis.Nil {
		return nil, err
	}
	result := make(map[string]int, len(cmds))
	for id, cmd := range cmds {
		if cmd == nil {
			continue
		}
		val, err := cmd.Result()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		if val == "" {
			continue
		}
		jobs, err := strconv.Atoi(val)
		if err != nil {
			continue
		}
		if jobs < 0 {
			jobs = 0
		}
		result[id] = jobs
	}
	return result, nil
}

func defaultStatus(s string) string {
	if strings.TrimSpace(s) == "" {
		return "idle"
	}
	return s
}
