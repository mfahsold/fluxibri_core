// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfahsold/llm_local/pkg/embedding"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/warpstore"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// warpBackend will eventually wrap the warpstore engine.
type warpBackend struct {
	store *warpstore.Store
	embed func(string) ([]float32, error)
}

// newWarpBackend loads the warpstore from WARP_PATH.
func newWarpBackend() Backend {
	dir := os.Getenv("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	path := os.Getenv("WARP_PATH")
	if path == "" {
		path = filepath.Join(dir, "warp.index")
	}
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnf("warp load failed: %v", err)
		return nil
	}
	emb := embedding.NewPhiMini(embedding.DefaultEndpoint).Encode
	return &warpBackend{store: store, embed: emb}
}

func (b *warpBackend) Search(query string, topK int) ([]*pb.Document, error) {
	vec, err := b.embed(query)
	if err != nil {
		return nil, err
	}
	ids, err := b.store.Query(vec, topK)
	if err != nil {
		return nil, err
	}
	res := make([]*pb.Document, len(ids))
	for i, id := range ids {
		res[i] = &pb.Document{DocId: fmt.Sprintf("%d", id)}
	}
	return res, nil
}

func (b *warpBackend) Name() string { return "warp" }
