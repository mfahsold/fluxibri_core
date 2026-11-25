// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build wireinject

package main

import (
	"github.com/google/wire"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
)

func InitOrchestrator(cfg orchestratorConfig) (*server, error) {
	wire.Build(
		newRedisClient,
		newRetriever,
		newServer,
	)
	return nil, nil
}

type orchestratorConfig struct{}

func newRedisClient() *redis.Client                                   { return nil }
func newRetriever(cfg orchestratorConfig) (pb.RetrieverClient, error) { return nil, nil }
func newServer(rdb *redis.Client, retr pb.RetrieverClient) *server    { return nil }
