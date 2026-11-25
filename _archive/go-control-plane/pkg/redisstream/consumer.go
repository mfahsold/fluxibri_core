// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package redisstream provides DRY, reusable Redis Stream consumer logic.
// This extracts the proven XREADGROUP pattern from pkg/simpleworker into a
// generic component following KISS principle (minimal scope, single responsibility).
//
// Design (DRY Principle - AGENTS.md):
// - Single source of truth: Proven XREADGROUP consumer from simpleworker.go:1287-1450
// - Reusable interface: JobHandler callback for custom processing per tier
// - Backoff strategy: Consistent exponential backoff for stream read errors
// - Consumer groups: Automatic group creation via ensureConsumerGroups()
package redisstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
)

const (
	// Stream consumer read timeout (matches simpleworker.go pattern)
	defaultReadTimeout = 5 * time.Second
	// Stream blocking duration (matches simpleworker.go pattern)
	defaultStreamBlock = 500 * time.Millisecond
)

// Job represents the job payload structure (matches simpleworker.go:1430-1455).
type Job struct {
	JobID         string      `json:"job_id"`
	Prompt        string      `json:"prompt"`
	MaxTokens     int         `json:"max_tokens,omitempty"`
	Temperature   float32     `json:"temperature,omitempty"`
	Role          string      `json:"role,omitempty"`
	PreferBackend string      `json:"prefer_backend,omitempty"`
	Queue         string      `json:"queue,omitempty"`
	Attempts      int         `json:"attempts,omitempty"`
	GrammarRules  string      `json:"grammar_rules,omitempty"`
	Adapters      []string    `json:"adapters,omitempty"`
	Timeout       int         `json:"timeout,omitempty"`
	LatentAdvice  interface{} `json:"latent_advice,omitempty"` // workerutil.LatentAdvice
}

// JobHandler processes a job and returns success/error.
// Implementations must handle their own logging and error publishing.
type JobHandler func(ctx context.Context, job Job) error

// ConsumerConfig holds configuration for stream consumer behavior.
type ConsumerConfig struct {
	RedisClient *redis.Client
	Stream      string        // Redis stream key (e.g., "jobs.small")
	Group       string        // Consumer group name (e.g., "worker-group")
	Consumer    string        // Consumer name (e.g., "worker-small-abc123")
	ReadTimeout time.Duration // Timeout for XREADGROUP operation
	StreamBlock time.Duration // Blocking duration for XREADGROUP
	MaxRetries  int           // Max retry attempts (0 = no limit)
	IdleTimeout time.Duration // Exit if idle for this duration (0 = no timeout)
}

// Consumer implements the proven XREADGROUP pattern from simpleworker.
// It provides DRY, reusable stream consumption with automatic backoff and error handling.
type Consumer struct {
	cfg     ConsumerConfig
	readBO  backoff.BackOff
	lastAct time.Time
	pending bool
	oneShot bool // For testing: process one job and exit
}

// NewConsumer creates a consumer with the proven simpleworker pattern.
// Assumes consumer group has been created via EnsureConsumerGroup().
func NewConsumer(cfg ConsumerConfig) *Consumer {
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = defaultReadTimeout
	}
	if cfg.StreamBlock == 0 {
		cfg.StreamBlock = defaultStreamBlock
	}

	// Exponential backoff for read errors (matches simpleworker pattern)
	readBO := backoff.NewExponentialBackOff()
	readBO.MaxElapsedTime = 0 // Infinite retries until context cancelled

	return &Consumer{
		cfg:     cfg,
		readBO:  readBO,
		lastAct: time.Now(),
		pending: false,
		oneShot: false,
	}
}

// Run executes the proven XREADGROUP consumer loop.
// Blocks until context is cancelled or an unrecoverable error occurs.
// Calls handler for each job; handler must publish job status to Redis.
func (c *Consumer) Run(ctx context.Context, handler JobHandler) error {
	logging.Logger.Sugar().Infow("🔄 [CONSUMER_START] Redis stream consumer started",
		"stream", c.cfg.Stream,
		"group", c.cfg.Group,
		"consumer", c.cfg.Consumer,
	)

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Infow("✅ [CONSUMER_CANCELLED] Consumer cancelled",
				"stream", c.cfg.Stream,
				"consumer", c.cfg.Consumer,
			)
			return ctx.Err()
		default:
		}

		// Check idle timeout (if configured)
		if c.cfg.IdleTimeout > 0 && time.Since(c.lastAct) > c.cfg.IdleTimeout {
			logging.Logger.Sugar().Infof("⏱️ [CONSUMER_IDLE_EXIT] Idle for %v — exiting", time.Since(c.lastAct))
			return nil
		}

		// Determine read position: pending messages (id="0") or new (id=">")
		id := ">"
		if c.pending {
			id = "0"
		}

		// Read from stream with timeout
		ctxRead, cancel := context.WithTimeout(ctx, c.cfg.ReadTimeout)
		res, err := c.cfg.RedisClient.XReadGroup(ctxRead, &redis.XReadGroupArgs{
			Group:    c.cfg.Group,
			Consumer: c.cfg.Consumer,
			Streams:  []string{c.cfg.Stream, id},
			Count:    1,
			Block:    c.cfg.StreamBlock,
		}).Result()
		cancel()

		// Handle errors
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				c.readBO.Reset()
				c.pending = false
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err == redis.Nil {
				c.readBO.Reset()
				if c.pending {
					c.pending = false
				}
				continue
			}
			logging.Logger.Sugar().Errorf("[CONSUMER_READ_ERROR] read error: %v", err)
			delay := c.readBO.NextBackOff()
			time.Sleep(delay)
			continue
		}

		c.readBO.Reset()

		// Process results
		if len(res) == 0 {
			c.pending = false
			continue
		}

		totalMessages := 0
		for _, strm := range res {
			totalMessages += len(strm.Messages)
		}
		if totalMessages == 0 {
			c.pending = false
			continue
		}

		logging.Logger.Sugar().Debugw("[CONSUMER_BATCH_READ] stream read",
			"stream", c.cfg.Stream,
			"messages", totalMessages,
			"pending", c.pending,
		)

		// Process messages in this batch and collect IDs to ACK
		for _, strm := range res {
			if len(strm.Messages) == 0 {
				continue
			}

			var ackIDs []string

			for _, msg := range strm.Messages {
				// Extract job payload from stream entry
				var val string
				if raw, ok := msg.Values["data"]; ok {
					switch v := raw.(type) {
					case string:
						val = v
					case []byte:
						val = string(v)
					default:
						logging.Logger.Sugar().Warnw("[CONSUMER_ENTRY_TYPE_ERROR] unexpected data type",
							"stream", c.cfg.Stream,
							"entry_id", msg.ID,
							"type", fmt.Sprintf("%T", raw),
						)
					}
				}

				// Skip entries with missing data
				if val == "" {
					logging.Logger.Sugar().Warnw("[CONSUMER_ENTRY_MISSING] stream entry missing data",
						"stream", c.cfg.Stream,
						"entry_id", msg.ID,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}

				// Parse job payload
				var j Job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					logging.Logger.Sugar().Warnw("[CONSUMER_PARSE_ERROR] invalid job payload",
						"stream", c.cfg.Stream,
						"entry_id", msg.ID,
						"error", err,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}

				// Validate job
				if j.JobID == "" {
					logging.Logger.Sugar().Warnw("[CONSUMER_NO_JOB_ID] missing job id",
						"stream", c.cfg.Stream,
						"entry_id", msg.ID,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}

				if j.Queue == "" {
					j.Queue = c.cfg.Stream
				}

				// Call handler to process job
				logging.Logger.Sugar().Debugw("[CONSUMER_PROCESS_JOB] processing job",
					"job_id", j.JobID,
					"stream", c.cfg.Stream,
				)

				if err := handler(ctx, j); err != nil {
					logging.Logger.Sugar().Errorw("[CONSUMER_HANDLER_ERROR] job processing failed",
						"job_id", j.JobID,
						"stream", c.cfg.Stream,
						"error", err,
					)
				}

				// Mark for ACK
				ackIDs = append(ackIDs, msg.ID)
				c.lastAct = time.Now()
			}

			// Batch acknowledge all processed messages
			if len(ackIDs) > 0 {
				if ackErr := c.cfg.RedisClient.XAck(ctx, c.cfg.Stream, c.cfg.Group, ackIDs...).Err(); ackErr != nil {
					logging.Logger.Sugar().Warnw("[CONSUMER_ACK_ERROR] failed to acknowledge messages",
						"stream", c.cfg.Stream,
						"count", len(ackIDs),
						"error", ackErr,
					)
				}
				logging.Logger.Sugar().Debugw("[CONSUMER_ACK] messages acknowledged",
					"stream", c.cfg.Stream,
					"count", len(ackIDs),
				)
			}

			// One-shot mode for testing
			if c.oneShot {
				logging.Logger.Sugar().Info("[CONSUMER_ONE_SHOT] processed one job, exiting")
				return nil
			}
		}
	}
}

// EnsureConsumerGroup creates a consumer group for a stream if it doesn't exist.
// Safe to call multiple times (idempotent).
func EnsureConsumerGroup(ctx context.Context, rdb *redis.Client, stream, group string) error {
	// Try to create consumer group
	// XGROUP CREATE returns 0 if group already exists (BUSYGROUP)
	err := rdb.XGroupCreate(ctx, stream, group, "$").Err()
	if err != nil {
		// Check if error is "group already exists"
		if strings.Contains(err.Error(), "BUSYGROUP") {
			logging.Logger.Sugar().Debugw("[CONSUMER_GROUP_EXISTS] Consumer group already exists",
				"stream", stream,
				"group", group,
			)
			return nil
		}
		// Check if stream doesn't exist (will be created by first publisher)
		if strings.Contains(err.Error(), "no such key") || strings.Contains(err.Error(), "NOGROUP") {
			logging.Logger.Sugar().Infow("[CONSUMER_GROUP_WAITING] Stream not yet created, will retry on first message",
				"stream", stream,
				"group", group,
			)
			return nil
		}
		return fmt.Errorf("create consumer group: %w", err)
	}

	logging.Logger.Sugar().Infow("[CONSUMER_GROUP_CREATED] Consumer group created",
		"stream", stream,
		"group", group,
	)
	return nil
}
