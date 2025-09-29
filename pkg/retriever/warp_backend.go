// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build warp_core

package retriever

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// warpBackend will eventually wrap the warpstore engine.
type warpBackend struct {
	store            *warpstore.Store
	embed            func(string) ([]float32, error)
	refineEnabled    bool
	refineInflate    int
	useTree          bool
	refineAuto       bool
	autoRefineMargin float32
	tauOverride      float32
}

func newWarpBackend() Backend {
	path := config.WarpMetadataPath()
	store, err := warpstore.Load(path)
	if err != nil {
		logging.Logger.Sugar().Warnw("warp load failed", "path", path, "error", err)
		return nil
	}
	// Refinement threshold (τ): explicit env wins; otherwise optional adaptive presets
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_THRESHOLD")); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			store.SetRefineThreshold(float32(f))
		}
	} else if envBool("WARP_ADAPT_TAU", false) {
		switch strings.ToLower(strings.TrimSpace(os.Getenv("ENERGY_MODE"))) {
		case "performance":
			store.SetRefineThreshold(0.08) // lower τ → mehr Refinement, höhere Qualität
		case "eco":
			store.SetRefineThreshold(0.18) // höheres τ → weniger Refinement, Energie sparen
		default: // balanced
			store.SetRefineThreshold(0.12)
		}
	}
	// Accept both canonical and alias flags for refinement toggle
	refine := envBool("WARP_REFINE", false) || envBool("WARP_REFINE_ENABLED", false)
	inflate := 3
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_INFLATE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			inflate = n
		}
	}
	// Tree/summaries retrieval: accept aliases to ease config
	useTree := envBool("WARP_USE_TREE", !refine) || envBool("WARP_TREE_ENABLED", !refine) || envBool("WARP_USE_SUMMARIES", !refine)
	refineAuto := envBool("WARP_REFINE_AUTO", false)
	margin := float32(0.12)
	if v := strings.TrimSpace(os.Getenv("WARP_REFINE_MARGIN")); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil && f >= 0 {
			margin = float32(f)
		}
	}

	emb := embedding.NewPhiMini(embedding.DefaultEndpoint).Encode
	backend := &warpBackend{
		store:            store,
		embed:            emb,
		refineEnabled:    refine,
		refineInflate:    inflate,
		useTree:          useTree,
		refineAuto:       refineAuto,
		autoRefineMargin: margin,
	}
	if refine {
		backend.tauOverride = store.LastTau()
	}
	return backend
}

func (b *warpBackend) Search(query string, topK int) (*SearchResult, error) {
	startAll := time.Now()
	b.refreshDynamicTau()
	vec, err := b.embed(query)
	if err != nil {
		return nil, err
	}
	if b.store != nil {
		b.store.SetEnergyMode(os.Getenv("ENERGY_MODE"))
	}
	var (
		ids          []int
		refined      bool
		gpuUsed      bool
		candCount    int
		decodeTime   time.Duration
		gpuAttempted bool
		gpuError     error
	)
	if b.refineEnabled {
		cand, qerr := b.store.Query(vec, topK*b.refineInflate)
		if qerr != nil {
			return nil, qerr
		}
		candCount = len(cand)
		start := time.Now()
		out, usedGPU, callErr := b.store.RefineGPU(vec, cand, topK)
		gpuAttempted = true
		decodeTime = time.Since(start)
		if callErr != nil {
			gpuError = callErr
			logging.Logger.Sugar().Debugw("warp gpu refine fallback", "error", callErr)
			ids, err = b.store.Refine(vec, cand, topK)
			if err != nil {
				return nil, err
			}
		} else {
			ids = out
			gpuUsed = usedGPU
		}
		refined = true
	} else if b.useTree {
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
	if candCount == 0 {
		candCount = len(ids)
	}
	if b.refineAuto && !refined && len(ids) > 0 {
		if b.shouldRefine(vec, ids) {
			cand := ids
			candCount = len(cand)
			start := time.Now()
			out, usedGPU, rerr := b.store.RefineGPU(vec, cand, topK)
			gpuAttempted = true
			decodeTime = time.Since(start)
			if rerr == nil && len(out) > 0 {
				ids = out
				gpuUsed = usedGPU
				refined = true
			} else if rerr != nil {
				if gpuError == nil {
					gpuError = rerr
				}
				logging.Logger.Sugar().Debugw("warp auto-refine skipped", "error", rerr)
			}
		}
	}
	var segments []string
	if len(ids) > 0 && b.store != nil {
		segments = b.store.Segments(ids)
	}
	res := make([]*pb.Document, len(ids))
	for i, id := range ids {
		doc := &pb.Document{DocId: fmt.Sprintf("%d", id)}
		if i < len(segments) {
			text := strings.TrimSpace(segments[i])
			if text != "" {
				doc.Content = text
			}
		}
		res[i] = doc
	}
	energy := b.estimateEnergy(refined, gpuUsed, candCount)
	mode := energy.Mode
	if mode == "" {
		mode = "cpu"
	}
	if gpuAttempted && decodeTime > 0 {
		outcome := "cpu"
		if gpuUsed {
			outcome = "gpu"
		} else if gpuError != nil {
			outcome = "fallback"
		}
		metrics.WarpGPURefineDuration.WithLabelValues(mode, outcome).Observe(decodeTime.Seconds())
		if gpuError != nil {
			metrics.WarpGPURefineFallbacks.WithLabelValues("execution_error").Inc()
		}
	}
	if refined {
		metrics.WarpRefineCandidates.WithLabelValues(mode).Add(float64(candCount))
		if decodeTime > 0 {
			metrics.WarpDecodeDuration.WithLabelValues(mode).Observe(decodeTime.Seconds())
		}
		if energy.Joules > 0 {
			metrics.WarpEnergyJoules.WithLabelValues(mode).Add(energy.Joules)
		}
	}
	// Optional fallback to Redis when latency is high or results are too sparse
	fallback := envBool("WARP_FALLBACK_REDIS", false)
	maxLatencyMs := 0
	if v := strings.TrimSpace(os.Getenv("WARP_MAX_LATENCY_MS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxLatencyMs = n
		}
	}
	minResults := 0
	if v := strings.TrimSpace(os.Getenv("WARP_MIN_RESULTS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			minResults = n
		}
	}
	took := time.Since(startAll)
	logging.Logger.Sugar().Debugw("warp search summary",
		"latency_ms", took.Milliseconds(),
		"refined", refined,
		"candidates", candCount,
		"gpu_attempted", gpuAttempted,
		"gpu_used", gpuUsed,
		"tau", b.store.LastTau(),
		"energy_mode", energy.Mode,
		"joules", energy.Joules,
		"result_count", len(res),
	)
	if fallback && ((maxLatencyMs > 0 && took.Milliseconds() > int64(maxLatencyMs)) || (minResults > 0 && len(res) < minResults)) {
		logging.Logger.Sugar().Infow("warp fallback to redis", "took_ms", took.Milliseconds(), "have", len(res), "need", minResults)
		rb := newRedisBackend()
		if alt, ferr := rb.Search(query, topK); ferr == nil && alt != nil {
			return alt, nil
		}
		// if fallback fails, continue with current result
	}
	return &SearchResult{Documents: res, Energy: energy}, nil
}

func (b *warpBackend) refreshDynamicTau() {
	if b == nil || b.store == nil {
		return
	}
	raw := strings.TrimSpace(os.Getenv("WARP_REFINE_THRESHOLD"))
	if raw == "" {
		return
	}
	val, err := strconv.ParseFloat(raw, 32)
	if err != nil {
		return
	}
	tau := float32(val)
	if tau <= 0 {
		return
	}
	if almostEqual32(tau, b.tauOverride) {
		return
	}
	b.store.SetRefineThreshold(tau)
	b.tauOverride = tau
	logging.Logger.Sugar().Debugw("warp tau override applied", "tau", tau)
}

func almostEqual32(a, b float32) bool {
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff <= 1e-4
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
	threshold := b.store.LastTau()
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

func (b *warpBackend) estimateEnergy(refined, gpuUsed bool, candidates int) *pb.EnergyHint {
	mode := "cpu"
	if gpuUsed {
		mode = "gpu"
	}
	joules := 0.02 + float64(candidates)*0.00015
	if refined {
		joules += 0.03 * float64(maxInt(1, b.refineInflate))
	}
	if gpuUsed {
		joules += 0.08 + float64(candidates)*0.0003
	}
	return &pb.EnergyHint{
		Mode:       mode,
		Joules:     joules,
		Detail:     fmt.Sprintf("refine=%t gpu=%t candidates=%d tau=%.3f", refined, gpuUsed, candidates, b.store.LastTau()),
		Refinement: uint32(candidates),
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
