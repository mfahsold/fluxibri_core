// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"fmt"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// warpBackend wraps the Warp-Core store for retrieval.
type warpBackend struct {
	store *warpstore.Store
}

func newWarpBackend() Backend {
    path := strings.TrimSpace(os.Getenv("WARP_STORE_PATH"))
    if path == "" {
        // Prefer the canonical WARP_PATH/derived location used by Dev Up
        path = config.WarpMetadataPath()
    }
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnf("warp-core load failed: %v", err)
		return nil
	}
    // warpstore.Load() returns a ready-to-query store when successful.
    // No explicit Loaded() method exists on *warpstore.Store; a non-nil store
    // with a built context tree is considered usable.
    if store == nil {
        logging.Logger.Sugar().Warn("warp-core store nil after load")
        return nil
    }
	return &warpBackend{store: store}
}

func (b *warpBackend) Search(query string, topK int) (*SearchResult, error) {
    // For text queries, we need to embed them first
    embedFn, endpoint := embedding.EmbedderFromEnv()
    if embedFn == nil {
        return nil, fmt.Errorf("warp-core: embedding service unavailable; set WARP_EMBED_ENDPOINT or PHI_MINI_ENDPOINT")
    }

    embVec, err := embedFn(query)
    if err != nil {
        return nil, fmt.Errorf("warp-core: embedding failed: %w", err)
    }

    // Convert []float64 -> []float32 for the warp store API
    q := make([]float32, len(embVec))
    for i, v := range embVec {
        q[i] = float32(v)
    }

    // Use RetrieveTokens for context retrieval
    tokenIDs, err := b.store.RetrieveTokens(q, topK)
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
		docs[i] = &pb.Document{
			DocId:   fmt.Sprintf("warp_%d", id),
			Content: content,
		}
	}

	return &SearchResult{Documents: docs}, nil
}

func (b *warpBackend) Name() string { return "warp-core" }
