// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"fmt"
	"math/rand"
)

// ShardService forwards requests to multiple Service backends.
// It is a minimal placeholder for future distributed inference.
type ShardService struct {
	services  []Service
	lastShard int // Track which shard was used last
}

// NewShardService returns a Service that calls each backend in order.
func NewShardService(shards []Service) Service {
	return &ShardService{services: shards, lastShard: -1}
}

// Generate forwards the prompt to a randomly selected shard.
func (s *ShardService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	if len(s.services) == 0 {
		return fmt.Errorf("no shards available")
	}
	idx := rand.Intn(len(s.services))
	s.lastShard = idx
	return s.services[idx].Generate(ctx, prompt, opts, cb)
}

// Embed returns the embedding from the first shard.
func (s *ShardService) Embed(input string) ([]float64, error) {
	if len(s.services) == 0 {
		return nil, fmt.Errorf("no shards configured")
	}
	return s.services[0].Embed(input)
}

// Close closes all shards and returns the first error.
func (s *ShardService) Close() error {
	for _, svc := range s.services {
		if err := svc.Close(); err != nil {
			return err
		}
	}
	return nil
}

// GetLastMetrics returns metrics from the last used shard
func (s *ShardService) GetLastMetrics() *TokenMetrics {
	if s.lastShard >= 0 && s.lastShard < len(s.services) {
		return s.services[s.lastShard].GetLastMetrics()
	}
	return nil
}
