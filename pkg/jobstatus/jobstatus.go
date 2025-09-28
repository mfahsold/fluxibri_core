// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package jobstatus

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
)

const (
	hashPrefix       = "job_status:"
	defaultStatusTTL = 6 * time.Hour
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

	payload := map[string]any{
		"event":  evt,
		"job_id": jobID,
		"ts":     ts,
	}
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

	pubCtx, cancelPub := context.WithTimeout(ctx, cfgpkg.RedisPubSubTimeout())
	if err := rdb.Publish(pubCtx, "status:"+jobID, data).Err(); err != nil {
		logging.Logger.Sugar().Debugf("jobstatus publish: %v", err)
	}
	cancelPub()

	hashKey := hashPrefix + jobID
	fields := map[string]any{
		"state":      evt,
		"updated_ts": ts,
		"last_event": evt,
	}
	for k, v := range payload {
		if k == "event" || k == "job_id" || k == "ts" {
			continue
		}
		fields[k] = fmt.Sprint(v)
	}

	statusCtx, cancelStatus := context.WithTimeout(ctx, cfgpkg.RedisPubSubTimeout())
	pipe := rdb.TxPipeline()
	pipe.HSet(statusCtx, hashKey, fields)
	pipe.Expire(statusCtx, hashKey, defaultStatusTTL)
	if _, err := pipe.Exec(statusCtx); err != nil {
		logging.Logger.Sugar().Debugf("jobstatus store: %v", err)
	}
	cancelStatus()
}
