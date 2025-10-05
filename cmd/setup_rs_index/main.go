// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

func RunE() error {
	config.Load()
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	host := viper.GetString("REDIS_RS_HOST")
	if host == "" {
		host = viper.GetString("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := viper.GetString("REDIS_RS_PORT")
	if port == "" {
		port = viper.GetString("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	index := viper.GetString("RS_INDEX_NAME")
	if index == "" {
		index = "emb_idx"
	}
	addr := host + ":" + port
	rdb := redis.NewClient(&redis.Options{
		Addr:        addr,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	if err := redisutil.EnsureIndex(context.Background(), rdb, index); err != nil {
		return err
	}
	fmt.Printf("RediSearch index %s ready\n", index)
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
