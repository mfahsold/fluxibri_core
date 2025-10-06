package warpstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/video"
)

func (s *Store) decodeCbCr(ctx context.Context, ids []int) (map[int][2]float32, string, error) {
	decoder := s.selectVideoDecoder()
	pairs, err := decoder.Decode(ctx, ids)
	mode := decoder.Mode()
	if err == nil {
		return pairs, mode, nil
	}

	if mode != "cpu" {
		logging.Logger.Sugar().Warnw("warpstore: gpu residual decode failed, falling back to cpu",
			"mode", mode,
			"error", err,
		)
		fallbackPairs, cpuErr := s.decodeResidualsWithFetcher(ctx, "cpu", ids, nil)
		if cpuErr == nil {
			return fallbackPairs, "cpu", nil
		}
		logging.Logger.Sugar().Errorw("warpstore: cpu fallback after gpu residual decode failed",
			"mode", mode,
			"gpu_error", err,
			"cpu_error", cpuErr,
		)
		return nil, mode, fmt.Errorf("gpu decode failed (%s): %w (cpu fallback error: %v)", mode, err, cpuErr)
	}

	return pairs, mode, err
}

func (s *Store) selectVideoDecoder() video.Decoder {
	options := video.Options{
		CPUDecode: func(ctx context.Context, ids []int) (map[int][2]float32, error) {
			return s.decodeResidualsWithFetcher(ctx, "cpu", ids, nil)
		},
	}

	if s == nil {
		return video.Select(options)
	}

	// honour config overrides
	forceCPU := false
	preferred := ""
	if s.cfg != nil {
		forceCPU = s.cfg.ForceCPUDecode
		preferred = s.cfg.PreferredGPUDecode
	}
	if !forceCPU {
		forceCPU = viper.GetBool("WARP_FORCE_CPU_DECODE")
	}
	if preferred == "" {
		preferred = strings.ToLower(viper.GetString("WARP_GPU_DECODER"))
	}
	if preferred == "" && s != nil && s.cfg != nil {
		switch strings.ToLower(s.cfg.GPUProfile) {
		case "adreno":
			preferred = "vulkan"
		case "cuda", "nvidia":
			preferred = "cuda"
		}
	}

	options.ForceCPU = forceCPU
	options.Preferred = preferred

	if gpuOptions := s.availableGPUDecoders(); len(gpuOptions) > 0 {
		options.GPUDecodes = gpuOptions
	}

	return video.Select(options)
}

func (s *Store) availableGPUDecoders() map[string]video.DecodeFunc {
	if s == nil {
		return nil
	}
	if !s.currentEnergyProfile().ShouldUseGPU(s.gpuEnabled && s.memvidUsed && s.memvid != nil) {
		return nil
	}
	if !s.gpuEnabled || !s.memvidUsed || s.memvid == nil {
		return nil
	}
	decoders := make(map[string]video.DecodeFunc)

	if fn := s.cudaDecodeFunc(); fn != nil {
		decoders["cuda"] = fn
	}
	if fn := s.vulkanDecodeFunc(); fn != nil {
		decoders["vulkan"] = fn
	}
	return decoders
}

func (s *Store) cudaDecodeFunc() video.DecodeFunc {
	type cudaSegments interface {
		SegmentsCUDA([]int) ([]string, error)
	}
	cudaStore, ok := s.memvid.(cudaSegments)
	if !ok {
		return nil
	}
	return func(ctx context.Context, ids []int) (map[int][2]float32, error) {
		return s.decodeResidualsWithFetcher(ctx, "cuda", ids, func(batch []int) ([]string, error) {
			return cudaStore.SegmentsCUDA(batch)
		})
	}
}

func (s *Store) vulkanDecodeFunc() video.DecodeFunc {
	type vulkanSegments interface {
		SegmentsVulkan([]int) ([]string, error)
	}
	vulkanStore, ok := s.memvid.(vulkanSegments)
	if !ok {
		return nil
	}
	return func(ctx context.Context, ids []int) (map[int][2]float32, error) {
		return s.decodeResidualsWithFetcher(ctx, "vulkan", ids, func(batch []int) ([]string, error) {
			return vulkanStore.SegmentsVulkan(batch)
		})
	}
}
