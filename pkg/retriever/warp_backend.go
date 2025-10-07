// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

// warpBackend wraps the Warp-Core store for retrieval.
type warpBackend struct {
	store *warpstore.Store
}

func newWarpBackend() Backend {
	path := strings.TrimSpace(viper.GetString("WARP_STORE_PATH"))
	if path == "" {
		// Prefer the canonical WARP_PATH/derived location used by Dev Up
		path = config.WarpMetadataPath()
	}
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnf("warp-core load failed: %v", err)
		return nil
	}
	// warpstore.Load() returns a Store with an initialized context tree when successful.
	if store == nil {
		logging.Logger.Sugar().Warn("warp-core store nil after load")
		return nil
	}
	if !store.IsLoaded() {
		logging.Logger.Sugar().Warn("warp-core store not ready after load")
		return nil
	}
	return &warpBackend{store: store}
}

func (b *warpBackend) Search(ctx context.Context, query string, topK int) (*SearchResult, error) {
	// For text queries, we need to embed them first
	embedder, err := embedding.SelectEmbedder()
	if err != nil {
		if errors.Is(err, embedding.ErrEnvEmbedderUnavailable) {
			return nil, fmt.Errorf("warp-core: %w", err)
		}
		return nil, fmt.Errorf("warp-core: embedding init failed: %w", err)
	}
	if embedder == nil || embedder.Embed == nil {
		return nil, fmt.Errorf("warp-core: embedding service unavailable; set WARP_EMBED_ENDPOINT or PHI_MINI_ENDPOINT")
	}

	embVec, err := embedder.Embed(query)
	if err != nil {
		return nil, fmt.Errorf("warp-core: embedding failed: %w", err)
	}

	// Convert []float64 -> []float32 for the warp store API
	q := make([]float32, len(embVec))
	for i, v := range embVec {
		q[i] = float32(v)
	}

	// Use RetrieveTokens for context retrieval
	var (
		tokenIDs []int
		err      error
	)
	if hints := warpHintsFromContext(ctx); len(hints) > 0 {
		if warpHints := convertWarpHints(hints); warpHints != nil {
			tokenIDs, err = b.store.RetrieveTokensWithHints(q, topK, *warpHints)
		}
	}
	if tokenIDs == nil && err == nil {
		tokenIDs, err = b.store.RetrieveTokens(q, topK)
	}
	if err != nil {
		return nil, fmt.Errorf("warp-core: retrieval failed: %w", err)
	}

	// Convert token IDs to documents
	docs := make([]*pb.Document, len(tokenIDs))
	for i, id := range tokenIDs {
		segments := b.store.Segments([]int{id})
		content := ""
		if len(segments) > 0 {
			content = segments[0]
		}
		metadata := b.store.GetMetadata(id)
		docs[i] = &pb.Document{
			DocId:    fmt.Sprintf("warp_%d", id),
			Content:  content,
			Metadata: metadata,
		}
	}

	return &SearchResult{Documents: docs}, nil
}

func (b *warpBackend) Name() string { return "warp-core" }

func convertWarpHints(raw map[string]string) *warpstore.SearchHints {
	if len(raw) == 0 {
		return nil
	}
	hints := warpstore.SearchHints{}
	if v, ok := raw["warp-probe-scale"]; ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
			hints.ProbeScale = f
		}
	}
	if v, ok := raw["warp-candidate-multiplier"]; ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
			hints.CandidateMultiplier = f
		}
	}
	if v, ok := raw["warp-probe-min"]; ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
			hints.MinProbe = int(f)
		}
	}
	if v, ok := raw["warp-probe-max"]; ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
			hints.MaxProbe = int(f)
		}
	}
	if hints.IsZero() {
		return nil
	}
	return &hints
}

func (b *warpBackend) HealthCheck(ctx context.Context) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if b == nil || b.store == nil {
		return fmt.Errorf("warp-core: store unavailable")
	}
	if !b.store.IsLoaded() {
		return fmt.Errorf("warp-core: store not loaded")
	}
	if err := b.store.MemvidError(); err != nil && b.store.MemvidEnabled() {
		return fmt.Errorf("warp-core: memvid error: %w", err)
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}
