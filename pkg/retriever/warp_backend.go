// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"fmt"
	"os"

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
	path := os.Getenv("WARP_STORE_PATH")
	if path == "" {
		path = "context_builder/warp.gob"
	}
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnf("warp-core load failed: %v", err)
		return nil
	}
	if !store.Loaded() {
		logging.Logger.Sugar().Warn("warp-core store not loaded")
		return nil
	}
	return &warpBackend{store: store}
}

func (b *warpBackend) Search(query string, topK int) (*SearchResult, error) {
	// For text queries, we need to embed them first
	emb := embedding.NewPhiMini(os.Getenv("PHI_MINI_ENDPOINT"))
	if emb == nil {
		return nil, fmt.Errorf("warp-core: embedding service unavailable")
	}

	embVec, err := emb.Embed(query)
	if err != nil {
		return nil, fmt.Errorf("warp-core: embedding failed: %w", err)
	}

	// Use RetrieveTokens for context retrieval
	tokenIDs, err := b.store.RetrieveTokens(embVec, topK)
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
