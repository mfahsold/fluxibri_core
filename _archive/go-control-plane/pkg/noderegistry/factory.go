// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/redis/go-redis/v9"
)

// NewService creates a gRPC service using the configured backend.
func NewService() (GRPCService, error) {
	switch config.NodeRegistryBackend() {
	case "redis":
		return newRedisServiceFromConfig()
	default:
		nodesPath := config.NodesFile()
		hwPath := config.HardwareFile()
		if hwPath == "" {
			hwPath = filepath.Join(filepath.Dir(nodesPath), "hardware.yaml")
		}
		return NewServiceWithRegistry(NewWithHardware(nodesPath, hwPath)), nil
	}
}

// NewServiceWithRegistry exposes a custom registry implementation via gRPC.
func NewServiceWithRegistry(reg Registry) GRPCService {
	return &Service{registry: reg}
}

func newRedisServiceFromConfig() (GRPCService, error) {
	opts, err := config.RedisOptions()
	if err != nil {
		return nil, fmt.Errorf("node registry redis config: %w", err)
	}
	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("node registry redis ping: %w", err)
	}
	return NewRedisService(client, config.NodeRegistryTTL()), nil
}
