// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides Redis-specific configuration management for Fluxibri Core.
//
// This file contains all Redis-related configuration functions extracted from the
// main config.go file to improve code organization and maintainability. It handles
// Redis connection configuration, pooling settings, and Redis-specific helper functions.
//
// # Redis Configuration Areas
//
//   - Connection settings (host, port, URL parsing)
//   - Pool configuration (size, timeout)
//   - Redis options building for go-redis client
//   - Stream and Pub/Sub configuration
//   - Container management settings
//
// # Usage
//
//	// Get Redis connection address
//	addr := config.RedisAddr()
//
//	// Build Redis options for client
//	opts, err := config.RedisOptions()
//
//	// Get stream configuration
//	block := config.RedisStreamBlock()
//
// # Integration
//
// This file works with the main configuration system and should be imported
// alongside the main config package for full Redis configuration support.
package config

import (
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

// RedisURL returns the full URL for the Redis server.
func RedisURL() string {
	return viper.GetString("REDIS_URL")
}

// RedisAddr returns host:port for the redis server.
// When REDIS_URL is set it is parsed with redis.ParseURL.
func RedisAddr() string {
	if u := RedisURL(); u != "" {
		if opts, err := redis.ParseURL(u); err == nil {
			return opts.Addr
		}
	}
	host := getString("REDIS_HOST", "localhost")
	port := getString("REDIS_PORT", "6379")
	return host + ":" + port
}

// RedisHost returns the Redis host.
func RedisHost() string {
	return getString("REDIS_HOST", "localhost")
}

// RedisPort returns the Redis port.
func RedisPort() int {
	return getInt("REDIS_PORT", 6379)
}

// RedisPassword returns the Redis password.
func RedisPassword() string {
	return viper.GetString("REDIS_PASSWORD")
}

// RedisContainerName returns the Redis container name.
func RedisContainerName() string {
	return getString("REDIS_CONTAINER_NAME", "redis")
}

// RedisPoolSize returns the Redis connection pool size.
func RedisPoolSize() int {
	return getInt("REDIS_POOL_SIZE", 0)
}

// RedisPoolTimeout returns the Redis pool timeout duration.
func RedisPoolTimeout() time.Duration {
	ms := getInt("REDIS_POOL_TIMEOUT_MS", 0)
	if ms <= 0 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

// RedisOptions builds redis.Options using the repository configuration.
func RedisOptions() (*redis.Options, error) {
	poolSize := RedisPoolSize()
	poolTimeout := RedisPoolTimeout()
	if u := RedisURL(); u != "" {
		opts, err := redis.ParseURL(u)
		if err != nil {
			return nil, err
		}
		if opts.Password == "" {
			if pw := RedisPassword(); pw != "" {
				opts.Password = pw
			}
		}
		if poolSize > 0 {
			opts.PoolSize = poolSize
		}
		if poolTimeout > 0 {
			opts.PoolTimeout = poolTimeout
		}
		return opts, nil
	}
	addr := fmt.Sprintf("%s:%d", RedisHost(), RedisPort())
	opts := &redis.Options{
		Addr:        addr,
		DB:          viper.GetInt("REDIS_DB"),
		PoolSize:    poolSize,
		PoolTimeout: poolTimeout,
	}
	if opts.Password == "" {
		if pw := RedisPassword(); pw != "" {
			opts.Password = pw
		}
	}
	return opts, nil
}

// RedisAutoPort returns whether Redis should use auto-assigned ports.
func RedisAutoPort() bool {
	return viper.GetBool("REDIS_AUTO_PORT")
}

// RedisForceFree returns whether to force free Redis ports.
func RedisForceFree() bool {
	return viper.GetBool("REDIS_FORCE_FREE")
}

// RedisServerBin returns the Redis server binary path.
func RedisServerBin() string {
	return viper.GetString("REDIS_SERVER_BIN")
}

// RedisConf returns the Redis configuration file path.
func RedisConf() string {
	return viper.GetString("REDIS_CONF")
}

// RedisSkipStart returns whether to skip starting Redis.
func RedisSkipStart() bool {
	return viper.GetBool("REDIS_SKIP_START")
}

// RedisPubSubTimeout returns the Pub/Sub timeout duration.
// Values are interpreted as seconds with fractional support.
func RedisPubSubTimeout() time.Duration {
	sec := viper.GetFloat64("REDIS_PUBSUB_TIMEOUT")
	if sec <= 0 {
		sec = 1
	}
	return time.Duration(sec * float64(time.Second))
}

// RedisStreamBlock returns the XREAD block duration (defaults to 5 seconds).
func RedisStreamBlock() time.Duration {
	ms := viper.GetInt("REDIS_STREAM_BLOCK_MS")
	if ms <= 0 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

// RedisStreamBackoff returns the maximum backoff applied after Redis errors.
func RedisStreamBackoff() time.Duration {
	ms := viper.GetInt("REDIS_STREAM_BACKOFF_MS")
	if ms <= 0 {
		ms = 2000
	}
	return time.Duration(ms) * time.Millisecond
}

// Helper function to read a string with a fallback (moved from main config.go)
func getString(key, def string) string {
	if v := viper.GetString(key); v != "" {
		return v
	}
	return def
}

// Helper function to read an int with a fallback (moved from main config.go)
func getInt(key string, def int) int {
	if v := viper.GetInt(key); v != 0 {
		return v
	}
	return def
}
