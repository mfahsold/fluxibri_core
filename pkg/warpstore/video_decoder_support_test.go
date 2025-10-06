package warpstore

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

type stubMemvid struct {
	allowCUDA   bool
	allowVulkan bool
}

func (m *stubMemvid) Build() error                { return nil }
func (m *stubMemvid) Load() error                 { return nil }
func (m *stubMemvid) Loaded() bool                { return true }
func (m *stubMemvid) Segment(idx int) string      { return "" }
func (m *stubMemvid) Segments(ids []int) []string { return make([]string, len(ids)) }
func (m *stubMemvid) SegmentsCUDA(ids []int) ([]string, error) {
	if !m.allowCUDA {
		return nil, fmt.Errorf("cuda disabled")
	}
	return make([]string, len(ids)), nil
}
func (m *stubMemvid) SegmentsVulkan(ids []int) ([]string, error) {
	if !m.allowVulkan {
		return nil, fmt.Errorf("vulkan disabled")
	}
	return make([]string, len(ids)), nil
}

func TestSelectVideoDecoderPrefersGPUWhenEnabled(t *testing.T) {
	store := &Store{
		memvidUsed: true,
		memvid:     &stubMemvid{allowCUDA: true},
		gpuEnabled: true,
		cfg:        &Config{PreferredGPUDecode: "cuda"},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cuda", decoder.Mode())
}

func TestSelectVideoDecoderHonoursForceCPU(t *testing.T) {
	store := &Store{
		memvidUsed: true,
		memvid:     &stubMemvid{allowCUDA: true},
		gpuEnabled: true,
		cfg:        &Config{ForceCPUDecode: true},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cpu", decoder.Mode())
}

func TestSelectVideoDecoderDisablesGPUInEcoMode(t *testing.T) {
	store := &Store{
		memvidUsed: true,
		memvid:     &stubMemvid{allowCUDA: true},
		gpuEnabled: true,
		cfg:        &Config{PreferredGPUDecode: "cuda"},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Eco))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cpu", decoder.Mode())
}
