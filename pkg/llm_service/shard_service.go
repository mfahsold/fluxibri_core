// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"fmt"
)

// ShardService forwards requests to multiple Service backends.
// It is a minimal placeholder for future distributed inference.
type ShardService struct{ shards []Service }

// NewShardService returns a Service that calls each backend in order.
func NewShardService(shards []Service) Service { return &ShardService{shards: shards} }

// Generate forwards the prompt to all shards sequentially.
// It stops on the first error.
func (s *ShardService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	for _, svc := range s.shards {
		if err := svc.Generate(ctx, prompt, opts, cb); err != nil {
			return err
		}
	}
	return nil
}

// Embed returns the embedding from the first shard.
func (s *ShardService) Embed(input string) ([]float64, error) {
	if len(s.shards) == 0 {
		return nil, fmt.Errorf("no shards configured")
	}
	return s.shards[0].Embed(input)
}

// Close closes all shards and returns the first error.
func (s *ShardService) Close() error {
	var err error
	for _, svc := range s.shards {
		if e := svc.Close(); e != nil && err == nil {
			err = e
		}
	}
	return err
}
