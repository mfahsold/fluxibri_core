// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later
//lint:file-ignore U1000 GPU-aware helpers are staged for the next Warp energy manager rollout

package warpstore

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/contexttree"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/cache"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/compress"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/index"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/index/graph"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/ivf"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/persist"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
	"github.com/spf13/viper"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

var (
	// warpDuplicateCandidateTotal is a Prometheus counter for duplicate vectors detected.
	warpDuplicateCandidateTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "warp_duplicate_candidate_total",
		Help: "Total number of duplicate vector candidates detected during ingest.",
	})
	warpAdaptiveEpsilonHotRanges = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_hot_ranges",
		Help: "Number of Y-index ranges currently classified as hot with tight epsilon bounds.",
	}, []string{"store"})
	warpAdaptiveEpsilonColdRanges = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_cold_ranges",
		Help: "Number of Y-index ranges currently classified as cold with loose epsilon bounds.",
	}, []string{"store"})
	warpAdaptiveEpsilonTotalRanges = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_total_ranges",
		Help: "Total number of Y-index ranges tracked by the adaptive epsilon tuner.",
	}, []string{"store"})
	warpAdaptiveEpsilonAvgHotHits = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_avg_hot_hits",
		Help: "Average query count for hot Y-index ranges within the current adaptation window.",
	}, []string{"store"})
	warpAdaptiveEpsilonAvgColdHits = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_avg_cold_hits",
		Help: "Average query count for cold Y-index ranges within the current adaptation window.",
	}, []string{"store"})
	warpAdaptiveEpsilonLastUpdate = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_adaptive_epsilon_last_update_timestamp",
		Help: "Unix timestamp of the last adaptive epsilon recalculation cycle.",
	}, []string{"store"})
	warpPQCacheSize = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_size",
		Help: "Number of PQ centroids currently resident in the warmup cache.",
	}, []string{"store"})
	warpPQCacheCapacity = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_capacity",
		Help: "Configured capacity of the PQ centroid warmup cache.",
	}, []string{"store"})
	warpPQCacheHitRate = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_hit_rate",
		Help: "Hit rate of the PQ centroid warmup cache during the current process lifetime.",
	}, []string{"store"})
	warpPQCacheHits = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_hits_total",
		Help: "Total number of PQ centroid cache hits since process start.",
	}, []string{"store"})
	warpPQCacheMisses = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_misses_total",
		Help: "Total number of PQ centroid cache misses since process start.",
	}, []string{"store"})
	warpPQCacheEvictions = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "warp_pq_cache_evictions_total",
		Help: "Total number of PQ centroid cache evictions since process start.",
	}, []string{"store"})
)

func init() {
	// It's a good practice to register Prometheus metrics in an init function.
	// Use MustRegister to panic on registration errors, which are programming mistakes.
	prometheus.MustRegister(warpDuplicateCandidateTotal)
	prometheus.MustRegister(
		warpAdaptiveEpsilonHotRanges,
		warpAdaptiveEpsilonColdRanges,
		warpAdaptiveEpsilonTotalRanges,
		warpAdaptiveEpsilonAvgHotHits,
		warpAdaptiveEpsilonAvgColdHits,
		warpAdaptiveEpsilonLastUpdate,
		warpPQCacheSize,
		warpPQCacheCapacity,
		warpPQCacheHitRate,
		warpPQCacheHits,
		warpPQCacheMisses,
		warpPQCacheEvictions,
	)
}

// Store manages compressed embeddings using the Warp-Core pipeline.
type Store struct {
	metaPath   string
	videoPath  string
	segmentDir string
	indexPath  string
	indexHash  string
	videoHash  string

	mean      []float64
	u1        []float64
	u2        []float64
	u3        []float64
	indexY    []float32
	residuals []float32
	sortedY   []float32
	sortedIDs []int

	docMetadata []string // Human-readable source names for each document

	pqRefiner *pqRefiner
	pqCodes   [][]uint8

	rawVectors     *mappedRawVectors
	rawVectorsPath string
	rawVectorsHash string
	rawVectorDims  int
	rawVectorCount int

	// Phase 5: AVQ data for three-stage refinement
	avqCodes [][]uint8    // Per-vector AVQ codes (N × D uint8)
	avqMean  []float32    // Per-dimension mean (D float32)
	avqScale []float32    // Per-dimension scale: 1/√variance (D float32)
	avqMu    sync.RWMutex // Protects avqCodes, avqMean, avqScale from concurrent access

	cbcrLocal               [][2]float32
	cbcrQuant               []byte
	cacheMu                 sync.RWMutex
	cbcrCache               *cache.CbCrCache // OPT-03: LRU bounded cache (18× memory reduction)
	tauScale                float32
	energyProfile           atomic.Value // stores energy.Profile
	energySignals           atomic.Value // stores energy.Signals
	gpuEnabled              bool
	signalsTTL              time.Duration
	gpuSamplerOnce          sync.Once
	gpuSamplerCancel        context.CancelFunc
	gpuInFlight             int64
	gpuScratch              *gpuScratchPool
	gpuScratchPerOpBytes    int64
	gpuScratchMaxConcurrent int
	clusterAlertPct         float64
	clusterAlertTop         int
	clusterSkewWarned       bool
	graphFrontend           *graph.Frontend
	graphDim                int
	graphUseCb              bool
	graphUseCr              bool

	memvid             memvidAPI
	memvidError        error
	memvidUsed         bool
	yIndex             yIndex
	yIndexMode         string
	yIndexNList        int
	yIndexNProbe       int
	yIndexMaxErr       int
	yIndexWindow       int
	yIndexAdaptive     bool
	pcaTracker         pcaSource
	pcaMonitor         *pcaRebuildMonitor
	pcaRebuildMu       sync.Mutex
	pcaRebuildInFlight bool
	nvjpegFused        bool

	// Refinement and indexing state
	refineThreshold  float32
	candidateInflate int
	tauFloor         float32
	tauAlpha         float32
	tauAdaptive      bool
	lastTau          float32
	ivfIndex         *ivf.IVFIndex
	residualMeta     residualVideoMeta
	residualCodec    string

	// Candidate tracking state
	candMu         sync.RWMutex
	lastCandidates []contexttree.Candidate
	lastBounds     []CandidateBound
	lastYDistances []float32

	// Update synchronization
	updateMu sync.Mutex

	// Phase 3: Modular components
	compressor        *compress.PCACompressor
	yIndexModule      index.YIndex
	queryPlanner      *query.Planner
	queryRefiner      *query.Refiner
	hybridRefiner     *query.HybridRefiner     // Phase 4: Two-stage PQ → YCbCr hybrid refinement
	threeStageRefiner *query.ThreeStageRefiner // Phase 5: Three-stage PQ → AVQ → YCbCr refinement
	adaptiveThresh    *query.AdaptiveThreshold
	serializer        persist.Serializer

	// OPT-06: Centralized configuration (Phase 1.3)
	cfg *Config

	tree *contexttree.HierarchicalContext

	strategies *refinementStrategies

	// Phase 1.1: Duplicate detection via LSH fingerprinting
	duplicateDetector *DuplicateDetector
}

// SearchHints provide per-query overrides for ANN search parameters.
type SearchHints struct {
	ProbeScale          float64
	CandidateMultiplier float64
	MinProbe            int
	MaxProbe            int
}

// IsZero reports whether all overrides are unset.
func (h SearchHints) IsZero() bool {
	return h.ProbeScale <= 0 && h.CandidateMultiplier <= 0 && h.MinProbe <= 0 && h.MaxProbe <= 0
}

// IsLoaded reports whether the store is ready to serve queries.
// A store is considered loaded when the context tree and Y index are populated.
func (s *Store) IsLoaded() bool {
	if s == nil {
		return false
	}
	if s.tree == nil || len(s.indexY) == 0 {
		return false
	}
	return true
}

// LastTau returns the most recently applied refinement threshold (τ)
// captured during the last retrieval/refinement pass. This accessor exists
// so integration layers (e.g., retriever backends) can surface tau in energy
// hints and logs without depending on unexported fields.
func (s *Store) LastTau() float32 { return s.lastTau }

// SetEnergyMode records the latest energy mode so adaptive logic can respond to
// power budgets (e.g., skipping GPU refinement in eco modes).
func (s *Store) SetEnergyMode(mode string) {
	s.SetEnergyProfile(energy.ParseProfile(mode))
}

func (s *Store) exactStrategyConfig() query.ExactStrategyConfig {
	cfg := query.ExactStrategyConfig{}
	if s == nil || s.cfg == nil {
		return cfg
	}
	if s.cfg.ExactCandidateCutoff > 0 {
		cfg.MaxCandidates = s.cfg.ExactCandidateCutoff
	}
	if s.cfg.ExactKThreshold > 0 {
		cfg.MaxK = s.cfg.ExactKThreshold
	}
	return cfg
}

// SetEnergyProfile records the supplied profile, normalising unknown modes to
// balanced defaults so downstream decisions never observe an invalid state.
func (s *Store) SetEnergyProfile(profile energy.Profile) {
	if s == nil {
		return
	}
	if profile.Mode == energy.Unknown {
		profile = energy.NewProfile(energy.Balanced)
	}
	s.energyProfile.Store(profile)
	energy.SetCurrent(profile)
}

// UpdateEnergySignals stores the latest Honey Badger / NVML telemetry so the
// GPU gating heuristics can react to live conditions.
func (s *Store) UpdateEnergySignals(signals energy.Signals) {
	if s == nil {
		return
	}
	if signals.Timestamp.IsZero() {
		signals.Timestamp = time.Now()
	}
	s.energySignals.Store(signals.Normalised())
}

func (s *Store) currentSignals() energy.Signals {
	if s == nil {
		return energy.Signals{}
	}
	if val := s.energySignals.Load(); val != nil {
		if signals, ok := val.(energy.Signals); ok {
			return signals
		}
	}
	return energy.Signals{}
}

func (s *Store) startPCAMonitor() {
	if s == nil {
		return
	}
	if s.pcaMonitor != nil {
		s.pcaMonitor.stop()
		s.pcaMonitor = nil
	}
	if s.cfg == nil || !s.cfg.AutoRebuildEnabled || s.pcaTracker == nil {
		return
	}
	minSpan := time.Duration(s.cfg.AutoRebuildMinMinutes) * time.Minute
	interval := time.Duration(s.cfg.AutoRebuildCheckSeconds) * time.Second
	cooldown := time.Duration(s.cfg.AutoRebuildCooldownMinutes) * time.Minute
	monitor := newPCARebuildMonitor(s.pcaTracker, minSpan, interval, cooldown, s.handlePCASuggestion)
	monitor.start(context.Background())
	s.pcaMonitor = monitor
}

func (s *Store) stopPCAMonitor() {
	if s == nil || s.pcaMonitor == nil {
		return
	}
	s.pcaMonitor.stop()
	s.pcaMonitor = nil
}

func (s *Store) handlePCASuggestion(_ context.Context, stats StreamingPCAStats) {
	metrics.WarpPCASuggestedRebuilds.Inc()
	var minutesBelow float64
	if !stats.YVarianceBelowSince.IsZero() {
		minutesBelow = time.Since(stats.YVarianceBelowSince).Minutes()
	}
	logging.Logger.Sugar().Warnw(
		"warpstore: streaming PCA suggests rebuild",
		"y_variance_ratio", stats.YVarianceRatio,
		"y_variance_floor", stats.YVarianceFloor,
		"minutes_below_floor", minutesBelow,
		"samples_processed", stats.SamplesProcessed,
	)
	s.schedulePCARebuild(stats)
}

func (s *Store) rebuildStreamingPCAFromVectors(vectors [][]float32) {
	if s == nil {
		return
	}
	if len(vectors) == 0 {
		s.pcaTracker = nil
		if s.pcaMonitor != nil {
			s.pcaMonitor.updateSource(nil)
		}
		return
	}
	dims := len(vectors[0])
	tracker := NewStreamingPCA(dims, 3)
	for _, vec := range vectors {
		if len(vec) != dims {
			continue
		}
		if err := tracker.Update(vec); err != nil {
			continue
		}
	}
	s.pcaTracker = tracker
	if s.pcaMonitor != nil {
		s.pcaMonitor.updateSource(tracker)
	}
}

func (s *Store) schedulePCARebuild(stats StreamingPCAStats) {
	if s == nil {
		return
	}
	if len(s.indexY) == 0 || s.compressor == nil {
		metrics.WarpPCARebuilds.WithLabelValues("skipped").Inc()
		logging.Logger.Sugar().Infow("warpstore: skipping PCA rebuild suggestion (store not ready)", "samples_processed", stats.SamplesProcessed)
		return
	}
	s.pcaRebuildMu.Lock()
	if s.pcaRebuildInFlight {
		s.pcaRebuildMu.Unlock()
		metrics.WarpPCARebuilds.WithLabelValues("dedupe").Inc()
		return
	}
	s.pcaRebuildInFlight = true
	s.pcaRebuildMu.Unlock()

	go func() {
		start := time.Now()
		err := s.UpdateFromBatch(nil, 0)
		duration := time.Since(start).Seconds()
		if metrics.WarpPCARebuildDuration != nil {
			metrics.WarpPCARebuildDuration.Observe(duration)
		}
		if err != nil {
			metrics.WarpPCARebuilds.WithLabelValues("error").Inc()
			logging.Logger.Sugar().Errorw("warpstore: PCA rebuild failed", "error", err, "duration_seconds", duration)
		} else {
			metrics.WarpPCARebuilds.WithLabelValues("success").Inc()
			logging.Logger.Sugar().Infow("warpstore: PCA rebuild completed", "duration_seconds", duration)
		}
		s.pcaRebuildMu.Lock()
		s.pcaRebuildInFlight = false
		s.pcaRebuildMu.Unlock()
	}()
}

func (s *Store) currentEnergyMode() string {
	return s.currentEnergyProfile().String()
}

func (s *Store) currentEnergyModeValue() energy.Mode {
	return s.currentEnergyProfile().Mode
}

func (s *Store) currentEnergyModeLabel() string {
	return s.currentEnergyProfile().String()
}

func (s *Store) currentEnergyProfile() energy.Profile {
	if s == nil {
		return energy.NewProfile(energy.Balanced)
	}
	if v := s.energyProfile.Load(); v != nil {
		if profile, ok := v.(energy.Profile); ok && profile.Mode != energy.Unknown {
			return profile
		}
	}
	profile := energy.Current()
	s.energyProfile.Store(profile)
	return profile
}

// PQEnabled reports whether the store has Product Quantization codes available
// for refinement. Legacy integration tests still depend on this accessor even
// though the internal representation moved to pqRefiner+pqCodes.
func (s *Store) PQEnabled() bool {
	if s == nil {
		return false
	}
	return s.pqRefiner != nil && len(s.pqCodes) > 0
}

func (s *Store) prometheusLabel() string {
	if s == nil {
		return "unknown"
	}
	if strings.TrimSpace(s.metaPath) != "" {
		return s.metaPath
	}
	return fmt.Sprintf("in-memory-%p", s)
}

func (s *Store) reportAdaptiveEpsilonMetrics(stats *index.AdaptiveEpsilonStats) {
	label := s.prometheusLabel()
	if stats == nil {
		warpAdaptiveEpsilonHotRanges.WithLabelValues(label).Set(0)
		warpAdaptiveEpsilonColdRanges.WithLabelValues(label).Set(0)
		warpAdaptiveEpsilonTotalRanges.WithLabelValues(label).Set(0)
		warpAdaptiveEpsilonAvgHotHits.WithLabelValues(label).Set(0)
		warpAdaptiveEpsilonAvgColdHits.WithLabelValues(label).Set(0)
		warpAdaptiveEpsilonLastUpdate.WithLabelValues(label).Set(0)
		return
	}
	warpAdaptiveEpsilonHotRanges.WithLabelValues(label).Set(float64(stats.HotRanges))
	warpAdaptiveEpsilonColdRanges.WithLabelValues(label).Set(float64(stats.ColdRanges))
	warpAdaptiveEpsilonTotalRanges.WithLabelValues(label).Set(float64(stats.TotalRanges))
	warpAdaptiveEpsilonAvgHotHits.WithLabelValues(label).Set(float64(stats.AvgHotHits))
	warpAdaptiveEpsilonAvgColdHits.WithLabelValues(label).Set(float64(stats.AvgColdHits))
	if stats.LastUpdate.IsZero() {
		warpAdaptiveEpsilonLastUpdate.WithLabelValues(label).Set(0)
	} else {
		warpAdaptiveEpsilonLastUpdate.WithLabelValues(label).Set(float64(stats.LastUpdate.Unix()))
	}
}

func (s *Store) reportPQCacheMetrics(stats *OnlinePQStats) {
	label := s.prometheusLabel()
	if stats == nil {
		warpPQCacheSize.WithLabelValues(label).Set(0)
		warpPQCacheCapacity.WithLabelValues(label).Set(0)
		warpPQCacheHitRate.WithLabelValues(label).Set(0)
		warpPQCacheHits.WithLabelValues(label).Set(0)
		warpPQCacheMisses.WithLabelValues(label).Set(0)
		warpPQCacheEvictions.WithLabelValues(label).Set(0)
		return
	}
	warpPQCacheSize.WithLabelValues(label).Set(float64(stats.CacheSize))
	warpPQCacheCapacity.WithLabelValues(label).Set(float64(stats.CacheCapacity))
	warpPQCacheHitRate.WithLabelValues(label).Set(stats.CacheHitRate)
	warpPQCacheHits.WithLabelValues(label).Set(float64(stats.CacheHits))
	warpPQCacheMisses.WithLabelValues(label).Set(float64(stats.CacheMisses))
	warpPQCacheEvictions.WithLabelValues(label).Set(float64(stats.CacheEvictions))
}

// RefinementMode exposes the current refinement strategy in a coarse string
// form so older tests and telemetry hooks keep working during the Phase 5
// roll-out. Returned values match historical behaviour: "three_stage",
// "hybrid", "pq", or "ycbcr".
func (s *Store) RefinementMode() string {
	if s == nil {
		return ""
	}
	switch {
	case s.threeStageRefiner != nil:
		return "three_stage"
	case s.HasRawVectors():
		return "exact"
	case s.hybridRefiner != nil && s.pqRefiner != nil:
		return "hybrid"
	case s.pqRefiner != nil:
		return "pq"
	default:
		return "ycbcr"
	}
}

// PQStats returns lightweight statistics about the active PQ configuration.
// The values are derived directly from the in-memory refiner and therefore do
// not require the original OnlinePQ builder to be present.
func (s *Store) PQStats() OnlinePQStats {
	if s == nil {
		return OnlinePQStats{}
	}
	if s.pqRefiner == nil {
		s.reportPQCacheMetrics(nil)
		return OnlinePQStats{}
	}
	stats := OnlinePQStats{
		Dims:        s.pqRefiner.dims,
		M:           s.pqRefiner.m,
		K:           s.pqRefiner.k,
		UseRotation: s.pqRefiner.useRotation,
	}
	// CodebookUpdates acts as a proxy for populated codebooks so callers can
	// distinguish between empty snapshots and fully-initialised PQ state.
	var populated int64
	for i := range s.pqRefiner.codebooks {
		if len(s.pqRefiner.codebooks[i]) > 0 {
			populated++
		}
	}
	stats.CodebookUpdates = populated
	stats.UpdatesTotal = populated
	if cacheStats := s.pqRefiner.cacheStats(); cacheStats != nil {
		stats.CacheEnabled = true
		stats.CacheCapacity = cacheStats.Capacity
		stats.CacheSize = cacheStats.Size
		stats.CacheHitRate = cacheStats.HitRate
		stats.CacheHits = cacheStats.Hits
		stats.CacheMisses = cacheStats.Misses
		stats.CacheEvictions = cacheStats.Evictions
	} else {
		stats.CacheEnabled = false
		s.reportPQCacheMetrics(nil)
		return stats
	}
	s.reportPQCacheMetrics(&stats)
	return stats
}

// YIndexStats returns the latest statistics for the active Y-index. When the
// modular index is available we rely on its Stats() implementation so learned,
// quantised, and linear backends expose their internal metrics. Otherwise we
// synthesise a minimal linear snapshot so callers still receive mode details.
func (s *Store) YIndexStats() index.IndexStats {
	if s == nil {
		return index.IndexStats{Mode: "linear"}
	}
	if s.yIndexModule != nil {
		stats := s.yIndexModule.Stats()
		if stats.MaxError == 0 {
			stats.MaxError = s.yIndexMaxErr
		}
		if stats.SearchWindow == 0 {
			stats.SearchWindow = s.yIndexWindow
		}
		if stats.AdaptiveStats != nil {
			s.reportAdaptiveEpsilonMetrics(stats.AdaptiveStats)
		} else {
			s.reportAdaptiveEpsilonMetrics(nil)
		}
		s.warnClusterSkew(stats)
		return stats
	}
	// Legacy fallback for the inline linear index
	stats := index.IndexStats{
		Mode:       "linear",
		NumVectors: len(s.sortedY),
		MaxError:   s.yIndexMaxErr,
	}
	s.reportAdaptiveEpsilonMetrics(nil)
	s.warnClusterSkew(stats)
	return stats
}

// Stats assembles high-level telemetry about the store so dashboards and
// health checks can inspect the current configuration without probing
// internal fields. Most counters are derived opportunistically; fields we do
// not yet track remain zero-valued so callers can detect unsupported metrics.
func (s *Store) Stats() core.StoreStats {
	if s == nil {
		return core.StoreStats{}
	}
	yStats := s.YIndexStats()
	pqStats := s.PQStats()
	stats := core.StoreStats{
		TotalVectors:   int64(len(s.indexY)),
		YIndexBackend:  yStats.Mode,
		YIndexMaxError: yStats.MaxError,
		YIndexWindow:   yStats.SearchWindow,
		RefinerMode:    s.RefinementMode(),
		EnergyMode:     s.currentEnergyProfile().String(),
		Tau:            float64(s.lastTau),
		DistanceMetric: "l2",
	}
	if stats.YIndexBackend == "" {
		stats.YIndexBackend = s.yIndexMode
		if stats.YIndexBackend == "" {
			stats.YIndexBackend = "linear"
		}
	}
	if stats.YIndexMaxError == 0 {
		stats.YIndexMaxError = s.yIndexMaxErr
	}
	if stats.YIndexWindow == 0 {
		stats.YIndexWindow = s.yIndexWindow
	}
	if s.memvidUsed {
		stats.StorageBackend = "memvid"
	} else {
		stats.StorageBackend = "memory"
	}
	if s.cbcrCache != nil {
		stats.CachePolicy = "lru"
	} else if pqStats.CacheEnabled {
		stats.CachePolicy = "pq-cache"
	}
	if s.pqRefiner != nil {
		stats.QuantizerBackend = "pq"
		if s.pqRefiner.m > 0 {
			ratio := float64(s.pqRefiner.dims*4) / float64(s.pqRefiner.m)
			if ratio > 0 {
				stats.CompressionRatio = ratio
			}
		}
	} else if len(s.avqCodes) > 0 {
		stats.QuantizerBackend = "avq"
	}
	return stats
}

func (s *Store) shouldUseGPU() (bool, string) {
	if s == nil {
		return false, "store_nil"
	}
	available := s.gpuEnabled && s.memvidUsed && s.memvid != nil
	if !available {
		return false, "gpu_unavailable"
	}
	profile := s.currentEnergyProfile()
	signals := s.currentSignals()
	allowed, reason := profile.ShouldUseGPUWithSignals(available, signals, s.signalsTTL)
	if !allowed && reason == "" {
		reason = "profile_disabled"
	}
	if !allowed {
		return allowed, reason
	}
	limit := 0
	if s.cfg != nil {
		limit = s.cfg.GPUMaxInFlight
	}
	if s.gpuScratchMaxConcurrent > 0 && (limit == 0 || s.gpuScratchMaxConcurrent < limit) {
		limit = s.gpuScratchMaxConcurrent
	}
	if limit > 0 {
		if inflight := atomic.LoadInt64(&s.gpuInFlight); inflight >= int64(limit) {
			if s.gpuScratchMaxConcurrent > 0 && inflight >= int64(s.gpuScratchMaxConcurrent) {
				return false, "gpu_scratch_limit"
			}
			return false, "gpu_inflight_limit"
		}
	}
	if !s.gpuScratchHasCapacity() {
		return false, "gpu_scratch_limit"
	}
	return true, reason
}

func (s *Store) initGPUScratchPool() {
	if s == nil || s.cfg == nil {
		s.gpuScratch = nil
		s.gpuScratchPerOpBytes = 0
		s.gpuScratchMaxConcurrent = 0
		return
	}
	capMB := s.cfg.GPUScratchMB
	if capMB <= 0 {
		s.gpuScratch = nil
		s.gpuScratchPerOpBytes = 0
		s.gpuScratchMaxConcurrent = 0
		return
	}
	capBytes := int64(capMB) * 1024 * 1024
	s.gpuScratch = newGPUScratchPool("warpstore", capBytes)

	perOpMB := s.cfg.GPUScratchPerOpMB
	if perOpMB <= 0 {
		denom := maxInt(s.cfg.GPUMaxInFlight, 1)
		perOpMB = capMB / denom
		if perOpMB < 64 && capMB >= 64 {
			perOpMB = 64
		}
		if perOpMB <= 0 {
			perOpMB = capMB
		}
	}
	if perOpMB > capMB {
		perOpMB = capMB
	}
	if perOpMB <= 0 {
		perOpMB = capMB
	}
	s.gpuScratchPerOpBytes = int64(perOpMB) * 1024 * 1024
	if perOpMB > 0 {
		concurrency := capMB / perOpMB
		if concurrency < 1 {
			concurrency = 1
		}
		s.gpuScratchMaxConcurrent = concurrency
	} else {
		s.gpuScratchMaxConcurrent = 0
	}
}

func (s *Store) acquireGPUScratch(label string) (*gpuScratchLease, bool) {
	if s == nil || s.gpuScratch == nil {
		return nil, true
	}
	bytes := s.gpuScratchPerOpBytes
	if bytes <= 0 {
		bytes = s.gpuScratch.capacity
	}
	lease, ok := s.gpuScratch.tryAcquire(bytes, label)
	if !ok {
		return nil, false
	}
	return lease, true
}

func (s *Store) gpuScratchHasCapacity() bool {
	if s == nil || s.gpuScratch == nil {
		return true
	}
	bytes := s.gpuScratchPerOpBytes
	if bytes <= 0 {
		bytes = s.gpuScratch.capacity
	}
	return s.gpuScratch.hasCapacity(bytes)
}

func (s *Store) warnClusterSkew(stats index.IndexStats) {
	if s == nil {
		return
	}
	metrics.WarpIVFClusterMaxPct.Set(stats.MaxClusterPct)
	const maxHeavyMetricSlots = 5
	limit := s.clusterAlertTop
	if limit <= 0 || limit > maxHeavyMetricSlots {
		limit = maxHeavyMetricSlots
	}
	for i := 0; i < maxHeavyMetricSlots; i++ {
		label := strconv.Itoa(i + 1)
		if i < len(stats.HeavyClusters) && i < limit {
			metrics.WarpIVFClusterHeavy.WithLabelValues(label).Set(stats.HeavyClusters[i].Fraction)
		} else {
			metrics.WarpIVFClusterHeavy.WithLabelValues(label).Set(0)
		}
	}
	if stats.Mode != "quantised" {
		return
	}
	threshold := s.clusterAlertPct
	if threshold <= 0 {
		threshold = 0.05
	}
	if stats.MaxClusterPct >= threshold && !s.clusterSkewWarned {
		logging.Logger.Sugar().Warnw(
			"warpstore IVF cluster skew detected",
			"max_fraction", stats.MaxClusterPct,
			"threshold", threshold,
			"clusters", stats.HeavyClusters,
		)
		s.clusterSkewWarned = true
	}
}

type memvidAPI interface {
	Build() error
	Load() error
	Loaded() bool
	Segment(idx int) string
	Segments(ids []int) []string
}

var newMemvidStore = func(dir, videoPath string) memvidAPI {
	return memvid.NewStore(dir, videoPath)
}

// CandidateBound captures residual-aware bounds for a candidate block. Lower
// reflects the Y-only distance used for initial screening; ResidualBudget is
// the maximum additional distance introduced by omitted components; Upper is a
// safe distance upper bound (Lower + ResidualBudget).
type CandidateBound struct {
	LeafID         int
	Lower          float32
	ResidualBudget float32
	Upper          float32
}

// diskStore mirrors Store with exported fields for gob encoding.
type pqDiskState struct {
	Enabled     bool
	Dims        int
	M           int
	K           int
	SubDims     int
	UseRotation bool
	Codebooks   [][][]float32
	Rotation    [][]float32
	Codes       [][]uint8
}

type diskStore struct {
	Mean              []float64
	U1                []float64
	U2                []float64
	U3                []float64
	IndexY            []float32
	ResidualNorms     []float32
	Cbcr              [][2]float32
	CbcrQuant         []byte
	CbScale           float32
	CrScale           float32
	FrameWidth        int
	FrameHeight       int
	Count             int
	Video             string
	Segments          string
	VideoHash         string
	UseMemvid         bool
	RefineThreshold   float32
	CandidateInflate  int
	TauAdaptive       bool
	TauFloor          float32
	TauScale          float32
	LastTau           float32
	YIndexMode        string
	YIndexNList       int
	YIndexNProbe      int
	YIndexMaxErr      int
	YIndexWindow      int
	YIndexAdaptive    bool
	YIndexAdaptiveSet bool
	IndexSnapshot     string
	IndexHash         string
	SegmentHash       string
	ResidualCodec     string
	DocMetadata       []string // Human-readable source names
	RawVectorsPath    string
	RawVectorsHash    string
	RawVectorCount    int
	RawVectorDims     int
	PQ                pqDiskState
}

// BuildOptions configures how a warpstore is created.
type BuildOptions struct {
	MetaPath         string
	VideoPath        string
	SegmentDir       string
	IndexPath        string
	EnableMemvid     bool
	WarmCache        bool
	EnableIVF        bool     // Enable IVF index for >10k vectors (100× speedup)
	DocMetadata      []string // Human-readable source names for each document
	EnablePQ         bool
	PQSub            int
	PQCentroids      int
	PQUseRotate      bool
	EnableRawVectors bool
	RawVectorsPath   string
	// NumWorkers specifies the number of parallel workers for build operations.
	// If 0 or negative, defaults to runtime.NumCPU() * 3 / 4 (75% of cores for thermal safety).
	// Set to 1 for single-threaded build (useful for debugging).
	NumWorkers int
}

// DefaultBuildOptions derives default paths and behaviour from the user-supplied
// path. The metadata is written to the provided path while memvid artefacts are
// stored next to it using deterministic suffixes.
func DefaultBuildOptions(path string) BuildOptions {
	base := path
	if base == "" {
		base = filepath.Join(os.TempDir(), "warpstore")
	}
	clean := base
	if ext := filepath.Ext(base); ext != "" {
		clean = strings.TrimSuffix(base, ext)
	}
	meta := path
	if meta == "" {
		meta = clean + ".warp.gob"
	}
	video := clean + ".warp.mp4"
	segments := clean + "_warp_segments"
	indexPath := clean + ".warp.y.bin"
	rawPath := clean + ".warp.raw"
	storeCfg := LoadConfig()
	enablePQ := storeCfg.PQEnabled
	if !viper.IsSet("WARP_PQ_ENABLED") && strings.ToLower(strings.TrimSpace(viper.GetString("WARP_REFINER_MODE"))) == "pq" {
		enablePQ = true
	}
	if !enablePQ && strings.EqualFold(storeCfg.QuantizeMode, "pq") {
		enablePQ = true
	}
	pqSub := storeCfg.PQSubspaces
	if pqSub <= 0 {
		pqSub = 16
	}
	pqCentroids := storeCfg.PQCentroids
	if pqCentroids <= 0 {
		pqCentroids = 256
	}
	return BuildOptions{
		MetaPath:         meta,
		VideoPath:        video,
		SegmentDir:       segments,
		IndexPath:        indexPath,
		EnableMemvid:     envBoolDefault("WARP_MP4_ENABLED", true),
		WarmCache:        false,
		EnableIVF:        envBoolDefault("WARP_IVF_ENABLED", true),
		EnablePQ:         enablePQ,
		PQSub:            pqSub,
		PQCentroids:      pqCentroids,
		PQUseRotate:      storeCfg.PQUseRotation,
		EnableRawVectors: envBoolDefault("WARP_RAW_VECTORS_ENABLED", false),
		RawVectorsPath:   rawPath,
		NumWorkers:       parseEnvInt("WARP_BUILD_WORKERS", 0), // 0 = auto-detect
	}
}

type yIndexConfig struct {
	Mode     string
	NList    int
	NProbe   int
	MaxErr   int
	Window   int
	Adaptive bool
}

const (
	defaultYIndexMaxError = 1024
	defaultYIndexWindow   = 2048
)

// selectYIndexConfig computes IVF parameters using centralized config logic (OPT-07).
// Replaced inline calculation with ComputeIVFParams for consistency.
func selectYIndexConfig(size int, cfg *Config) yIndexConfig {
	mode := ""
	maxErr := defaultYIndexMaxError
	window := defaultYIndexWindow
	adaptive := true

	if cfg != nil {
		mode = strings.ToLower(strings.TrimSpace(cfg.YIndexMode))
		if cfg.YIndexMaxErr > 0 {
			maxErr = cfg.YIndexMaxErr
		}
		if cfg.YIndexWindow > 0 {
			window = cfg.YIndexWindow
		}
		adaptive = cfg.YIndexAdaptiveEpsilon
	}

	result := yIndexConfig{
		Mode:     "linear",
		MaxErr:   maxErr,
		Window:   window,
		Adaptive: adaptive,
	}

	switch mode {
	case "learned", "radix", "radixspline", "pgm":
		result.Mode = "learned"
	case "quantised", "pq", "ivfpq":
		if size > 1 {
			params := ComputeIVFParams(size, cfg)
			result.Mode = "quantised"
			result.NList = params.NList
			result.NProbe = params.NProbe
		}
	case "", "auto":
		if size > 1 {
			params := ComputeIVFParams(size, cfg)
			result.Mode = "quantised"
			result.NList = params.NList
			result.NProbe = params.NProbe
		}
	default:
		// Unknown mode → keep linear defaults but retain tuning knobs.
	}

	return result
}

func parseEnvInt(key string, def int) int {
	v := strings.TrimSpace(viper.GetString(key))
	if v == "" {
		return def
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return n
	}
	return def
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func parseEnvFloat32(key string, def float32) float32 {
	v := strings.TrimSpace(viper.GetString(key))
	if v == "" {
		return def
	}
	if f, err := strconv.ParseFloat(v, 32); err == nil {
		return float32(f)
	}
	return def
}

func parseEnvDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(viper.GetString(key))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return def
}

func envBoolDefault(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(viper.GetString(key)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on", "enable", "enabled":
		return true
	case "0", "false", "no", "off", "disable", "disabled":
		return false
	default:
		return def
	}
}

func clampTauAlpha(val float32) float32 {
	if val <= 0 || val > 1 {
		return 0.3
	}
	return val
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func refinerModeFromEnv() string {
	mode := strings.TrimSpace(strings.ToLower(viper.GetString("WARP_REFINER_MODE")))
	if mode != "" {
		return mode
	}
	if envBoolDefault("WARP_PQ_ENABLED", false) {
		return "pq"
	}
	return "ycbr"
}

// Build creates a new warpstore using the default options derived from path.
func Build(path string, embeds [][]float32) (*Store, error) {
	return BuildWithOptions(DefaultBuildOptions(path), embeds)
}

// BuildWithOptions allows callers to customise where metadata and residuals are
// stored as well as whether the memvid pipeline should be exercised.
func BuildWithOptions(opts BuildOptions, embeds [][]float32) (*Store, error) {
	if len(embeds) == 0 {
		return nil, errors.New("warpstore: no embeddings provided")
	}

	// Phase 3: Use modular PCA compressor
	compressor := compress.NewPCACompressor(3, opts.NumWorkers)
	compressed, err := compressor.Compress(embeds)
	if err != nil {
		return nil, fmt.Errorf("warpstore: compression failed: %w", err)
	}

	// Extract components
	mean := compressed.Mean
	u1 := compressed.U1
	u2 := compressed.U2
	u3 := compressed.U3
	indexY := compressed.IndexY
	residuals := compressed.Residuals
	pairs := compressed.Pairs // Cb/Cr pairs

	// Calculate numWorkers for PQ encoding later
	numWorkers := opts.NumWorkers
	if numWorkers <= 0 {
		numWorkers = (runtime.NumCPU() * 3) / 4
		if numWorkers < 1 {
			numWorkers = 1
		}
	}

	storeCfg := LoadConfig()
	if !opts.EnablePQ {
		autoQuantize := !strings.EqualFold(storeCfg.QuantizeMode, "none")
		threshold := storeCfg.PQAutoThreshold
		if threshold <= 0 {
			threshold = 100000
		}
		if autoQuantize && len(embeds) >= threshold {
			opts.EnablePQ = true
			if opts.PQSub <= 0 {
				opts.PQSub = storeCfg.PQSubspaces
			}
			if opts.PQCentroids <= 0 {
				opts.PQCentroids = storeCfg.PQCentroids
			}
			logging.Logger.Sugar().Infow("warpstore: auto-enabling PQ",
				"vectors", len(embeds),
				"threshold", threshold,
				"mode", firstNonEmpty(storeCfg.QuantizeMode, "auto"),
				"subspaces", opts.PQSub,
				"centroids", opts.PQCentroids)
		}
	}

	var (
		pqCodes    [][]uint8
		pqSnapshot PQSnapshot
		pqRef      *pqRefiner
	)

	var (
		avqCodes [][]uint8
		avqMean  []float32
		avqScale []float32
	)

	var (
		rawVectorsMap  *mappedRawVectors
		rawVectorsHash string
		rawVectorDims  int
		rawVectorCount int
		rawVectorsPath string
	)

	if opts.EnablePQ {
		dims := len(embeds[0])
		m := opts.PQSub
		if m <= 0 {
			m = 16
		}
		k := opts.PQCentroids
		if k <= 0 {
			k = 256
		}
		pq, err := NewOnlinePQ(dims, m, k, opts.PQUseRotate)
		if err != nil {
			return nil, err
		}
		if opts.PQUseRotate {
			rotation, rotErr := TrainOPQRotation(embeds, defaultRotationBufferLimit)
			if rotErr != nil {
				logging.Logger.Sugar().Warnw("warpstore: OPQ rotation training failed", "error", rotErr)
			} else if err := pq.SetRotation(rotation); err != nil {
				logging.Logger.Sugar().Warnw("warpstore: applying OPQ rotation failed", "error", err)
			}
		}
		for _, vec := range embeds {
			if err := pq.Update(vec); err != nil {
				return nil, err
			}
		}
		pqCodes = make([][]uint8, len(embeds))

		// Parallel PQ encoding
		var pqWg sync.WaitGroup
		var pqMu sync.Mutex
		var pqEncodeErr error
		pqChunkSize := (len(embeds) + numWorkers - 1) / numWorkers

		for w := 0; w < numWorkers; w++ {
			start := w * pqChunkSize
			end := start + pqChunkSize
			if end > len(embeds) {
				end = len(embeds)
			}
			if start >= len(embeds) {
				break
			}

			pqWg.Add(1)
			go func(start, end int) {
				defer pqWg.Done()
				for i := start; i < end; i++ {
					codes, err := pq.Encode(embeds[i])
					if err != nil {
						pqMu.Lock()
						if pqEncodeErr == nil {
							pqEncodeErr = err
						}
						pqMu.Unlock()
						return
					}
					pqCodes[i] = append([]uint8(nil), codes...)
				}
			}(start, end)
		}
		pqWg.Wait()

		if pqEncodeErr != nil {
			return nil, pqEncodeErr
		}
		pqSnapshot = pq.Snapshot()
		cacheCapacity := 0
		if storeCfg != nil {
			cacheCapacity = storeCfg.PQCacheCapacity
		}
		if ref, err := newPQRefinerFromSnapshot(pqSnapshot, cacheCapacity); err == nil {
			pqRef = ref
		} else {
			return nil, err
		}

		// Phase 5: Generate AVQ codes for three-stage refinement
		// AVQ uses same dimensionality as original vectors (unlike PQ which compresses)
		// 256 levels = 8-bit quantization per dimension
		avq, err := NewAVQ(dims, 256)
		if err != nil {
			return nil, fmt.Errorf("warpstore: failed to create AVQ: %w", err)
		}

		// Train AVQ on all embeddings
		for _, vec := range embeds {
			if err := avq.Update(vec); err != nil {
				return nil, fmt.Errorf("warpstore: AVQ update failed: %w", err)
			}
		}

		// Encode all vectors with AVQ
		avqCodes = make([][]uint8, len(embeds))
		for i, vec := range embeds {
			codes, err := avq.Encode(vec)
			if err != nil {
				return nil, fmt.Errorf("warpstore: AVQ encode failed for vector %d: %w", i, err)
			}
			avqCodes[i] = codes
		}

		// Extract AVQ statistics for refinement
		avqMean = avq.Mean()
		avqScale = avq.Scale()
	}
	quantised, videoMeta := quantiseResiduals(pairs)
	frame := layoutNV12Frame(&videoMeta, quantised)

	indexCfg := selectYIndexConfig(len(indexY), storeCfg)

	if opts.EnableRawVectors {
		rawVectorsPath = opts.RawVectorsPath
		if strings.TrimSpace(rawVectorsPath) == "" {
			base := opts.MetaPath
			if base == "" {
				base = filepath.Join(os.TempDir(), "warpstore")
			}
			clean := base
			if ext := filepath.Ext(base); ext != "" {
				clean = strings.TrimSuffix(base, ext)
			}
			rawVectorsPath = clean + ".warp.raw"
		}
		count, dims, hash, err := writeRawVectors(rawVectorsPath, embeds)
		if err != nil {
			return nil, fmt.Errorf("warpstore: persist raw vectors failed: %w", err)
		}
		mapped, err := openMappedRawVectors(rawVectorsPath, count, dims)
		if err != nil {
			return nil, fmt.Errorf("warpstore: map raw vectors failed: %w", err)
		}
		rawVectorsMap = mapped
		rawVectorCount = count
		rawVectorDims = dims
		rawVectorsHash = hash
	}
	ids := make([]int, len(embeds))
	for i := range ids {
		ids[i] = i
	}
	store := &Store{
		metaPath:        opts.MetaPath,
		videoPath:       opts.VideoPath,
		segmentDir:      opts.SegmentDir,
		indexPath:       opts.IndexPath,
		mean:            mean,
		u1:              u1,
		u2:              u2,
		u3:              u3,
		indexY:          indexY,
		residuals:       residuals,
		pqRefiner:       pqRef,
		pqCodes:         pqCodes,
		rawVectors:      rawVectorsMap,
		rawVectorsPath:  rawVectorsPath,
		rawVectorsHash:  rawVectorsHash,
		rawVectorDims:   rawVectorDims,
		rawVectorCount:  rawVectorCount,
		avqCodes:        avqCodes, // Phase 5: AVQ codes
		avqMean:         avqMean,  // Phase 5: AVQ mean
		avqScale:        avqScale, // Phase 5: AVQ scale
		refineThreshold: 0.35,
		tree:            contexttree.BuildTree(ids, indexY),
		cbcrQuant:       quantised,
		residualMeta:    videoMeta,
		residualCodec:   residualEncoderHint,
		yIndexMode:      indexCfg.Mode,
		yIndexNList:     indexCfg.NList,
		yIndexNProbe:    indexCfg.NProbe,
		docMetadata:     opts.DocMetadata,
		yIndexAdaptive:  indexCfg.Adaptive,
	}

	// OPT-06: Apply centralized configuration (Phase 1.3)
	store.cfg = storeCfg

	// Phase 1.1: Initialize duplicate detector for LSH-based deduplication
	dims := len(embeds[0])
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		return nil, fmt.Errorf("warpstore: duplicate detector init failed: %w", err)
	}
	store.duplicateDetector = detector
	duplicateCount := store.duplicateDetector.BatchAdd(embeds)
	if duplicateCount > 0 {
		warpDuplicateCandidateTotal.Add(float64(duplicateCount))
		logging.Logger.Sugar().Infow("warpstore: duplicate vectors detected during build",
			"total_vectors", len(embeds),
			"duplicates", duplicateCount,
			"unique_ratio", float64(len(embeds)-duplicateCount)/float64(len(embeds)))
	}

	store.candidateInflate = storeCfg.CandidateMultiplier
	store.tauFloor = float32(storeCfg.TauFloor)
	store.tauScale = float32(storeCfg.TauScale)
	store.lastTau = 0.35
	store.tauAlpha = clampTauAlpha(float32(storeCfg.TauAlpha))
	store.tauAdaptive = storeCfg.TauAdaptive
	gpuEnabled := envBoolDefault("CUDA_ENABLED", opts.EnableMemvid) || envBoolDefault("VULKAN_ENABLED", false)
	if accel := strings.ToLower(strings.TrimSpace(viper.GetString("MEMVID_HWACCEL"))); accel == "vulkan" || accel == "cuda" {
		gpuEnabled = true
	}
	store.gpuEnabled = gpuEnabled
	store.nvjpegFused = storeCfg.EnableNVJPEGFused
	store.SetEnergyProfile(storeCfg.Energy)
	store.clusterAlertPct = storeCfg.IVFClusterAlertPct
	if store.clusterAlertPct <= 0 {
		store.clusterAlertPct = 0.05
	}
	store.clusterAlertTop = storeCfg.IVFClusterAlertTop
	if store.clusterAlertTop <= 0 {
		store.clusterAlertTop = 3
	}
	store.signalsTTL = storeCfg.GPUSignalTTL
	if store.signalsTTL <= 0 {
		store.signalsTTL = 5 * time.Second
	}
	store.initGPUScratchPool()
	store.rebuildSortedIndex()
	store.initYIndex(indexCfg)
	if err := store.initGraphFrontend(pairs); err != nil {
		logging.Logger.Sugar().Warnw("warpstore: graph front-end init failed", "error", err)
	}
	if pqRef != nil {
		store.pqRefiner = pqRef
		store.pqCodes = pqCodes
	}

	// Phase 3: Initialize query modules
	store.compressor = compressor
	store.queryPlanner = query.NewPlanner(
		store.ivfIndex != nil,         // useIVF
		store.cfg.CandidateMultiplier, // candidateMultiplier
		store.cfg.RefinerMode,         // refineMode
	)
	store.queryRefiner = query.NewRefiner(store.cfg.RefinerMode)
	store.hybridRefiner = query.NewHybridRefiner() // Phase 4: Initialize hybrid refiner
	store.strategies = newRefinementStrategies(store)

	// Phase 5: Initialize three-stage refiner if AVQ data is available
	if len(store.avqCodes) > 0 && len(store.avqMean) > 0 && len(store.avqScale) > 0 {
		if err := store.initThreeStageRefiner(); err != nil {
			return nil, fmt.Errorf("warpstore: failed to initialize three-stage refiner: %w", err)
		}
	}

	store.adaptiveThresh = query.NewAdaptiveThreshold(
		store.tauFloor,
		store.tauScale,
		store.tauAlpha,
	)
	store.adaptiveThresh.SetMode(store.currentEnergyModeValue())

	// IVF: Train on compressed (Y, Cb, Cr) space for datasets >=10k (100× query speedup)
	// Note: We train on compressed space since we don't store original embeddings.
	// This trades off some recall for massive compression + speed.
	// OPT-07: Use centralized IVF parameter computation (Phase 1.4)
	if opts.EnableIVF && ShouldUseIVF(len(embeds)) {
		logging.Logger.Sugar().Infof("Training IVF index on %d compressed vectors (Y,Cb,Cr)...", len(embeds))
		params := ComputeIVFParams(len(embeds), storeCfg)
		nLists := params.NList
		nProbe := params.NProbe

		// Build training vectors in compressed space (Y, Cb, Cr)
		compressedDim := 3
		if len(u2) == 0 {
			compressedDim = 1 // Y only
		} else if len(u3) == 0 {
			compressedDim = 2 // Y + Cb
		}

		compressedVecs := make([][]float32, len(embeds))
		for i := range embeds {
			compressedVecs[i] = make([]float32, compressedDim)
			compressedVecs[i][0] = indexY[i] // Y
			if compressedDim > 1 {
				compressedVecs[i][1] = pairs[i][0] // Cb
			}
			if compressedDim > 2 {
				compressedVecs[i][2] = pairs[i][1] // Cr
			}
		}

		store.ivfIndex = ivf.NewIVF(compressedDim, nLists, nProbe)

		// Train on sample for speed (k-means converges quickly)
		trainSize := len(compressedVecs)
		if trainSize > 100000 {
			trainSize = 100000
		}
		if err := store.ivfIndex.Train(compressedVecs[:trainSize], 10); err != nil {
			logging.Logger.Sugar().Warnf("IVF training failed, falling back to linear: %v", err)
			store.ivfIndex = nil
		} else {
			// Add all vectors to index
			for i, vec := range compressedVecs {
				if err := store.ivfIndex.Add(i, vec); err != nil {
					logging.Logger.Sugar().Warnf("IVF add failed at %d: %v", i, err)
				}
			}
			stats := store.ivfIndex.Stats()
			logging.Logger.Sugar().Infof("IVF ready: dim=%d, nLists=%d, nProbe=%d, avgListSize=%d",
				compressedDim, nLists, nProbe, stats["avgListSize"])
		}
	} // Optional: attach a Redis-backed cache for summaries/leaves
	store.attachContextCacheFromEnv()
	if !opts.EnableMemvid || opts.VideoPath == "" {
		store.cbcrLocal = pairs
		if opts.WarmCache {
			cacheCap := storeCfg.CbCrCacheSize
			if cacheCap <= 0 {
				cacheCap = 10000
			}
			store.cbcrCache = cache.NewCbCrCache(cacheCap)
			if len(pairs) > 0 {
				cacheMap := make(map[int][2]float32, len(pairs))
				for i, pair := range pairs {
					cacheMap[i] = pair
				}
				store.cbcrCache.PutBatch(cacheMap)
			}
		}
		store.rebuildStreamingPCAFromVectors(embeds)
		store.startPCAMonitor()
		return store, nil
	}
	videoHash, err := persistResidualVideo(opts.VideoPath, frame, videoMeta)
	if err != nil {
		store.cbcrLocal = pairs
		store.memvidError = err
		logging.Logger.Sugar().Warnf("warpstore residual encode disabled: %v", err)
		return store, nil
	}
	store.videoHash = videoHash
	if opts.WarmCache {
		cacheCap := storeCfg.CbCrCacheSize
		if cacheCap <= 0 {
			cacheCap = 10000
		}
		store.cbcrCache = cache.NewCbCrCache(cacheCap)
		if len(pairs) > 0 {
			cacheMap := make(map[int][2]float32, len(pairs))
			for i, pair := range pairs {
				cacheMap[i] = pair
			}
			store.cbcrCache.PutBatch(cacheMap)
		}
	}
	store.rebuildStreamingPCAFromVectors(embeds)
	store.startPCAMonitor()
	store.startEnergySampler()
	return store, nil
}

func (s *Store) getCbCr(id int) ([2]float32, error) {
	if s == nil {
		return [2]float32{}, errors.New("warpstore: nil store")
	}
	if id < 0 || id >= len(s.indexY) {
		return [2]float32{}, fmt.Errorf("warpstore: id %d out of range", id)
	}
	if s.cbcrLocal != nil {
		return s.cbcrLocal[id], nil
	}
	s.cacheMu.RLock()
	if s.cbcrCache != nil {
		if pair, ok := s.cbcrCache.Get(id); ok {
			s.cacheMu.RUnlock()
			return pair, nil
		}
	}
	s.cacheMu.RUnlock()
	if s.memvid == nil || !s.memvidUsed {
		return [2]float32{}, errors.New("warpstore: residuals unavailable")
	}
	seg := s.memvid.Segment(id)
	if len(seg) == 0 {
		return [2]float32{}, fmt.Errorf("warpstore: empty residual for id %d", id)
	}
	pair, err := decodeResidual([]byte(seg))
	if err != nil {
		return [2]float32{}, err
	}
	s.cacheMu.Lock()
	if s.cbcrCache == nil {
		cap := 10000
		if s.cfg != nil && s.cfg.CbCrCacheSize > 0 {
			cap = s.cfg.CbCrCacheSize
		}
		s.cbcrCache = cache.NewCbCrCache(cap)
	}
	s.cbcrCache.Put(id, pair)
	s.cacheMu.Unlock()
	return pair, nil
}

func (s *Store) cbcrForIDs(ids []int) (map[int][2]float32, error) {
	return s.decodeResidualsWithFetcher(context.Background(), "cpu", ids, nil)
}

func (s *Store) decodeResidualsWithFetcher(ctx context.Context, mode string, ids []int, fetcher func([]int) ([]string, error)) (map[int][2]float32, error) {
	result := make(map[int][2]float32, len(ids))
	start := time.Now()
	defer func() {
		if metrics.WarpDecodeDuration != nil {
			metrics.WarpDecodeDuration.WithLabelValues(mode).Observe(time.Since(start).Seconds())
		}
	}()

	if s == nil || len(ids) == 0 {
		return result, nil
	}

	unique := make([]int, 0, len(ids))
	seen := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return result, nil
	}

	if s.cbcrLocal != nil {
		for _, id := range unique {
			result[id] = s.cbcrLocal[id]
		}
		return result, nil
	}

	s.cacheMu.RLock()
	missing := make([]int, 0, len(unique))
	if s.cbcrCache != nil {
		for _, id := range unique {
			if pair, ok := s.cbcrCache.Get(id); ok {
				result[id] = pair
			} else {
				missing = append(missing, id)
			}
		}
	} else {
		missing = append(missing, unique...)
	}
	hadCache := s.cbcrCache != nil
	s.cacheMu.RUnlock()

	if len(missing) == 0 {
		return result, nil
	}

	if !s.memvidUsed || s.memvid == nil {
		return result, errors.New("warpstore: residuals unavailable")
	}

	fetch := fetcher
	if fetch == nil {
		fetch = func(batch []int) ([]string, error) {
			return s.fetchMemvidSegments(batch)
		}
	}

	segments, fetchErr := fetch(missing)
	if fetchErr != nil && len(segments) == 0 {
		return result, fetchErr
	}

	limit := len(missing)
	if len(segments) < limit {
		limit = len(segments)
	}
	decoded := make(map[int][2]float32, limit)
	firstErr := fetchErr
	for i := 0; i < limit; i++ {
		seg := segments[i]
		if len(seg) == 0 {
			if firstErr == nil {
				firstErr = fmt.Errorf("warpstore: empty residual for id %d", missing[i])
			}
			continue
		}
		pair, err := decodeResidual([]byte(seg))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		decoded[missing[i]] = pair
		result[missing[i]] = pair
		if metrics.WarpGPUDecodesTotal != nil && mode != "cpu" {
			metrics.WarpGPUDecodesTotal.WithLabelValues(mode).Inc()
		}
	}
	if len(segments) < len(missing) && firstErr == nil {
		firstErr = fmt.Errorf("warpstore: residual batch truncated (%d/%d)", len(segments), len(missing))
	}

	if len(decoded) > 0 {
		s.cacheMu.Lock()
		if s.cbcrCache == nil && hadCache {
			cap := 10000
			if s.cfg != nil && s.cfg.CbCrCacheSize > 0 {
				cap = s.cfg.CbCrCacheSize
			}
			s.cbcrCache = cache.NewCbCrCache(cap)
		}
		if s.cbcrCache != nil {
			s.cbcrCache.PutBatch(decoded)
		}
		s.cacheMu.Unlock()
	}

	return result, firstErr
}

type fusedCandidate struct {
	id       int
	distance float64
}

// decodeResidualsAndScore reuses the standard residual decode helper but also
// computes squared L2 distances against the provided query components. When no
// residual data is returned the slice is empty so callers can gracefully fall
// back to CPU refinement.
func (s *Store) decodeResidualsAndScore(
	ctx context.Context,
	mode string,
	ids []int,
	fetcher func([]int) ([]string, error),
	yq, cbq, crq float32,
	useCb, useCr bool,
) (map[int][2]float32, []fusedCandidate, error) {
	pairs, fetchErr := s.decodeResidualsWithFetcher(ctx, mode, ids, fetcher)
	// TODO(WARP-17): fold residual fetch + distance scoring into a single pass using pooled workspaces.
	if len(ids) == 0 {
		return pairs, nil, fetchErr
	}

	seen := make(map[int]struct{}, len(ids))
	dedup := make([]int, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		dedup = append(dedup, id)
	}

	if len(dedup) == 0 {
		return pairs, nil, fetchErr
	}

	distances, missing := query.ComputeDistances(query.DistanceConfig{
		QueryY:       yq,
		QueryCb:      cbq,
		QueryCr:      crq,
		CandidateIDs: dedup,
		IndexY:       s.indexY,
		CbCrPairs:    pairs,
		UseCb:        useCb,
		UseCr:        useCr,
	})

	scored := make([]fusedCandidate, 0, len(distances))
	for _, d := range distances {
		scored = append(scored, fusedCandidate{id: d.ID, distance: d.Distance})
	}

	var missingErr error
	if len(missing) > 0 {
		missingErr = fmt.Errorf("warpstore: gpu residual missing for %d candidates (first id %d)", len(missing), missing[0])
	}

	return pairs, scored, errors.Join(fetchErr, missingErr)
}

func (s *Store) fusedQuantisedScore(ids []int, yq, cbq, crq float32, useCb, useCr bool) (map[int][2]float32, []fusedCandidate, error) {
	if s == nil || len(ids) == 0 {
		return nil, nil, nil
	}
	meta := s.residualMeta
	cbScale := meta.CbScale
	crScale := meta.CrScale
	quant := s.cbcrQuant
	useQuant := len(quant) >= len(s.indexY)*2 && meta.Count == len(s.indexY)
	if !useQuant && (s.cbcrLocal == nil || len(s.cbcrLocal) <= 0) {
		return nil, nil, fmt.Errorf("warpstore: quantised residuals unavailable (len=%d expected=%d)", len(quant), len(s.indexY)*2)
	}
	pairs := make(map[int][2]float32, len(ids))
	scored := make([]fusedCandidate, 0, len(ids))
	seen := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		var cb, cr float32
		if useQuant {
			offset := id * 2
			if offset+1 >= len(quant) {
				continue
			}
			if useCb {
				cb = dequantiseComponent(quant[offset], cbScale)
			}
			if useCr {
				cr = dequantiseComponent(quant[offset+1], crScale)
			}
		} else if id < len(s.cbcrLocal) {
			pair := s.cbcrLocal[id]
			if useCb {
				cb = pair[0]
			}
			if useCr {
				cr = pair[1]
			}
		}
		pairs[id] = [2]float32{cb, cr}
		dy := float64(s.indexY[id] - yq)
		d2 := dy * dy
		if useCb {
			dcb := float64(cb - cbq)
			d2 += dcb * dcb
		}
		if useCr {
			dcr := float64(cr - crq)
			d2 += dcr * dcr
		}
		scored = append(scored, fusedCandidate{id: id, distance: d2})
	}
	return pairs, scored, nil
}

func (s *Store) fetchMemvidSegments(ids []int) ([]string, error) {
	segments := s.memvid.Segments(ids)
	if len(segments) == len(ids) {
		return segments, nil
	}
	fallback := make([]string, len(ids))
	for i, id := range ids {
		fallback[i] = s.memvid.Segment(id)
	}
	return fallback, nil
}

// Segments returns the raw text for the requested candidate IDs using the
// memvid index when configured. When memvid is disabled the function returns
// nil so callers can fall back to ID-only context.
func (s *Store) Segments(ids []int) []string {
	if s == nil || len(ids) == 0 {
		return nil
	}
	if !s.memvidUsed || s.memvid == nil {
		return nil
	}
	segs, err := s.fetchMemvidSegments(ids)
	if err != nil {
		logging.Logger.Sugar().Debugw("warpstore segments fetch", "error", err)
	}
	return segs
}

// GetMetadata returns the human-readable source name for the given document ID.
// Returns empty string if ID is out of bounds or metadata not available.
func (s *Store) GetMetadata(id int) string {
	if s == nil || id < 0 || id >= len(s.docMetadata) {
		return ""
	}
	return s.docMetadata[id]
}

func persistResidualVideo(videoPath string, frame []byte, meta residualVideoMeta) (string, error) {
	if videoPath == "" {
		return "", errors.New("warpstore: residual video path not set")
	}
	if len(frame) == 0 {
		return "", errors.New("warpstore: residual frame empty")
	}
	if dir := filepath.Dir(videoPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	encoder := encoderConfig.OverrideEncoder
	if encoder == "" {
		if envEnc, strict := parseResidualEncoderEnv(); envEnc != "" {
			encoder = envEnc
			if strict {
				encoderConfig.OverrideEncoder = envEnc
			}
		}
	}
	ctx := context.Background()
	var err error
	if encoderConfig.OverrideEncoder != "" || encoder != "" {
		if encoderConfig.OverrideEncoder == "" {
			encoderConfig.OverrideEncoder = encoder
		}
		err = encodeResidualVideoWithConfig(ctx, frame, meta, videoPath)
	} else {
		err = encodeResidualVideo(ctx, frame, meta, videoPath)
	}
	if err != nil {
		return "", err
	}
	hash, err := computeFileHash(videoPath)
	if err != nil {
		return "", err
	}
	if err := writeChecksumFile(videoPath, hash); err != nil {
		logging.Logger.Sugar().Warnf("warpstore checksum write failed: %v", err)
	}
	if err := createVideoBackup(videoPath); err != nil {
		logging.Logger.Sugar().Warnf("warpstore backup failed: %v", err)
	}
	logResidualEncoding(meta, encoderConfig.OverrideEncoder)
	return hash, nil
}

func computeFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeChecksumFile(path, hash string) error {
	checksumPath := path + ".sha256"
	return os.WriteFile(checksumPath, []byte(hash+"\n"), 0o600)
}

func createVideoBackup(path string) error {
	if path == "" {
		return nil
	}
	backupDir := path + ".bak"
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405")
	base := filepath.Base(path)
	dst := filepath.Join(backupDir, fmt.Sprintf("%s.%s", base, stamp))
	if err := copyFile(path, dst); err != nil {
		return err
	}
	pruneOldBackups(backupDir, 5)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func pruneOldBackups(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= keep {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for i := 0; i < len(entries)-keep; i++ {
		_ = os.Remove(filepath.Join(dir, entries[i].Name()))
	}
}

func (s *Store) rebuildSortedIndex() {
	if s == nil {
		return
	}
	n := len(s.indexY)
	if n == 0 {
		s.sortedIDs = nil
		s.sortedY = nil
		return
	}
	ids := make([]int, n)
	for i := range ids {
		ids[i] = i
	}
	sort.Slice(ids, func(i, j int) bool {
		return s.indexY[ids[i]] < s.indexY[ids[j]]
	})
	sy := make([]float32, n)
	for i, id := range ids {
		sy[i] = s.indexY[id]
	}
	s.sortedIDs = ids
	s.sortedY = sy
}

func (s *Store) materialiseCbCrLocalLocked(count int) error {
	if s == nil {
		return fmt.Errorf("warpstore: nil store")
	}
	if s.cbcrLocal != nil {
		if len(s.cbcrLocal) >= count {
			return nil
		}
		resized := make([][2]float32, count)
		copy(resized, s.cbcrLocal)
		s.cbcrLocal = resized
		return nil
	}
	if len(s.cbcrQuant) == 0 || s.residualMeta.Count < count {
		return fmt.Errorf("warpstore: quantised residuals unavailable")
	}
	pairs := make([][2]float32, count)
	for i := 0; i < count; i++ {
		pair, err := decodeResidualBytes(s.cbcrQuant, i, s.residualMeta)
		if err != nil {
			return err
		}
		pairs[i] = pair
	}
	s.cbcrLocal = pairs
	return nil
}

func (s *Store) compressForIVF(y, cb, cr float32) []float32 {
	dim := 1
	useCb := len(s.u2) > 0
	useCr := len(s.u3) > 0
	if useCb {
		dim++
	}
	if useCr {
		dim++
	}
	vec := make([]float32, dim)
	vec[0] = y
	idx := 1
	if useCb {
		vec[idx] = cb
		idx++
	}
	if useCr {
		vec[idx] = cr
	}
	return vec
}

func (s *Store) initYIndex(cfg yIndexConfig) {
	if s == nil {
		return
	}
	s.yIndexMode = cfg.Mode
	s.yIndexNList = cfg.NList
	s.yIndexNProbe = cfg.NProbe
	s.yIndexMaxErr = cfg.MaxErr
	s.yIndexWindow = cfg.Window
	s.yIndexAdaptive = cfg.Adaptive

	// Phase 3: Use modular index.Build()
	if len(s.indexY) == 0 {
		s.yIndex = nil
		s.yIndexModule = nil
		return
	}

	ids := make([]int, len(s.indexY))
	for i := range ids {
		ids[i] = i
	}

	idxCfg := &index.Config{
		Mode:            cfg.Mode,
		NList:           cfg.NList,
		NProbe:          cfg.NProbe,
		MaxError:        cfg.MaxErr,
		SearchWindow:    cfg.Window,
		AdaptiveEpsilon: cfg.Adaptive,
	}

	yIdx, err := index.Build(s.indexY, ids, idxCfg)
	if err != nil {
		logging.Logger.Sugar().Warnf("Y-index build failed: %v, using legacy", err)
		// Fallback to legacy for backward compatibility
		if cfg.Mode == "quantised" && cfg.NList > 1 {
			s.yIndex = buildQuantisedYIndex(s.indexY, ids, cfg.NList, cfg.NProbe)
		} else {
			s.yIndex = nil
		}
		s.yIndexModule = nil
		return
	}

	// Success: use modular index
	s.yIndexModule = yIdx
	// Keep legacy yIndex nil when using modular version
	s.yIndex = nil
}

func (s *Store) nearestByY(target float32, k int, hints *SearchHints) []int {
	if s == nil || k <= 0 {
		return nil
	}

	if s.yIndexModule != nil {
		if adaptive, ok := s.yIndexModule.(index.AdaptiveSearcher); ok {
			opts := index.SearchOptions{
				Window: s.adaptiveYWindow(k),
				NProbe: s.adaptiveYProbe(hints),
			}
			return adaptive.SearchWithOptions(target, k, opts)
		}
		return s.yIndexModule.Search(target, k)
	}

	if len(s.sortedY) == 0 {
		return nil
	}

	n := len(s.sortedY)
	if k > n {
		k = n
	}
	res := make([]int, 0, k)
	pos := sort.Search(n, func(i int) bool {
		return s.sortedY[i] >= target
	})
	left := pos - 1
	right := pos
	for len(res) < k {
		if left < 0 && right >= n {
			break
		}
		if left >= 0 && right < n {
			leftDiff := target - s.sortedY[left]
			rightDiff := s.sortedY[right] - target
			if leftDiff <= rightDiff {
				res = append(res, s.sortedIDs[left])
				left--
			} else {
				res = append(res, s.sortedIDs[right])
				right++
			}
			continue
		}
		if left >= 0 {
			res = append(res, s.sortedIDs[left])
			left--
			continue
		}
		if right < n {
			res = append(res, s.sortedIDs[right])
			right++
			continue
		}
	}
	return res
}

func (s *Store) initGraphFrontend(pairs [][2]float32) error {
	if s == nil {
		return nil
	}
	if s.cfg == nil {
		s.graphFrontend = nil
		s.graphDim = 0
		s.graphUseCb = false
		s.graphUseCr = false
		return nil
	}
	mode := strings.TrimSpace(strings.ToLower(s.cfg.GraphFrontendMode))
	if mode == "" || mode == "disabled" {
		s.graphFrontend = nil
		s.graphDim = 0
		s.graphUseCb = false
		s.graphUseCr = false
		return nil
	}
	if mode != "hnsw" && mode != "linear" {
		return fmt.Errorf("unsupported graph front-end mode: %s", s.cfg.GraphFrontendMode)
	}
	if len(s.indexY) == 0 {
		s.graphFrontend = nil
		s.graphDim = 0
		s.graphUseCb = false
		s.graphUseCr = false
		return nil
	}
	useCb := len(s.u2) > 0 && len(pairs) == len(s.indexY)
	useCr := len(s.u3) > 0 && len(pairs) == len(s.indexY)
	dims := 1
	if useCb {
		dims++
	}
	if useCr {
		dims++
	}
	frontOpts := graph.Options{
		Mode:               mode,
		HNSWM:              s.cfg.GraphHNSWM,
		HNSWEfConstruction: s.cfg.GraphHNSWEfConstruction,
		HNSWEfSearch:       s.cfg.GraphHNSWEfSearch,
		HNSWSeed:           s.cfg.GraphHNSWSeed,
	}
	front, err := graph.NewFrontend(dims, frontOpts)
	if err != nil {
		return err
	}
	vectors := make([][]float32, len(s.indexY))
	ids := make([]int, len(s.indexY))
	for i := range s.indexY {
		vec := make([]float32, dims)
		vec[0] = s.indexY[i]
		idx := 1
		if useCb {
			vec[idx] = pairs[i][0]
			idx++
		}
		if useCr && idx < len(vec) {
			vec[idx] = pairs[i][1]
		}
		vectors[i] = vec
		ids[i] = i
	}
	if err := front.Build(vectors, ids); err != nil {
		return err
	}
	s.graphFrontend = front
	s.graphDim = dims
	s.graphUseCb = useCb
	s.graphUseCr = useCr
	return nil
}

func (s *Store) graphQueryVector(query []float32) []float32 {
	if s == nil || s.graphFrontend == nil || s.graphDim == 0 {
		return nil
	}
	y, cb, cr := s.projectComponents(query)
	vec := make([]float32, s.graphDim)
	vec[0] = y
	idx := 1
	if s.graphUseCb && idx < len(vec) {
		vec[idx] = cb
		idx++
	}
	if s.graphUseCr && idx < len(vec) {
		vec[idx] = cr
	}
	return vec
}

func (s *Store) graphSearch(query []float32, k int) ([]int, error) {
	if s.graphFrontend == nil {
		return nil, fmt.Errorf("graph front-end not initialised")
	}
	vec := s.graphQueryVector(query)
	if vec == nil {
		return nil, fmt.Errorf("graph query vector unavailable")
	}
	profile := s.currentEnergyProfile()
	fanout := profile.AdjustCandidateMultiplier(s.cfg.CandidateMultiplier)
	if fanout < 1 {
		fanout = 1
	}
	candidateK := k * fanout
	if candidateK < k {
		candidateK = k
	}
	if candidateK > len(s.indexY) {
		candidateK = len(s.indexY)
	}
	ids, _, err := s.graphFrontend.Search(vec, candidateK)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("graph search returned no candidates")
	}
	unique := s.uniqueCandidates(ids, candidateK)
	if len(unique) == 0 {
		return nil, fmt.Errorf("graph search dedup produced no candidates")
	}
	return unique, nil
}

func (s *Store) uniqueCandidates(ids []int, limit int) []int {
	if s == nil {
		return nil
	}
	seen := make(map[int]struct{}, len(ids))
	result := make([]int, 0, limit)
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result
}

func (s *Store) adaptiveYWindow(k int) int {
	base := s.yIndexWindow
	if base <= 0 {
		base = defaultYIndexWindow
	}
	if base < k {
		base = k
	}
	scale := s.tauScaleFactor()
	window := int(math.Round(float64(base) * scale))
	if window < k {
		window = k
	}
	maxWindow := base * 4
	if maxWindow > 0 && window > maxWindow {
		window = maxWindow
	}
	return window
}

func (s *Store) adaptiveYProbe(hints *SearchHints) int {
	base := s.yIndexNProbe
	if base <= 0 && s.cfg != nil {
		base = s.cfg.YIndexNProbe
	}
	if base <= 0 && s.yIndexNList > 0 {
		base = computeNProbe(s.yIndexNList)
	}
	if base <= 0 {
		return 0
	}
	scale := s.tauScaleFactor()
	if hints != nil && hints.ProbeScale > 0 {
		scale *= hints.ProbeScale
	}
	probe := int(math.Round(float64(base) * scale))
	if probe < 1 {
		probe = 1
	}
	maxProbe := s.yIndexNList
	if maxProbe > 0 && probe > maxProbe {
		probe = maxProbe
	}
	if hints != nil {
		if hints.MinProbe > 0 && probe < hints.MinProbe {
			probe = hints.MinProbe
		}
		if hints.MaxProbe > 0 && probe > hints.MaxProbe {
			probe = hints.MaxProbe
		}
	}
	return probe
}

func (s *Store) adaptiveIVFProbe(hints *SearchHints) int {
	if s.ivfIndex == nil {
		return 0
	}
	base := s.yIndexNProbe
	if base <= 0 && s.cfg != nil {
		base = s.cfg.YIndexNProbe
	}
	if base <= 0 && s.yIndexNList > 0 {
		base = computeNProbe(s.yIndexNList)
	}
	if base <= 0 {
		return 0
	}
	scale := s.tauScaleFactor()
	if hints != nil && hints.ProbeScale > 0 {
		scale *= hints.ProbeScale
	}
	probe := int(math.Round(float64(base) * scale))
	if probe < 4 {
		probe = 4
	}
	if s.yIndexNList > 0 && probe > s.yIndexNList {
		probe = s.yIndexNList
	}
	if hints != nil {
		if hints.MinProbe > 0 && probe < hints.MinProbe {
			probe = hints.MinProbe
		}
		if hints.MaxProbe > 0 && probe > hints.MaxProbe {
			probe = hints.MaxProbe
		}
	}
	return probe
}

func (s *Store) tauScaleFactor() float64 {
	tau := s.lastTau
	if tau <= 0 {
		tau = s.refineThreshold
	}
	floor := s.tauFloor
	span := s.tauScale
	if span < 1e-4 {
		span = 0.25
	}
	normalised := float64(tau-floor) / float64(span)
	if normalised < 0 {
		normalised = 0
	}
	if normalised > 1 {
		normalised = 1
	}
	scale := 0.75 + normalised*0.65
	profile := s.currentEnergyProfile()
	switch profile.Mode {
	case energy.Performance:
		scale *= 1.10
	case energy.Eco:
		scale *= 0.85
	}
	if scale < 0.6 {
		scale = 0.6
	}
	if scale > 1.8 {
		scale = 1.8
	}
	return scale
}

func (s *Store) projectComponents(query []float32) (float32, float32, float32) {
	y, cb, cr, _ := s.projectComponentsWithResidual(query)
	return y, cb, cr
}

func (s *Store) shouldUsePQRefine() bool {
	if s == nil || s.pqRefiner == nil || len(s.pqCodes) == 0 {
		return false
	}
	return refinerModeFromEnv() == "pq"
}

func (s *Store) projectComponentsWithResidual(query []float32) (float32, float32, float32, float32) {
	if s == nil || len(query) == 0 {
		return 0, 0, 0, 0
	}
	limit := len(s.mean)
	if limit == 0 {
		return 0, 0, 0, 0
	}
	if len(query) < limit {
		limit = len(query)
	}
	var y, cb, cr float64
	var energy float64
	for i := 0; i < limit; i++ {
		val := float64(query[i]) - s.mean[i]
		energy += val * val
		if i < len(s.u1) {
			y += val * s.u1[i]
		}
		if i < len(s.u2) {
			cb += val * s.u2[i]
		}
		if i < len(s.u3) {
			cr += val * s.u3[i]
		}
	}
	if len(query) > len(s.mean) {
		for i := len(s.mean); i < len(query); i++ {
			val := float64(query[i])
			energy += val * val
		}
	}
	captured := y * y
	if len(s.u2) > 0 {
		captured += cb * cb
	}
	if len(s.u3) > 0 {
		captured += cr * cr
	}
	residual := energy - captured
	if residual < 0 {
		residual = 0
	}
	return float32(y), float32(cb), float32(cr), float32(math.Sqrt(residual))
}

// Query searches the Y-channel index and returns the candidate IDs.
// Uses IVF (Inverted File Index) for fast approximate search on large datasets (>10k).
// Falls back to Y-only linear search for smaller datasets.
func (s *Store) Query(query []float32, k int) ([]int, error) {
	return s.queryWithHints(query, k, nil)
}

func (s *Store) QueryWithHints(query []float32, k int, hints SearchHints) ([]int, error) {
	return s.queryWithHints(query, k, &hints)
}

func (s *Store) queryWithHints(query []float32, k int, hints *SearchHints) ([]int, error) {
	if s == nil {
		return nil, fmt.Errorf("nil store")
	}
	if len(s.u1) == 0 {
		return nil, fmt.Errorf("empty index")
	}
	if k <= 0 {
		return nil, fmt.Errorf("invalid k")
	}
	if len(s.sortedIDs) == 0 {
		return nil, fmt.Errorf("warpstore: no sorted index")
	}

	// Fast path: use IVF for large datasets (100× speedup)
	if s.ivfIndex != nil {
		// Project query to compressed space (Y, Cb, Cr)
		yq, cbq, crq := s.projectComponents(query)

		compressedDim := 3
		if len(s.u2) == 0 {
			compressedDim = 1
		} else if len(s.u3) == 0 {
			compressedDim = 2
		}

		compressedQuery := make([]float32, compressedDim)
		compressedQuery[0] = yq
		if compressedDim > 1 {
			compressedQuery[1] = cbq
		}
		if compressedDim > 2 {
			compressedQuery[2] = crq
		}

		// Get more candidates for better recall. Adjust fan-out based on the active
		// energy profile so eco mode avoids redundant refinement while performance
		// mode widens the pool for maximal recall.
		profile := s.currentEnergyProfile()
		candidateMultiplier := profile.AdjustCandidateMultiplier(s.cfg.CandidateMultiplier)
		if hints != nil && hints.CandidateMultiplier > 0 {
			candidateMultiplier = int(math.Ceil(float64(candidateMultiplier) * hints.CandidateMultiplier))
			if candidateMultiplier < 1 {
				candidateMultiplier = 1
			}
		}
		nProbe := s.adaptiveIVFProbe(hints)
		candidates, err := s.ivfIndex.Search(compressedQuery, k, candidateMultiplier, nProbe)
		if err == nil && len(candidates) > 0 {
			// Refine candidates with exact compressed distances (Y+Cb+Cr)
			return s.Refine(query, candidates, k)
		}
		// IVF failed, fall through to linear search
		logging.Logger.Sugar().Debugf("IVF search failed: %v, falling back to linear", err)
	}

	// Graph front-end prototype (falls back to Y-index on failure)
	if s.graphFrontend != nil {
		if candidates, err := s.graphSearch(query, k); err == nil && len(candidates) > 0 {
			if len(candidates) >= k {
				if refined, refErr := s.Refine(query, candidates, k); refErr == nil && len(refined) > 0 {
					return refined, nil
				}
			} else {
				if refined, refErr := s.Refine(query, candidates, len(candidates)); refErr == nil && len(refined) > 0 {
					return refined, nil
				}
			}
		} else if err != nil {
			logging.Logger.Sugar().Debugw("graph search fallback", "error", err)
		}
	}

	// Fallback: Y-only linear search (slow but accurate)
	yq, _, _ := s.projectComponents(query)
	ids := s.nearestByY(yq, k, hints)
	if len(ids) == 0 {
		return nil, fmt.Errorf("warpstore: no candidates")
	}
	return ids, nil
}

// Refine re-ranks the provided candidate IDs by reconstructing their
// embeddings (Y+Cb/Cr) and measuring L2 distance to the query. Returns up to k
// best IDs. When residual data is missing, falls back to Y-only ordering.
//
// Phase 4: Now uses dynamic strategy selection:
//   - StrategyHybrid: Two-stage PQ → YCbCr (3× faster, 70% energy reduction)
//   - StrategyYCbCr: Single-stage YCbCr (baseline, highest recall)
//   - StrategyPQOnly: CPU-only PQ (eco mode, lowest energy)
func (s *Store) Refine(queryVec []float32, ids []int, k int) ([]int, error) {
	if s == nil {
		return nil, fmt.Errorf("nil store")
	}
	if k <= 0 {
		return nil, fmt.Errorf("invalid k")
	}
	if len(ids) == 0 {
		return nil, nil
	}

	s.ensureStrategies()

	profile := s.currentEnergyProfile()
	strategy := s.strategies.selectStrategy(s, profile, len(ids), k)

	if metrics.WarpHybridRefineStrategySelected != nil {
		metrics.WarpHybridRefineStrategySelected.WithLabelValues(strategy.Name(), s.currentEnergyModeLabel()).Inc()
	}

	req := refinementRequest{
		Query:        queryVec,
		CandidateIDs: ids,
		K:            k,
		Profile:      profile,
	}

	return strategy.Refine(context.Background(), req)
}

// refineWithHybrid performs two-stage PQ → YCbCr hybrid refinement.
// Stage 1: PQ filtering (CPU-only) reduces candidates.
// Stage 2: YCbCr refinement (GPU decodes) on filtered set.
func (s *Store) refineWithHybrid(queryVec []float32, ids []int, k int, profile energy.Profile) ([]int, error) {
	if s.hybridRefiner == nil {
		// Fallback if hybrid refiner not initialized
		return s.refineWithYCbCr(queryVec, ids, k)
	}

	// Prepare data for hybrid refinement
	yq, cbq, crq := s.projectComponents(queryVec)
	useCb := len(s.u2) > 0
	useCr := len(s.u3) > 0

	// Get PQ distance tables
	var distanceTables [][]float32
	if s.pqRefiner != nil {
		tables, err := s.pqRefiner.distanceTables(queryVec)
		if err == nil {
			distanceTables = tables
		}
	}

	// Get Cb/Cr pairs (may trigger GPU decodes, but only for final k results)
	var cbcrPairs map[int][2]float32
	if useCb || useCr {
		pairs, _, err := s.decodeCbCr(context.Background(), ids)
		if err == nil {
			cbcrPairs = pairs
		} else {
			cbcrPairs = make(map[int][2]float32)
		}
	}

	// Execute two-stage hybrid refinement
	result, err := s.hybridRefiner.RefineHybridPQ(
		yq, cbq, crq,
		ids,
		s.indexY,
		cbcrPairs,
		s.pqCodes,
		distanceTables,
		s.pqRefiner.m,
		useCb, useCr,
		k,
		profile,
	)

	if err != nil {
		// Fallback to single-stage YCbCr on error
		logging.Logger.Sugar().Debugw("warpstore refine hybrid fallback", "error", err)
		return s.refineWithYCbCr(queryVec, ids, k)
	}

	return result, nil
}

// refineWithThreeStage performs three-stage PQ → AVQ → YCbCr refinement.
// Phase 5.7.3: Complete integration with actual distance computation
// Stage 1: PQ filtering (CPU-only) reduces candidates via distance tables
// Stage 2: AVQ filtering (CPU-only) further refines via asymmetric distance
// Stage 3: YCbCr refinement (GPU decodes) on highly filtered set
func (s *Store) refineWithThreeStage(queryVec []float32, ids []int, k int, profile energy.Profile) ([]int, error) {
	if s.threeStageRefiner == nil {
		// Fallback to hybrid if three-stage refiner not initialized
		logging.Logger.Sugar().Debugw("warpstore refine three-stage fallback: refiner not initialized")
		return s.refineWithHybrid(queryVec, ids, k, profile)
	}

	// Prepare PQ stage data (Stage 1)
	var pqData *query.PQStageData
	if s.pqRefiner != nil && len(s.pqCodes) > 0 {
		// Compute PQ distance tables for this query
		distTables, err := s.pqRefiner.distanceTables(queryVec)
		if err == nil && distTables != nil {
			pqData = &query.PQStageData{
				PQCodes:        s.pqCodes,
				DistanceTables: distTables,
				M:              s.pqRefiner.m,
			}
		}
	}

	// Prepare YCbCr stage data (Stage 3)
	var ycbcrData *query.YCbCrStageData
	if len(s.indexY) > 0 {
		// Project query to Y/Cb/Cr components
		qY, qCb, qCr := s.projectComponents(queryVec)

		// Fetch CbCr pairs for candidates (on-demand GPU decode)
		pairs, _, err := s.decodeCbCr(context.Background(), ids)
		if err != nil {
			// Non-fatal: Stage 3 will fall back to truncation
			logging.Logger.Sugar().Debugw("warpstore refine three-stage: failed to fetch CbCr pairs", "error", err)
		} else {
			ycbcrData = &query.YCbCrStageData{
				QueryY:    qY,
				QueryCb:   qCb,
				QueryCr:   qCr,
				IndexY:    s.indexY,
				CbCrPairs: pairs,
				UseCb:     s.u2 != nil && len(s.u2) > 0,
				UseCr:     s.u3 != nil && len(s.u3) > 0,
			}
		}
	}

	// Delegate to ThreeStageRefiner with prepared data
	result, err := s.threeStageRefiner.RefineThreeStage(queryVec, ids, k, pqData, ycbcrData)
	if err != nil {
		// Fallback to hybrid on error
		logging.Logger.Sugar().Debugw("warpstore refine three-stage fallback", "error", err)
		return s.refineWithHybrid(queryVec, ids, k, profile)
	}

	return result, nil
}

// refineWithYCbCr performs single-stage YCbCr refinement (baseline).
// This is the original Refine() implementation, preserved as a fallback.
func (s *Store) refineWithYCbCr(queryVec []float32, ids []int, k int) ([]int, error) {
	if s.cbcrLocal == nil && !s.memvidUsed {
		// No residual data → return Y-only ordering
		if k > len(ids) {
			k = len(ids)
		}
		out := make([]int, k)
		copy(out, ids[:k])
		return out, nil
	}

	yq, cbq, crq := s.projectComponents(queryVec)
	useCb := len(s.u2) > 0
	useCr := len(s.u3) > 0

	var (
		cbcrPairs map[int][2]float32
		batchErr  error
	)
	if useCb || useCr {
		cbcrPairs, _, batchErr = s.decodeCbCr(context.Background(), ids)
		if batchErr != nil && len(cbcrPairs) == 0 {
			return nil, batchErr
		}
	}

	type pair struct {
		id int
		d  float64
	}
	scored := make([]pair, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		dy := s.indexY[id] - yq
		d2 := float64(dy * dy)
		if useCb || useCr {
			pairCbCr, ok := cbcrPairs[id]
			if !ok {
				var err error
				pairCbCr, err = s.getCbCr(id)
				if err != nil {
					if batchErr == nil {
						batchErr = err
					}
				} else {
					cbcrPairs[id] = pairCbCr
					ok = true
				}
			}
			if ok {
				if useCb {
					dcb := pairCbCr[0] - cbq
					d2 += float64(dcb * dcb)
				}
				if useCr {
					dcr := pairCbCr[1] - crq
					d2 += float64(dcr * dcr)
				}
			}
		}
		scored = append(scored, pair{id: id, d: d2})
	}

	if len(scored) == 0 {
		if k > len(ids) {
			k = len(ids)
		}
		out := make([]int, k)
		copy(out, ids[:k])
		return out, nil
	}

	sort.Slice(scored, func(i, j int) bool { return scored[i].d < scored[j].d })
	if k > len(scored) {
		k = len(scored)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = scored[i].id
	}

	if batchErr != nil {
		logging.Logger.Sugar().Debugw("warpstore refine residual fallback", "error", batchErr)
	}
	return out, nil
}

func (s *Store) refineWithPQ(queryVec []float32, ids []int, k int) ([]int, error) {
	if s == nil || s.pqRefiner == nil {
		return nil, fmt.Errorf("warpstore: pq refinement unavailable")
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tables, err := s.pqRefiner.distanceTables(queryVec)
	if err != nil {
		return nil, err
	}
	selected, err := query.RankCandidatesByPQ(ids, s.pqCodes, tables, s.pqRefiner.m, k)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return selected, nil
	}

	if limit := s.annExactRerankLimit(); limit > 0 {
		start := time.Now()
		if reordered, ok := s.applyExactRerank(queryVec, selected, limit); ok {
			if metrics.WarpANNExactRerankLatency != nil {
				metrics.WarpANNExactRerankLatency.Observe(time.Since(start).Seconds())
			}
			if metrics.WarpANNExactRerankTotal != nil {
				metrics.WarpANNExactRerankTotal.WithLabelValues("success").Inc()
			}
			selected = reordered
		} else {
			if metrics.WarpANNExactRerankTotal != nil {
				metrics.WarpANNExactRerankTotal.WithLabelValues("fallback").Inc()
			}
		}
	}

	if k > 0 && k < len(selected) {
		selected = selected[:k]
	}

	return selected, nil
}

func (s *Store) refineWithExact(queryVec []float32, ids []int, k int) ([]int, error) {
	if s == nil || !s.HasRawVectors() {
		return s.refineWithYCbCr(queryVec, ids, k)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	dims := s.rawVectorDims
	if dims <= 0 {
		return s.refineWithYCbCr(queryVec, ids, k)
	}
	if len(queryVec) < dims {
		return nil, fmt.Errorf("warpstore: query dimension %d < raw vector dimension %d", len(queryVec), dims)
	}

	type scoredPair struct {
		id   int
		dist float64
	}

	scored := make([]scoredPair, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= s.rawVectorCount {
			continue
		}
		vec, err := s.rawVectors.Vector(id)
		if err != nil {
			logging.Logger.Sugar().Debugw("warpstore exact refine vector access", "id", id, "error", err)
			continue
		}
		var d float64
		for i := 0; i < dims; i++ {
			diff := float64(queryVec[i] - vec[i])
			d += diff * diff
		}
		scored = append(scored, scoredPair{id: id, dist: d})
	}

	if len(scored) == 0 {
		return s.refineWithYCbCr(queryVec, ids, k)
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id
		}
		return scored[i].dist < scored[j].dist
	})

	if k > len(scored) {
		k = len(scored)
	}
	if k < 0 {
		k = 0
	}
	result := make([]int, k)
	for i := 0; i < k; i++ {
		result[i] = scored[i].id
	}
	return result, nil
}

func (s *Store) annExactRerankLimit() int {
	if s == nil || s.cfg == nil {
		return 0
	}
	if s.cfg.ANNExactRerankTop <= 0 {
		return 0
	}
	return s.cfg.ANNExactRerankTop
}

func (s *Store) applyExactRerank(queryVec []float32, ranked []int, limit int) ([]int, bool) {
	if limit <= 0 || len(ranked) == 0 {
		return nil, false
	}
	if limit > len(ranked) {
		limit = len(ranked)
	}

	subset := make([]int, limit)
	copy(subset, ranked[:limit])

	var (
		refined []int
		err     error
	)
	if s.HasRawVectors() {
		refined, err = s.refineWithExact(queryVec, subset, len(subset))
	} else {
		refined, err = s.refineWithYCbCr(queryVec, subset, len(subset))
	}
	if err != nil || len(refined) == 0 {
		return nil, false
	}

	used := make(map[int]struct{}, len(ranked))
	out := make([]int, 0, len(ranked))

	for _, id := range refined {
		if _, ok := used[id]; ok {
			continue
		}
		used[id] = struct{}{}
		out = append(out, id)
	}

	for i := 0; i < limit; i++ {
		id := ranked[i]
		if _, ok := used[id]; ok {
			continue
		}
		used[id] = struct{}{}
		out = append(out, id)
	}

	for i := limit; i < len(ranked); i++ {
		id := ranked[i]
		if _, ok := used[id]; ok {
			continue
		}
		used[id] = struct{}{}
		out = append(out, id)
	}

	if len(out) > len(ranked) {
		out = out[:len(ranked)]
	}

	return out, true
}

// RetrieveTokens searches and returns token IDs via the context tree.
func (s *Store) RetrieveTokens(query []float32, k int) ([]int, error) {
	return s.retrieveTokens(query, k, nil)
}

// RetrieveTokensWithHints applies per-query search hints before retrieving tokens.
func (s *Store) RetrieveTokensWithHints(query []float32, k int, hints SearchHints) ([]int, error) {
	return s.retrieveTokens(query, k, &hints)
}

func (s *Store) retrieveTokens(query []float32, k int, hints *SearchHints) ([]int, error) {
	if s.tree == nil {
		return nil, fmt.Errorf("no context tree")
	}
	if k <= 0 {
		return nil, fmt.Errorf("invalid k")
	}
	yq, _, _, queryResidual := s.projectComponentsWithResidual(query)
	leafCands := s.tree.Candidates(yq, k, s.refineThreshold)
	distances := make([]float32, 0, len(leafCands))
	for _, cand := range leafCands {
		if len(cand.Tokens) == 0 {
			continue
		}
		distances = append(distances, cand.Distance)
	}
	originalFlags := make([]bool, len(leafCands))
	for i := range leafCands {
		originalFlags[i] = leafCands[i].ShouldRefine
		leafCands[i].ShouldRefine = false
	}
	tauNow := s.adjustTau(distances, queryResidual)
	if tauNow > 0 {
		for i := range leafCands {
			need := originalFlags[i]
			if len(leafCands[i].Tokens) == 0 {
				leafCands[i].ShouldRefine = need
				continue
			}
			budget := queryResidual + s.maxResidualForTokens(leafCands[i].Tokens)
			if budget > 0 && leafCands[i].Distance+budget > tauNow {
				need = true
			}
			leafCands[i].ShouldRefine = need
		}
	} else {
		for i := range leafCands {
			leafCands[i].ShouldRefine = originalFlags[i]
		}
	}
	s.recordCandidates(leafCands, queryResidual)
	seen := make(map[int]struct{}, k)
	result := make([]int, 0, k)
	for _, cand := range leafCands {
		for _, tok := range cand.Tokens {
			if _, ok := seen[tok]; ok {
				continue
			}
			result = append(result, tok)
			seen[tok] = struct{}{}
			if len(result) == k {
				break
			}
		}
		if len(result) == k {
			break
		}
	}

	if len(result) < k {
		ids, err := s.queryWithHints(query, k, hints)
		if err != nil {
			if len(result) > 0 {
				goto refineResults
			}
			return nil, err
		}
		for _, id := range ids {
			block := s.tree.Retrieve(id)
			if len(block) == 0 {
				continue
			}
			added := make([]int, 0, len(block))
			for _, tok := range block {
				if _, ok := seen[tok]; ok {
					continue
				}
				result = append(result, tok)
				added = append(added, tok)
				seen[tok] = struct{}{}
				if len(result) == k {
					break
				}
			}
			if len(added) > 0 {
				distance := float32(math.Abs(float64(yq - s.indexY[id])))
				fallbackCand := contexttree.Candidate{
					LeafID:   id,
					Tokens:   append([]int(nil), added...),
					MeanY:    s.indexY[id],
					Distance: distance,
				}
				if s.refineThreshold > 0 {
					budget := queryResidual + s.residualFor(id)
					if distance+budget > s.refineThreshold {
						fallbackCand.ShouldRefine = true
					}
				}
				s.appendFallbackCandidate(fallbackCand, queryResidual)
			}
			if len(result) == k {
				break
			}
		}
	}

refineResults:
	if len(result) > 1 {
		candidates := append([]int(nil), result...)
		if refined, err := s.Refine(query, candidates, len(candidates)); err == nil && len(refined) == len(result) {
			result = refined
		}
	}
	return result, nil
}

func (s *Store) recordCandidates(c []contexttree.Candidate, queryResidual float32) {
	s.candMu.Lock()
	defer s.candMu.Unlock()
	s.lastCandidates = append([]contexttree.Candidate(nil), c...)
	s.lastBounds = s.computeCandidateBoundsLocked(c, queryResidual)
}

func (s *Store) adjustTau(distances []float32, queryResidual float32) float32 {
	if s == nil {
		return 0
	}
	if len(distances) == 0 {
		s.candMu.Lock()
		s.lastYDistances = nil
		s.lastTau = s.refineThreshold
		s.candMu.Unlock()
		return s.refineThreshold
	}
	if !s.tauAdaptive {
		s.candMu.Lock()
		s.lastYDistances = append([]float32(nil), distances...)
		s.lastTau = s.refineThreshold
		s.candMu.Unlock()
		return s.refineThreshold
	}

	// Phase 3: Use modular AdaptiveThreshold
	// Initialize if not present (for backward compatibility with tests)
	if s.adaptiveThresh == nil {
		s.adaptiveThresh = query.NewAdaptiveThreshold(
			s.tauFloor,
			s.tauScale,
			s.tauAlpha,
		)
		s.adaptiveThresh.SetMode(s.currentEnergyModeValue())
	}

	// Update energy mode
	s.adaptiveThresh.SetMode(s.currentEnergyModeValue())

	// Compute new tau
	newTauF := s.adaptiveThresh.Update(distances, queryResidual)

	// Update state and metrics
	s.candMu.Lock()
	prev := s.refineThreshold
	s.refineThreshold = newTauF
	s.lastTau = newTauF
	s.lastYDistances = append([]float32(nil), distances...)
	s.candMu.Unlock()

	// Emit metrics
	direction := "steady"
	if math.Abs(float64(newTauF-prev)) > 0.003 {
		if newTauF < prev {
			direction = "tighten"
		} else {
			direction = "relax"
		}
	}
	energyMode := s.currentEnergyMode()
	if energyMode == "" {
		energyMode = "unknown"
	}
	if direction != "steady" {
		metrics.WarpTauAdjust.WithLabelValues(energyMode, direction).Inc()
	}

	return newTauF

	// This code path should not be reached as we initialize adaptiveThresh above
	// Keeping this comment for clarity - the legacy code has been replaced
}

func (s *Store) appendFallbackCandidate(c contexttree.Candidate, queryResidual float32) {
	s.candMu.Lock()
	defer s.candMu.Unlock()
	s.lastCandidates = append(s.lastCandidates, c)
	if bound, ok := s.candidateBoundForLocked(c, queryResidual); ok {
		s.lastBounds = append(s.lastBounds, bound)
	}
}

// LastCandidates returns the most recent candidate metadata recorded during
// RetrieveTokens. Callers receive a copy to keep internal state immutable.
func (s *Store) LastCandidates() []contexttree.Candidate {
	s.candMu.RLock()
	defer s.candMu.RUnlock()
	if len(s.lastCandidates) == 0 {
		return nil
	}
	out := make([]contexttree.Candidate, len(s.lastCandidates))
	copy(out, s.lastCandidates)
	return out
}

// LastCandidateBounds returns the residual-aware bounds captured for the most
// recent RetrieveTokens call. When residual data is unavailable the slice is
// nil.
func (s *Store) LastCandidateBounds() []CandidateBound {
	s.candMu.RLock()
	defer s.candMu.RUnlock()
	if len(s.lastBounds) == 0 {
		return nil
	}
	out := make([]CandidateBound, len(s.lastBounds))
	copy(out, s.lastBounds)
	return out
}

// DistanceBounds computes residual-aware bounds for the provided candidate IDs
// relative to the query. Lower captures the Y-only distance, ResidualBudget
// covers the omitted components, and Upper is the conservative sum of both.
func (s *Store) DistanceBounds(query []float32, ids []int) ([]CandidateBound, error) {
	if s == nil {
		return nil, fmt.Errorf("warpstore: nil store")
	}
	if len(ids) == 0 {
		return nil, nil
	}
	yq, _, _, queryResidual := s.projectComponentsWithResidual(query)
	bounds := make([]CandidateBound, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		lower := float32(math.Abs(float64(s.indexY[id] - yq)))
		budget := queryResidual + s.residualFor(id)
		upper := lower + budget
		if upper < lower {
			upper = lower
		}
		bounds = append(bounds, CandidateBound{
			LeafID:         id,
			Lower:          lower,
			ResidualBudget: budget,
			Upper:          upper,
		})
	}
	if len(bounds) == 0 {
		return nil, fmt.Errorf("warpstore: no valid candidates for bounds")
	}
	return bounds, nil
}

func (s *Store) computeCandidateBoundsLocked(c []contexttree.Candidate, queryResidual float32) []CandidateBound {
	if len(c) == 0 {
		return nil
	}
	if len(s.residuals) == 0 && queryResidual == 0 {
		return nil
	}
	bounds := make([]CandidateBound, 0, len(c))
	for _, cand := range c {
		if bound, ok := s.candidateBoundForLocked(cand, queryResidual); ok {
			bounds = append(bounds, bound)
		}
	}
	if len(bounds) == 0 {
		return nil
	}
	return bounds
}

func (s *Store) candidateBoundForLocked(c contexttree.Candidate, queryResidual float32) (CandidateBound, bool) {
	if len(c.Tokens) == 0 {
		return CandidateBound{}, false
	}
	var maxResidual float32
	if len(s.residuals) > 0 {
		for _, id := range c.Tokens {
			if id < 0 || id >= len(s.residuals) {
				continue
			}
			if r := s.residuals[id]; r > maxResidual {
				maxResidual = r
			}
		}
	}
	if queryResidual == 0 && maxResidual == 0 {
		return CandidateBound{}, false
	}
	budget := queryResidual + maxResidual
	upper := c.Distance + budget
	if upper < c.Distance {
		upper = c.Distance
	}
	return CandidateBound{
		LeafID:         c.LeafID,
		Lower:          c.Distance,
		ResidualBudget: budget,
		Upper:          upper,
	}, true
}

func (s *Store) residualFor(id int) float32 {
	if id < 0 || id >= len(s.residuals) {
		return 0
	}
	return s.residuals[id]
}

func (s *Store) maxResidualForTokens(tokens []int) float32 {
	if len(s.residuals) == 0 || len(tokens) == 0 {
		return 0
	}
	var max float32
	for _, id := range tokens {
		if id < 0 || id >= len(s.residuals) {
			continue
		}
		if r := s.residuals[id]; r > max {
			max = r
		}
	}
	return max
}

// AddEmbedding appends a single embedding to the live store, updating indexes,
// caches, and refinement metadata so subsequent queries can return the new ID.
// Dynamic updates currently require memvid to be disabled because residual
// video segments cannot be mutated incrementally.
func (s *Store) AddEmbedding(vec []float32, metadata string) (int, error) {
	if s == nil {
		return -1, fmt.Errorf("warpstore: nil store")
	}
	if len(vec) == 0 {
		return -1, fmt.Errorf("warpstore: empty embedding")
	}

	// Phase 1.1: Check for duplicate vectors before adding
	if s.duplicateDetector != nil {
		isDuplicate := s.duplicateDetector.AddAndCheck(vec)
		if isDuplicate {
			warpDuplicateCandidateTotal.Inc()
			return -1, fmt.Errorf("warpstore: duplicate vector detected (LSH fingerprint collision)")
		}
	}

	if s.memvidUsed {
		return -1, fmt.Errorf("warpstore: dynamic updates require memvid disabled")
	}
	if s.HasRawVectors() {
		return -1, fmt.Errorf("warpstore: dynamic updates unsupported when raw vectors are persisted")
	}
	if len(s.mean) == 0 {
		return -1, fmt.Errorf("warpstore: PCA basis not initialised")
	}
	if len(s.mean) != len(vec) {
		return -1, fmt.Errorf("warpstore: embedding dimension mismatch (got %d want %d)", len(vec), len(s.mean))
	}

	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	newID := len(s.indexY)

	if s.cbcrLocal == nil {
		if err := s.materialiseCbCrLocalLocked(newID); err != nil {
			return -1, fmt.Errorf("warpstore: residuals unavailable for dynamic update: %w", err)
		}
	}

	y, cb, cr, residual := s.projectComponentsWithResidual(vec)

	s.indexY = append(s.indexY, y)
	s.residuals = append(s.residuals, residual)

	if s.cbcrLocal != nil {
		s.cbcrLocal = append(s.cbcrLocal, [2]float32{cb, cr})
	}
	s.cbcrQuant = nil
	s.residualMeta.Count = len(s.cbcrLocal)

	if s.cbcrCache != nil {
		s.cacheMu.Lock()
		s.cbcrCache.Put(newID, [2]float32{cb, cr})
		s.cacheMu.Unlock()
	}

	if len(s.docMetadata) <= newID {
		for len(s.docMetadata) < newID {
			s.docMetadata = append(s.docMetadata, "")
		}
		s.docMetadata = append(s.docMetadata, metadata)
	} else {
		s.docMetadata[newID] = metadata
	}

	if s.pqRefiner != nil && len(vec) >= s.pqRefiner.dims {
		if code, err := s.pqRefiner.Encode(vec); err == nil {
			s.pqCodes = append(s.pqCodes, code)
		} else {
			logging.Logger.Sugar().Debugw("warpstore add embedding pq encode failed", "error", err)
			s.pqCodes = append(s.pqCodes, nil)
		}
	} else if len(s.pqCodes) > 0 {
		s.pqCodes = append(s.pqCodes, nil)
	}

	s.avqMu.Lock()
	s.avqCodes = nil
	s.avqMean = nil
	s.avqScale = nil
	s.avqMu.Unlock()
	s.threeStageRefiner = nil

	if s.ivfIndex != nil {
		compressed := s.compressForIVF(y, cb, cr)
		if err := s.ivfIndex.Add(newID, compressed); err != nil {
			logging.Logger.Sugar().Debugw("warpstore add embedding ivf update failed", "error", err)
		}
	}

	s.rebuildSortedIndex()
	s.initYIndex(yIndexConfig{
		Mode:     s.yIndexMode,
		NList:    s.yIndexNList,
		NProbe:   s.yIndexNProbe,
		MaxErr:   s.yIndexMaxErr,
		Window:   s.yIndexWindow,
		Adaptive: s.yIndexAdaptive,
	})

	if s.tree != nil {
		s.tree.InsertToken(newID, y)
	}

	s.graphFrontend = nil
	s.graphDim = 0
	s.graphUseCb = false
	s.graphUseCr = false

	if updater, ok := s.pcaTracker.(interface{ Update([]float32) error }); ok && updater != nil {
		if err := updater.Update(vec); err != nil {
			logging.Logger.Sugar().Debugw("warpstore add embedding streaming PCA update failed", "error", err)
		}
	}

	return newID, nil
}

// SetRefineThreshold updates the similarity threshold that determines when a
// candidate should trigger Cb/Cr refinement.
func (s *Store) SetRefineThreshold(threshold float32) {
	s.candMu.Lock()
	defer s.candMu.Unlock()
	if threshold < 0 {
		threshold = 0
	}
	s.refineThreshold = threshold
	s.lastTau = threshold
}

// RefineThreshold returns the currently configured refinement threshold.
func (s *Store) RefineThreshold() float32 {
	s.candMu.RLock()
	defer s.candMu.RUnlock()
	return s.refineThreshold
}

// Save writes the store to its path using gob encoding.
func (s *Store) Save() error {
	if s == nil {
		return errors.New("warpstore: nil store")
	}
	if s.metaPath == "" {
		return fmt.Errorf("no path")
	}
	if dir := filepath.Dir(s.metaPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	indexHash, err := writeIndexSnapshot(s.indexPath, s.indexY)
	if err != nil {
		return err
	}
	s.indexHash = indexHash
	segmentHash, err := computeSegmentHash(s.segmentDir)
	if err != nil {
		return err
	}
	if s.videoPath != "" && s.videoHash == "" {
		hash, err := computeFileHash(s.videoPath)
		if err == nil {
			s.videoHash = hash
		}
	}
	if s.rawVectorsPath != "" && s.rawVectorsHash == "" {
		hash, err := computeFileHash(s.rawVectorsPath)
		if err == nil {
			s.rawVectorsHash = hash
		}
	}
	f, err := os.Create(s.metaPath)
	if err != nil {
		return err
	}
	enc := gob.NewEncoder(f)
	ds := diskStore{
		Mean:              s.mean,
		U1:                s.u1,
		U2:                s.u2,
		U3:                s.u3,
		IndexY:            s.indexY,
		ResidualNorms:     s.residuals,
		CbcrQuant:         append([]byte(nil), s.cbcrQuant...),
		CbScale:           s.residualMeta.CbScale,
		CrScale:           s.residualMeta.CrScale,
		FrameWidth:        s.residualMeta.FrameWidth,
		FrameHeight:       s.residualMeta.FrameHeight,
		Count:             len(s.indexY),
		Video:             s.videoPath,
		Segments:          s.segmentDir,
		VideoHash:         s.videoHash,
		UseMemvid:         s.memvidUsed,
		RefineThreshold:   s.RefineThreshold(),
		CandidateInflate:  s.candidateInflate,
		TauAdaptive:       s.tauAdaptive,
		TauFloor:          s.tauFloor,
		TauScale:          s.tauScale,
		LastTau:           s.lastTau,
		YIndexMode:        s.yIndexMode,
		YIndexNList:       s.yIndexNList,
		YIndexNProbe:      s.yIndexNProbe,
		YIndexMaxErr:      s.yIndexMaxErr,
		YIndexWindow:      s.yIndexWindow,
		YIndexAdaptive:    s.yIndexAdaptive,
		YIndexAdaptiveSet: true,
		IndexSnapshot:     s.indexPath,
		IndexHash:         indexHash,
		SegmentHash:       segmentHash,
		ResidualCodec:     s.residualCodec,
		DocMetadata:       s.docMetadata,
		RawVectorsPath:    s.rawVectorsPath,
		RawVectorsHash:    s.rawVectorsHash,
		RawVectorCount:    s.rawVectorCount,
		RawVectorDims:     s.rawVectorDims,
	}
	if s.pqRefiner != nil && len(s.pqCodes) == len(s.indexY) && len(s.pqCodes) > 0 {
		codes := make([][]uint8, len(s.pqCodes))
		for i := range s.pqCodes {
			if len(s.pqCodes[i]) == 0 {
				continue
			}
			codes[i] = append([]uint8(nil), s.pqCodes[i]...)
		}
		codebooks := make([][][]float32, len(s.pqRefiner.codebooks))
		for i := range s.pqRefiner.codebooks {
			if len(s.pqRefiner.codebooks[i]) == 0 {
				continue
			}
			codebooks[i] = make([][]float32, len(s.pqRefiner.codebooks[i]))
			for j := range s.pqRefiner.codebooks[i] {
				if len(s.pqRefiner.codebooks[i][j]) == 0 {
					continue
				}
				codebooks[i][j] = append([]float32(nil), s.pqRefiner.codebooks[i][j]...)
			}
		}
		rotation := make([][]float32, len(s.pqRefiner.rotation))
		for i := range s.pqRefiner.rotation {
			if len(s.pqRefiner.rotation[i]) == 0 {
				continue
			}
			rotation[i] = append([]float32(nil), s.pqRefiner.rotation[i]...)
		}
		ds.PQ = pqDiskState{
			Enabled:     true,
			Dims:        s.pqRefiner.dims,
			M:           s.pqRefiner.m,
			K:           s.pqRefiner.k,
			SubDims:     s.pqRefiner.subDims,
			UseRotation: s.pqRefiner.useRotation,
			Codebooks:   codebooks,
			Rotation:    rotation,
			Codes:       codes,
		}
	}
	if s.cbcrLocal != nil {
		ds.Cbcr = s.cbcrLocal
	} else if s.cbcrCache != nil {
		// Attempt to extract all CbCr from cache (may be incomplete)
		ds.Cbcr = make([][2]float32, len(s.indexY))
		allPresent := true
		for i := range ds.Cbcr {
			pair, ok := s.cbcrCache.Get(i)
			if !ok {
				allPresent = false
				break
			}
			ds.Cbcr[i] = pair
		}
		if !allPresent {
			ds.Cbcr = nil // Cache incomplete, don't save partial data
		}
	}
	if err := enc.Encode(ds); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Load reads a store from the given path.
func Load(path string) (*Store, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var ds diskStore
	if err := gob.NewDecoder(f).Decode(&ds); err != nil {
		_ = f.Close()
		return nil, err
	}
	s := &Store{
		metaPath:         path,
		videoPath:        ds.Video,
		segmentDir:       ds.Segments,
		indexPath:        ds.IndexSnapshot,
		indexHash:        ds.IndexHash,
		videoHash:        ds.VideoHash,
		memvidUsed:       ds.UseMemvid,
		mean:             ds.Mean,
		u1:               ds.U1,
		u2:               ds.U2,
		u3:               ds.U3,
		indexY:           ds.IndexY,
		residuals:        ds.ResidualNorms,
		refineThreshold:  0.35,
		cbcrQuant:        ds.CbcrQuant,
		residualMeta:     loadResidualVideoMeta(ds.Count, ds.CbScale, ds.CrScale, ds.FrameWidth, ds.FrameHeight),
		candidateInflate: ds.CandidateInflate,
		tauAdaptive:      ds.TauAdaptive,
		tauFloor:         ds.TauFloor,
		tauScale:         ds.TauScale,
		lastTau:          ds.LastTau,
		yIndexMode:       ds.YIndexMode,
		yIndexNList:      ds.YIndexNList,
		yIndexNProbe:     ds.YIndexNProbe,
		yIndexMaxErr:     ds.YIndexMaxErr,
		yIndexWindow:     ds.YIndexWindow,
		yIndexAdaptive:   ds.YIndexAdaptive,
		residualCodec:    ds.ResidualCodec,
		docMetadata:      ds.DocMetadata,
		rawVectorsPath:   ds.RawVectorsPath,
		rawVectorsHash:   ds.RawVectorsHash,
		rawVectorCount:   ds.RawVectorCount,
		rawVectorDims:    ds.RawVectorDims,
	}
	s.cfg = LoadConfig()
	s.nvjpegFused = s.cfg != nil && s.cfg.EnableNVJPEGFused
	if s.yIndexMode == "" && s.cfg != nil && strings.TrimSpace(s.cfg.YIndexMode) != "" {
		s.yIndexMode = strings.ToLower(strings.TrimSpace(s.cfg.YIndexMode))
	}
	if s.yIndexMaxErr <= 0 {
		if s.cfg != nil && s.cfg.YIndexMaxErr > 0 {
			s.yIndexMaxErr = s.cfg.YIndexMaxErr
		} else {
			s.yIndexMaxErr = defaultYIndexMaxError
		}
	}
	if s.yIndexWindow <= 0 {
		if s.cfg != nil && s.cfg.YIndexWindow > 0 {
			s.yIndexWindow = s.cfg.YIndexWindow
		} else {
			s.yIndexWindow = defaultYIndexWindow
		}
	}
	adaptive := true
	if s.cfg != nil {
		adaptive = s.cfg.YIndexAdaptiveEpsilon
	}
	if ds.YIndexAdaptiveSet {
		adaptive = ds.YIndexAdaptive
	}
	if viper.IsSet("WARP_Y_INDEX_ADAPTIVE_EPSILON") && s.cfg != nil {
		adaptive = s.cfg.YIndexAdaptiveEpsilon
	}
	s.yIndexAdaptive = adaptive
	if ds.PQ.Enabled {
		snapshot := PQSnapshot{
			Dims:        ds.PQ.Dims,
			M:           ds.PQ.M,
			K:           ds.PQ.K,
			SubDims:     ds.PQ.SubDims,
			UseRotation: ds.PQ.UseRotation,
			Codebooks:   ds.PQ.Codebooks,
			Rotation:    ds.PQ.Rotation,
		}
		cacheCapacity := 0
		if s.cfg != nil {
			cacheCapacity = s.cfg.PQCacheCapacity
		}
		if ref, err := newPQRefinerFromSnapshot(snapshot, cacheCapacity); err == nil {
			s.pqRefiner = ref
			s.pqCodes = ds.PQ.Codes
		} else {
			logging.Logger.Sugar().Warnf("warpstore PQ restore failed: %v", err)
		}
	}
	s.tauAlpha = clampTauAlpha(float32(s.cfg.TauAlpha))
	if viper.IsSet("WARP_TAU_ADAPTIVE") {
		s.tauAdaptive = s.cfg.TauAdaptive
	}
	gpuEnabled := envBoolDefault("CUDA_ENABLED", ds.UseMemvid) || envBoolDefault("VULKAN_ENABLED", false)
	if accel := strings.ToLower(strings.TrimSpace(viper.GetString("MEMVID_HWACCEL"))); accel == "vulkan" || accel == "cuda" {
		gpuEnabled = true
	}
	s.gpuEnabled = gpuEnabled
	s.initGPUScratchPool()
	s.SetEnergyProfile(s.cfg.Energy)
	s.signalsTTL = s.cfg.GPUSignalTTL
	s.clusterAlertPct = s.cfg.IVFClusterAlertPct
	if s.clusterAlertPct <= 0 {
		s.clusterAlertPct = 0.05
	}
	s.clusterAlertTop = s.cfg.IVFClusterAlertTop
	if s.clusterAlertTop <= 0 {
		s.clusterAlertTop = 3
	}
	s.energySignals.Store(energy.Signals{})
	if ds.RefineThreshold > 0 {
		s.refineThreshold = ds.RefineThreshold
	}
	if s.rawVectorsPath != "" && s.rawVectorCount > 0 && s.rawVectorDims > 0 {
		if s.rawVectorsHash != "" {
			if hash, err := computeFileHash(s.rawVectorsPath); err != nil {
				return nil, fmt.Errorf("warpstore: raw vector hash compute failed: %w", err)
			} else if hash != s.rawVectorsHash {
				return nil, fmt.Errorf("warpstore: raw vector hash mismatch for %s", s.rawVectorsPath)
			}
		}
		mapped, err := openMappedRawVectors(s.rawVectorsPath, s.rawVectorCount, s.rawVectorDims)
		if err != nil {
			logging.Logger.Sugar().Warnw("warpstore: raw vectors unavailable", "path", s.rawVectorsPath, "error", err)
			s.rawVectorsPath = ""
			s.rawVectorsHash = ""
			s.rawVectorCount = 0
			s.rawVectorDims = 0
		} else {
			s.rawVectors = mapped
		}
	}
	if len(ds.Cbcr) == len(ds.IndexY) && len(ds.Cbcr) > 0 {
		s.cbcrLocal = ds.Cbcr
	}
	if len(s.residuals) != len(ds.IndexY) {
		s.residuals = nil
	}
	fallbackCfg := DefaultConfig()
	if s.cfg == nil {
		s.cfg = fallbackCfg
	}
	if ds.CandidateInflate == 0 {
		candidateMultiplier := fallbackCfg.CandidateMultiplier
		if s.cfg != nil && s.cfg.CandidateMultiplier > 0 {
			candidateMultiplier = s.cfg.CandidateMultiplier
		}
		s.candidateInflate = candidateMultiplier
	}
	if ds.TauScale == 0 {
		tauScale := fallbackCfg.TauScale
		if s.cfg != nil && s.cfg.TauScale > 0 {
			tauScale = s.cfg.TauScale
		}
		s.tauScale = float32(tauScale)
	}
	if ds.TauFloor == 0 {
		tauFloor := fallbackCfg.TauFloor
		if s.cfg != nil && s.cfg.TauFloor > 0 {
			tauFloor = s.cfg.TauFloor
		}
		s.tauFloor = float32(tauFloor)
	}
	if s.lastTau == 0 {
		s.lastTau = s.refineThreshold
	}
	ids := make([]int, len(ds.IndexY))
	for i := range ids {
		ids[i] = i
	}
	s.tree = contexttree.BuildTree(ids, ds.IndexY)
	// Optional: attach a Redis-backed cache for summaries/leaves
	s.attachContextCacheFromEnv()
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := verifyIndexSnapshot(s.indexPath, s.indexHash, len(ds.IndexY)); err != nil {
		return nil, err
	}
	if ds.SegmentHash != "" && ds.Segments != "" {
		hash, err := computeSegmentHash(ds.Segments)
		if err != nil {
			return nil, err
		}
		if hash != ds.SegmentHash {
			return nil, fmt.Errorf("warpstore: segment parity mismatch for %s", ds.Segments)
		}
	}
	if s.videoPath != "" && s.videoHash != "" {
		if hash, err := computeFileHash(s.videoPath); err != nil {
			return nil, err
		} else if hash != s.videoHash {
			return nil, fmt.Errorf("warpstore: video hash mismatch for %s", s.videoPath)
		}
	}
	if len(s.cbcrQuant) == 0 && s.cbcrLocal == nil {
		return nil, errors.New("warpstore: no residual data available after load")
	}
	s.rebuildSortedIndex()
	s.initYIndex(yIndexConfig{
		Mode:     s.yIndexMode,
		NList:    s.yIndexNList,
		NProbe:   s.yIndexNProbe,
		MaxErr:   s.yIndexMaxErr,
		Window:   s.yIndexWindow,
		Adaptive: s.yIndexAdaptive,
	})
	s.strategies = newRefinementStrategies(s)
	{
		vectors := s.exportApproxEmbeddings()
		s.rebuildStreamingPCAFromVectors(vectors)
	}
	s.startPCAMonitor()
	s.startEnergySampler()
	return s, nil
}

// attachContextCacheFromEnv wires a Redis read-through cache into the
// context tree when enabled via environment variables.
func (s *Store) attachContextCacheFromEnv() {
	if s == nil || s.tree == nil {
		return
	}
	if viper.GetString("CTX_CACHE_REDIS") != "1" {
		return
	}
	host := viper.GetString("REDIS_RS_HOST")
	if host == "" {
		host = viper.GetString("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := viper.GetString("REDIS_RS_PORT")
	if port == "" {
		port = viper.GetString("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	addr := host + ":" + port
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: viper.GetString("REDIS_PASSWORD"), PoolSize: config.RedisPoolSize(), PoolTimeout: config.RedisPoolTimeout()})
	ttl := time.Duration(0)
	if v := viper.GetString("CTX_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}
	cache := contexttree.NewRedisCache(rdb, "ctx:", ttl)
	s.tree.WithCache(cache)
	if viper.GetString("CTX_CACHE_WARM") == "1" {
		s.tree.WarmCache()
	}
}

// decodeVector reconstructs the embedding at id.
func (s *Store) decodeVector(id int) ([]float32, error) {
	if s == nil {
		return nil, ErrNilStore
	}
	if id < 0 || id >= len(s.indexY) {
		return nil, fmt.Errorf("%w: %d", ErrVectorOutOfRange, id)
	}
	if len(s.mean) == 0 {
		return nil, ErrVectorUnavailable
	}
	pair, err := s.getCbCr(id)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrVectorUnavailable, err)
	}
	y := float64(s.indexY[id])
	cb := float64(pair[0])
	cr := float64(pair[1])
	out := make([]float32, len(s.mean))
	for j := range out {
		val := s.mean[j]
		if j < len(s.u1) {
			val += y * s.u1[j]
		}
		if j < len(s.u2) {
			val += cb * s.u2[j]
		}
		if j < len(s.u3) {
			val += cr * s.u3[j]
		}
		out[j] = float32(val)
	}
	return out, nil
}

// GetVector reconstructs the approximate embedding for docID.
// The returned slice is owned by the caller and can be modified freely.
func (s *Store) GetVector(id int) ([]float32, error) {
	return s.decodeVector(id)
}

// Decode reconstructs the embedding at id for legacy callers.
func (s *Store) Decode(id int) []float32 {
	vec, err := s.decodeVector(id)
	if err != nil {
		return nil
	}
	return vec
}

// MemvidEnabled reports whether the store successfully persisted residuals in
// the memvid backend.
func (s *Store) MemvidEnabled() bool {
	return s != nil && s.memvidUsed && s.memvid != nil
}

// MemvidError returns the last memvid-related error recorded during build or
// load.
func (s *Store) MemvidError() error {
	if s == nil {
		return errors.New("warpstore: nil store")
	}
	return s.memvidError
}

// HasAVQ returns whether AVQ data is present (required for three-stage refinement).
func (s *Store) HasAVQ() bool {
	if s == nil {
		return false
	}
	s.avqMu.RLock()
	defer s.avqMu.RUnlock()
	return len(s.avqCodes) > 0 && len(s.avqMean) > 0 && len(s.avqScale) > 0
}

// HasRawVectors reports whether full-precision embeddings were persisted alongside the store.
func (s *Store) HasRawVectors() bool {
	if s == nil || s.rawVectors == nil {
		return false
	}
	return s.rawVectorCount > 0 && s.rawVectorDims > 0
}

func (s *Store) ensureStrategies() {
	if s == nil {
		return
	}
	if s.strategies == nil {
		s.strategies = newRefinementStrategies(s)
	}
}

func writeIndexSnapshot(path string, values []float32) (string, error) {
	if path == "" {
		return "", nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = f.Close()
	}()
	hash := sha256.New()
	buf := make([]byte, 4)
	for _, v := range values {
		binary.LittleEndian.PutUint32(buf, math.Float32bits(v))
		if _, err := f.Write(buf); err != nil {
			return "", err
		}
		if _, err := hash.Write(buf); err != nil {
			return "", err
		}
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if err := os.WriteFile(path+".sha256", []byte(sum), 0o600); err != nil {
		return "", err
	}
	return sum, nil
}

func verifyIndexSnapshot(path, expectedHash string, expectedCount int) error {
	if path == "" || expectedHash == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	reader := bufio.NewReader(f)
	hash := sha256.New()
	buf := make([]byte, 4)
	count := 0
	for {
		if _, err := io.ReadFull(reader, buf); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("warpstore: index snapshot truncated: %w", err)
			}
			return err
		}
		count++
		if _, err := hash.Write(buf); err != nil {
			return err
		}
	}
	if expectedCount >= 0 && count != expectedCount {
		return fmt.Errorf("warpstore: index snapshot entries mismatch: got %d expected %d", count, expectedCount)
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if sum != expectedHash {
		return fmt.Errorf("warpstore: index snapshot hash mismatch: got %s expected %s", sum, expectedHash)
	}
	if data, err := os.ReadFile(path + ".sha256"); err == nil {
		if strings.TrimSpace(string(data)) != sum {
			return fmt.Errorf("warpstore: index snapshot hash file mismatch for %s", path)
		}
	}
	return nil
}

func computeSegmentHash(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	hash := sha256.New()
	buf := make([]byte, 32*1024)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if _, err := hash.Write([]byte(entry.Name())); err != nil {
			return "", err
		}
		file := filepath.Join(dir, entry.Name())
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		for {
			n, err := f.Read(buf)
			if n > 0 {
				if _, werr := hash.Write(buf[:n]); werr != nil {
					_ = f.Close()
					return "", werr
				}
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				_ = f.Close()
				return "", err
			}
		}
		if err := f.Close(); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func encodeResidual(pair [2]float32) []byte {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint32(buf[0:4], math.Float32bits(pair[0]))
	binary.LittleEndian.PutUint32(buf[4:8], math.Float32bits(pair[1]))
	return buf
}

func decodeResidual(data []byte) ([2]float32, error) {
	if len(data) < 8 {
		return [2]float32{}, errors.New("warpstore: residual payload too short")
	}
	cb := math.Float32frombits(binary.LittleEndian.Uint32(data[0:4]))
	cr := math.Float32frombits(binary.LittleEndian.Uint32(data[4:8]))
	return [2]float32{cb, cr}, nil
}

// initThreeStageRefiner initializes the three-stage refiner with AVQ data.
// Phase 5.7: Store integration
func (s *Store) initThreeStageRefiner() error {
	// Validate AVQ data availability and consistency
	s.avqMu.RLock()
	if len(s.avqCodes) == 0 || len(s.avqMean) == 0 || len(s.avqScale) == 0 {
		s.avqMu.RUnlock()
		return fmt.Errorf("AVQ data not available (codes=%d, mean=%d, scale=%d)",
			len(s.avqCodes), len(s.avqMean), len(s.avqScale))
	}

	// Validate dimensions match
	expectedDims := len(s.avqMean)
	if len(s.avqScale) != expectedDims {
		s.avqMu.RUnlock()
		return fmt.Errorf("AVQ dimension mismatch: mean=%d, scale=%d", len(s.avqMean), len(s.avqScale))
	}

	// Validate each code has correct dimensions
	for i, code := range s.avqCodes {
		if len(code) != expectedDims {
			s.avqMu.RUnlock()
			return fmt.Errorf("AVQ code[%d] dimension mismatch: got %d, expected %d", i, len(code), expectedDims)
		}
	}

	// Copy AVQ data for safe access (avoid holding lock during refiner creation)
	avqCodes := make([][]uint8, len(s.avqCodes))
	for i := range s.avqCodes {
		avqCodes[i] = append([]uint8(nil), s.avqCodes[i]...)
	}
	avqMean := append([]float32(nil), s.avqMean...)
	avqScale := append([]float32(nil), s.avqScale...)
	s.avqMu.RUnlock()

	// Use centralized config for energy mode and multipliers (Phase 5.7.4)
	energyModeStr := s.cfg.Energy.String()

	// Create AVQ refiner with copied AVQ data
	avqRefiner, err := query.NewAVQRefiner(avqCodes, avqMean, avqScale)
	if err != nil {
		return fmt.Errorf("failed to create AVQ refiner: %w", err)
	}

	// Create three-stage refiner with config multipliers
	threeStageOpts := query.ThreeStageOptions{
		HybridRefiner: s.hybridRefiner,
		AVQRefiner:    avqRefiner,
		EnergyMode:    energyModeStr,
		M1Multiplier:  s.cfg.ThreeStageM1,
		M2Multiplier:  s.cfg.ThreeStageM2,
	}

	// Environment variables can still override config (for testing/debugging)
	if m1Str := viper.GetString("WARP_THREESTAGE_M1"); m1Str != "" {
		if m1, err := strconv.ParseFloat(m1Str, 64); err == nil && m1 >= 1.0 && m1 <= 10.0 {
			threeStageOpts.M1Multiplier = m1
		}
	}
	if m2Str := viper.GetString("WARP_THREESTAGE_M2"); m2Str != "" {
		if m2, err := strconv.ParseFloat(m2Str, 64); err == nil && m2 >= 1.0 && m2 <= 10.0 {
			threeStageOpts.M2Multiplier = m2
		}
	}

	threeStageRefiner, err := query.NewThreeStageRefiner(threeStageOpts)
	if err != nil {
		return fmt.Errorf("failed to create three-stage refiner: %w", err)
	}

	s.threeStageRefiner = threeStageRefiner
	logging.Logger.Sugar().Infof("Three-stage refiner initialized (energy mode: %s)", energyModeStr)
	return nil
}
