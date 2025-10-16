// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package redis provides shared Redis connection utilities for Fluxibri services.
// This package consolidates Redis connection logic that was previously duplicated
// across multiple services, reducing code duplication and improving maintainability.
//
// Key features:
//   - Unified retry logic with exponential backoff
//   - Consistent timeout and connection parameters
//   - Centralized configuration for Redis connection settings
//   - Proper error handling and logging
//
// Usage:
//
//	opts, err := config.RedisOptions()
//	if err != nil {
//	    return err
//	}
//	client, err := ConnectWithRetry(opts, 5)
//	if err != nil {
//	    return err
//	}
//	defer client.Close()
package redis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
)

// ConnectWithRetry establishes a Redis connection with exponential backoff.
// This function consolidates the retry logic that was previously duplicated
// across multiple services (orchestrator, retriever, etc).
//
// Parameters:
//   - opts: Redis connection options from config.RedisOptions()
//   - maxRetries: Maximum number of connection attempts
//
// Returns:
//   - *redis.Client: Connected Redis client
//   - error: Connection error if all retries fail
func ConnectWithRetry(opts *redis.Options, maxRetries int) (*redis.Client, error) {
	var client *redis.Client
	var err error
	backoff := 1 * time.Second

	for i := 0; i < maxRetries; i++ {
		client = redis.NewClient(opts)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err = client.Ping(ctx).Err()
		cancel()

		if err == nil {
			logging.Logger.Sugar().Infow("Redis connection established",
				"attempt", i+1,
				"max_retries", maxRetries,
				"addr", opts.Addr,
			)
			return client, nil
		}
		_ = client.Close()

		if i < maxRetries-1 { // Don't sleep on last attempt
			logging.Logger.Sugar().Warnw("Redis connection attempt failed, retrying",
				"attempt", i+1,
				"max_retries", maxRetries,
				"error", err,
				"retry_in", backoff,
			)
			time.Sleep(backoff)
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}

	return nil, fmt.Errorf("failed to connect to Redis after %d attempts: %w", maxRetries, err)
}

// EnsureConsumerGroups creates the necessary Redis consumer groups for job queues.
// This function consolidates consumer group creation logic that was previously
// duplicated across services.
//
// Parameters:
//   - rdb: Redis client instance
//   - queues: List of queue names to create consumer groups for
//
// Returns:
//   - error: Any error encountered during consumer group creation
func EnsureConsumerGroups(rdb *redis.Client, queues []string) error {
	ctx := context.Background()

	for _, queue := range queues {
		if queue == "" {
			continue
		}

		// MKSTREAM makes this command idempotent. If the stream doesn't exist, it's created.
		err := rdb.XGroupCreateMkStream(ctx, queue, "worker-group", "$").Err()
		if err != nil {
			// If the group already exists, Redis returns a BUSYGROUP error, which we can ignore.
			if !strings.Contains(err.Error(), "BUSYGROUP") {
				return fmt.Errorf("failed to create consumer group for queue %s: %w", queue, err)
			}
			logging.Logger.Sugar().Infow("Consumer group already exists for stream",
				"queue", queue,
				"group", "worker-group",
			)
		} else {
			logging.Logger.Sugar().Infow("Created consumer group for stream",
				"queue", queue,
				"group", "worker-group",
			)
		}
	}
	return nil
}

// GetJobQueues returns the standard set of job queue names used across Fluxibri.
// This centralizes queue name configuration to avoid duplication.
func GetJobQueues() []string {
	return []string{
		config.JobQueueMicro(),
		config.JobQueueSmall(),
		config.JobQueueBig(),
		config.JobQueueVoice(),
	}
}

// ConnectFromConfig loads Redis options from Viper-backed configuration and attempts
// to establish a connection using ConnectWithRetry. This provides a single entrypoint
// for services that rely on the canonical configuration stack.
func ConnectFromConfig(maxRetries int) (*redis.Client, error) {
	opts, err := config.RedisOptions()
	if err != nil {
		return nil, fmt.Errorf("build redis options: %w", err)
	}
	return ConnectWithRetry(opts, maxRetries)
}
