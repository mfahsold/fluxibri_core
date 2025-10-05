// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_cuda || memvid_vulkan

package warpstore

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/spf13/viper"
)

type cudaSegments interface {
	SegmentsCUDA([]int) ([]string, error)
}

type vulkanSegments interface {
	SegmentsVulkan([]int) ([]string, error)
}

// RefineGPU re-ranks candidates using CUDA-backed residual decode. It falls
// back to the CPU refine path when the GPU path is unavailable or fails.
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
	if !s.shouldUseGPU() {
		metrics.WarpGPURefineFallbacks.WithLabelValues("energy_mode").Inc()
		out, err := s.Refine(query, ids, k)
		return out, false, err
	}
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

	cbcrPairs, fetchErr := s.decodeResidualsWithFetcher(context.Background(), backendLabel, ids, fetcher)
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

	yq, cbq, crq := s.projectComponents(query)
	type pair struct {
		id int
		d  float64
	}
	scored := make([]pair, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(s.indexY) {
			continue
		}
		dy := float64(s.indexY[id] - yq)
		d2 := dy * dy
		if residual, ok := cbcrPairs[id]; ok {
			if useCb {
				dcb := float64(residual[0] - cbq)
				d2 += dcb * dcb
			}
			if useCr {
				dcr := float64(residual[1] - crq)
				d2 += dcr * dcr
			}
		} else if fetchErr == nil {
			fetchErr = fmt.Errorf("warpstore: gpu residual missing for id %d", id)
		}
		scored = append(scored, pair{id: id, d: d2})
	}
	if len(scored) == 0 {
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

	sort.Slice(scored, func(i, j int) bool { return scored[i].d < scored[j].d })
	if k > len(scored) {
		k = len(scored)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = scored[i].id
	}
	return out, true, fetchErr
}
