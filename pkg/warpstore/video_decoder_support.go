package warpstore

import (
	"context"
	"strings"

	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/video"
)

func (s *Store) decodeCbCr(ctx context.Context, ids []int) (map[int][2]float32, string, error) {
	decoder := s.selectVideoDecoder()
	pairs, err := decoder.Decode(ctx, ids)
	return pairs, decoder.Mode(), err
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
