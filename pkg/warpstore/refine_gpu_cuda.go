// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_cuda || memvid_vulkan

package warpstore

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
	"github.com/spf13/viper"
)

type cudaSegments interface {
	SegmentsCUDA([]int) ([]string, error)
}

type vulkanSegments interface {
	SegmentsVulkan([]int) ([]string, error)
}

// RefineGPU re-ranks candidates using GPU-backed residual decode (CUDA or
// Vulkan). It falls back to the CPU refine path when the GPU path is
// unavailable or fails.
func (s *Store) RefineGPU(query []float32, ids []int, k int) ([]int, bool, error) {
	if s == nil {
		return nil, false, fmt.Errorf("nil store")
	}
	if k <= 0 {
		return nil, false, fmt.Errorf("invalid k")
	}
	if len(ids) == 0 {
		return nil, true, nil
	}
	if allow, reason := s.shouldUseGPU(); !allow {
		if reason == "" {
			reason = "energy_mode"
		}
		metrics.WarpGPURefineFallbacks.WithLabelValues(reason).Inc()
		out, err := s.Refine(query, ids, k)
		return out, false, err
	}
	var scratchLease *gpuScratchLease
	if lease, ok := s.acquireGPUScratch("refine_gpu"); !ok {
		metrics.WarpGPURefineFallbacks.WithLabelValues("gpu_scratch_exhausted").Inc()
		out, err := s.Refine(query, ids, k)
		return out, false, err
	} else if lease != nil {
		scratchLease = lease
		defer scratchLease.Release()
	}
	atomic.AddInt64(&s.gpuInFlight, 1)
	defer atomic.AddInt64(&s.gpuInFlight, -1)
	if s.cbcrLocal == nil && !s.memvidUsed {
		metrics.WarpGPURefineFallbacks.WithLabelValues("memvid_disabled").Inc()
		out, err := s.Refine(query, ids, k)
		return out, false, err
	}
	accelerator := strings.ToLower(strings.TrimSpace(viper.GetString("MEMVID_HWACCEL")))
	preferred := strings.ToLower(strings.TrimSpace(viper.GetString("GPU_BACKEND")))
	useVulkanFirst := accelerator == "vulkan" || preferred == "vulkan"

	var (
		backendLabel string
		fetcher      func([]int) ([]string, error)
	)

	if useVulkanFirst {
		if vulkanStore, ok := s.memvid.(vulkanSegments); ok {
			backendLabel = "vulkan"
			fetcher = vulkanStore.SegmentsVulkan
		} else if cudaStore, ok := s.memvid.(cudaSegments); ok {
			backendLabel = "cuda"
			fetcher = cudaStore.SegmentsCUDA
		}
	} else {
		if cudaStore, ok := s.memvid.(cudaSegments); ok {
			backendLabel = "cuda"
			fetcher = cudaStore.SegmentsCUDA
		} else if vulkanStore, ok := s.memvid.(vulkanSegments); ok {
			backendLabel = "vulkan"
			fetcher = vulkanStore.SegmentsVulkan
		}
	}

	if fetcher == nil {
		metrics.WarpGPURefineFallbacks.WithLabelValues("gpu_store_missing").Inc()
		out, err := s.Refine(query, ids, k)
		return out, false, err
	}

	useCb := len(s.u2) > 0
	useCr := len(s.u3) > 0
	if !useCb && !useCr {
		out, err := s.Refine(query, ids, k)
		return out, false, err
	}

	yq, cbq, crq := s.projectComponents(query)

	var (
		cbcrPairs map[int][2]float32
		fetchErr  error
	)

	if pairs, fusedIDs, used, fusedErr := s.tryNVJPEGFused(context.Background(), backendLabel, ids, fetcher, yq, cbq, crq, useCb, useCr, k); used {
		if fusedErr == nil && len(fusedIDs) > 0 {
			return fusedIDs, true, nil
		}
		cbcrPairs = pairs
		fetchErr = fusedErr
		if fusedErr != nil {
			logging.Logger.Sugar().Warnw("warpstore nvjpeg fused path fallback", "backend", backendLabel, "error", fusedErr)
			metrics.WarpGPURefineFallbacks.WithLabelValues("nvjpeg_fused_error").Inc()
		}
	}

	if cbcrPairs == nil {
		cbcrPairs, fetchErr = s.decodeResidualsWithFetcher(context.Background(), backendLabel, ids, fetcher)
	}
	if len(cbcrPairs) == 0 {
		if fetchErr != nil {
			logging.Logger.Sugar().Warnw("warpstore gpu refine fallback", "backend", backendLabel, "error", fetchErr)
			metrics.WarpGPURefineFallbacks.WithLabelValues("residual_fetch_error").Inc()
		}
		out, fallbackErr := s.Refine(query, ids, k)
		if fallbackErr != nil {
			if fetchErr != nil {
				fallbackErr = fmt.Errorf("gpu refine fallback failed (%s): %w (gpu error: %v)", backendLabel, fallbackErr, fetchErr)
			}
			return out, false, fallbackErr
		}
		if fetchErr != nil {
			return out, false, fetchErr
		}
		return out, false, nil
	}

	distances, missing := query.ComputeDistances(query.DistanceConfig{
		QueryY:       yq,
		QueryCb:      cbq,
		QueryCr:      crq,
		CandidateIDs: ids,
		IndexY:       s.indexY,
		CbCrPairs:    cbcrPairs,
		UseCb:        useCb,
		UseCr:        useCr,
	})

	if len(distances) == 0 {
		metrics.WarpGPURefineFallbacks.WithLabelValues("no_candidates").Inc()
		out, fallbackErr := s.Refine(query, ids, k)
		if fallbackErr != nil {
			if fetchErr != nil {
				fallbackErr = fmt.Errorf("gpu refine fallback failed (%s): %w (gpu error: %v)", backendLabel, fallbackErr, fetchErr)
			}
			return out, false, fallbackErr
		}
		return out, false, fetchErr
	}

	if k > len(distances) {
		k = len(distances)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = distances[i].ID
	}

	var missingErr error
	if len(missing) > 0 {
		missingErr = fmt.Errorf("warpstore: gpu residual missing for id %d", missing[0])
		if len(missing) > 1 {
			missingErr = fmt.Errorf("warpstore: gpu residual missing for %d candidates (first id %d)", len(missing), missing[0])
		}
	}

	if missingErr != nil {
		if fetchErr != nil {
			fetchErr = errors.Join(fetchErr, missingErr)
		} else {
			fetchErr = missingErr
		}
	}
	return out, true, fetchErr
}

func (s *Store) tryNVJPEGFused(ctx context.Context, backend string, ids []int, fetcher func([]int) ([]string, error), yq, cbq, crq float32, useCb, useCr bool, k int) (map[int][2]float32, []int, bool, error) {
	if s == nil || !s.nvjpegFused {
		return nil, nil, false, nil
	}
	if backend != "cuda" && backend != "vulkan" {
		return nil, nil, false, nil
	}

	if pairs, scored, qerr := s.fusedQuantisedScore(ids, yq, cbq, crq, useCb, useCr); qerr == nil && len(scored) > 0 {
		sort.Slice(scored, func(i, j int) bool { return scored[i].distance < scored[j].distance })
		if k > len(scored) {
			k = len(scored)
		}
		out := make([]int, k)
		for i := 0; i < k; i++ {
			out[i] = scored[i].id
		}
		metrics.WarpNVJPEGFusedCalls.WithLabelValues("success").Inc()
		return pairs, out, true, nil
	} else if qerr != nil {
		logging.Logger.Sugar().Debugw("warpstore quantised fused unavailable", "error", qerr)
	}

	pairs, scored, err := s.decodeResidualsAndScore(ctx, backend, ids, fetcher, yq, cbq, crq, useCb, useCr)
	if len(pairs) == 0 {
		if err != nil {
			metrics.WarpNVJPEGFusedCalls.WithLabelValues("fetch_error").Inc()
		} else {
			metrics.WarpNVJPEGFusedCalls.WithLabelValues("fetch_empty").Inc()
		}
		return pairs, nil, true, err
	}
	if len(scored) == 0 {
		metrics.WarpNVJPEGFusedCalls.WithLabelValues("no_candidates").Inc()
		return pairs, nil, true, fmt.Errorf("warpstore: nvjpeg fused decode produced no candidates")
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].distance < scored[j].distance })
	if k > len(scored) {
		k = len(scored)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = scored[i].id
	}
	status := "success"
	if err != nil {
		status = "partial"
	}
	metrics.WarpNVJPEGFusedCalls.WithLabelValues(status).Inc()
	return pairs, out, true, err
}
