// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mfahsold/llm_local/pkg/embedding"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/warpstore"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// warpBackend will eventually wrap the warpstore engine.
type warpBackend struct {
	store *warpstore.Store
	embed func(string) ([]float32, error)
	// Options (env-driven)
	refineEnabled bool
	refineInflate int
	useTree       bool
	refineAuto    bool
	autoRefineMargin float32
}

// newWarpBackend loads the warpstore from WARP_PATH.
func newWarpBackend() Backend {
	dir := os.Getenv("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	path := os.Getenv("WARP_PATH")
	if path == "" {
		path = filepath.Join(dir, "warp.gob")
	}
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnf("warp load failed: %v", err)
		return nil
	}
	// Configure refine threshold (optional)
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_THRESHOLD")); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			store.SetRefineThreshold(float32(f))
		}
	}
	// Options: enable refine, inflation, and whether to prefer the tree path
	refine := envBool("WARP_REFINE", false)
	inflate := 3
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_INFLATE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			inflate = n
		}
	}
	useTree := envBool("WARP_USE_TREE", !refine)
	refineAuto := envBool("WARP_REFINE_AUTO", false)
	margin := float32(0.12)
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_MARGIN")); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil && f >= 0 {
			margin = float32(f)
		}
	}

	emb := embedding.NewPhiMini(embedding.DefaultEndpoint).Encode
	return &warpBackend{
		store:            store,
		embed:            emb,
		refineEnabled:   refine,
		refineInflate:   inflate,
		useTree:         useTree,
		refineAuto:      refineAuto,
		autoRefineMargin: margin,
	}
}

func (b *warpBackend) Search(query string, topK int) ([]*pb.Document, error) {
	vec, err := b.embed(query)
	if err != nil {
		return nil, err
	}
	var ids []int
	refined := false
	if b.refineEnabled {
		// Query with inflated candidate set then refine down to topK
		cand, qerr := b.store.Query(vec, topK*b.refineInflate)
		if qerr != nil {
			return nil, qerr
		}
		ids, err = b.store.Refine(vec, cand, topK)
		if err != nil {
			return nil, err
		}
		refined = true
	} else if b.useTree {
		// Prefer tree-aware retrieval; if empty, fallback to Y-only index
		ids, err = b.store.RetrieveTokens(vec, topK)
		if err != nil || len(ids) == 0 {
			ids, err = b.store.Query(vec, topK)
			if err != nil {
				return nil, err
			}
		}
	} else {
		ids, err = b.store.Query(vec, topK)
		if err != nil {
			return nil, err
		}
	}
	if b.refineAuto && !refined && len(ids) > 0 {
		if b.shouldRefine(vec, ids) {
			if out, rerr := b.store.Refine(vec, ids, topK); rerr == nil && len(out) > 0 {
				ids = out
			} else if rerr != nil {
				logging.Logger.Sugar().Debugw("warp auto-refine skipped", "error", rerr)
			}
		}
	}
	res := make([]*pb.Document, len(ids))
	for i, id := range ids {
		res[i] = &pb.Document{DocId: fmt.Sprintf("%d", id)}
	}
	return res, nil
}

func (b *warpBackend) shouldRefine(query []float32, ids []int) bool {
	if b.store == nil || len(ids) == 0 {
		return false
	}
	for _, cand := range b.store.LastCandidates() {
		if cand.ShouldRefine {
			return true
		}
	}
	bounds := b.store.LastCandidateBounds()
	if len(bounds) == 0 {
		computed, err := b.store.DistanceBounds(query, ids)
		if err != nil {
			logging.Logger.Sugar().Debugw("warp distance bounds", "error", err)
			return false
		}
		bounds = computed
	}
	if len(bounds) == 0 {
		return false
	}
	threshold := b.store.RefineThreshold()
	margin := b.autoRefineMargin
	bestLower := float32(math.MaxFloat32)
	bestUpper := float32(math.MaxFloat32)
	for _, bound := range bounds {
		if bound.Lower < bestLower {
			bestLower = bound.Lower
		}
		if bound.Upper < bestUpper {
			bestUpper = bound.Upper
		}
		if threshold > 0 && bound.Lower <= threshold && bound.Upper > threshold {
			return true
		}
	}
	if margin > 0 && bestUpper < math.MaxFloat32 && bestLower < math.MaxFloat32 {
		if bestUpper-bestLower > margin {
			return true
		}
	}
	return false
}

func envBool(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func (b *warpBackend) Name() string { return "warp" }
