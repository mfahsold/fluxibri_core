// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package jobstatus

import (
	"context"
	"strings"
	"sync"
	"time"

	json "github.com/goccy/go-json"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
)

const (
	hashPrefix       = "job_status:"
	defaultStatusTTL = 6 * time.Hour
)

var (
	payloadPool = sync.Pool{New: func() any { return make(map[string]any, 12) }}
	fieldsPool  = sync.Pool{New: func() any { return make(map[string]any, 12) }}
)

// Publish emits a structured job status event via Pub/Sub and persists the
// latest status details in a Redis hash. The stored hash is kept for a bounded
// TTL so dashboards can query in-flight and recent jobs without leaking memory.
func Publish(ctx context.Context, rdb *redis.Client, jobID, event string, extra map[string]any) {
	if rdb == nil || strings.TrimSpace(jobID) == "" {
		return
	}

	evt := strings.ToUpper(strings.TrimSpace(event))
	if evt == "" {
		evt = "UNKNOWN"
	}

	now := time.Now().UTC()
	ts := now.Format(time.RFC3339Nano)

	payload := payloadPool.Get().(map[string]any)
	for k := range payload {
		delete(payload, k)
	}
	defer payloadPool.Put(payload)
	payload["event"] = evt
	payload["job_id"] = jobID
	payload["ts"] = ts
	if len(extra) > 0 {
		for k, v := range extra {
			if k == "" || v == nil {
				continue
			}
			payload[k] = v
		}
	}

	data, err := json.Marshal(payload)
	if err != nil {
		logging.Logger.Sugar().Debugf("jobstatus marshal: %v", err)
		return
	}

	redisTimeout := cfgpkg.RedisPubSubTimeout()
	pubCtx, cancelPub := context.WithTimeout(ctx, redisTimeout)
	if err := rdb.Publish(pubCtx, "status:"+jobID, data).Err(); err != nil {
		logging.Logger.Sugar().Debugf("jobstatus publish: %v", err)
	}
	cancelPub()

	hashKey := hashPrefix + jobID
	fields := fieldsPool.Get().(map[string]any)
	for k := range fields {
		delete(fields, k)
	}
	defer fieldsPool.Put(fields)
	fields["state"] = evt
	fields["updated_ts"] = ts
	fields["last_event"] = evt
	for k, v := range payload {
		if k == "event" || k == "job_id" || k == "ts" {
			continue
		}
		fields[k] = v
	}

	statusCtx, cancelStatus := context.WithTimeout(ctx, redisTimeout)
	pipe := rdb.TxPipeline()
	pipe.HSet(statusCtx, hashKey, fields)
	pipe.Expire(statusCtx, hashKey, defaultStatusTTL)
	if _, err := pipe.Exec(statusCtx); err != nil {
		logging.Logger.Sugar().Debugf("jobstatus store: %v", err)
	}
	cancelStatus()
}
