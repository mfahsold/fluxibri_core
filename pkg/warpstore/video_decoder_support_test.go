package warpstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

type stubMemvid struct {
	allowCUDA   bool
	allowVulkan bool
	failVulkan  bool
	segments    map[int][2]float32

	cpuCalls    int
	cudaCalls   int
	vulkanCalls int
}

func newStubMemvid() *stubMemvid {
	return &stubMemvid{
		allowVulkan: true,
		segments:    make(map[int][2]float32),
	}
}

func (m *stubMemvid) Build() error           { return nil }
func (m *stubMemvid) Load() error            { return nil }
func (m *stubMemvid) Loaded() bool           { return true }
func (m *stubMemvid) Segment(idx int) string { return "" }
func (m *stubMemvid) Segments(ids []int) []string {
	m.cpuCalls++
	return m.encodeSegments(ids)
}

func (m *stubMemvid) SegmentsCUDA(ids []int) ([]string, error) {
	if !m.allowCUDA {
		return nil, errDisabled("cuda")
	}
	m.cudaCalls++
	return m.encodeSegments(ids), nil
}

func (m *stubMemvid) SegmentsVulkan(ids []int) ([]string, error) {
	if !m.allowVulkan {
		return nil, errDisabled("vulkan")
	}
	m.vulkanCalls++
	if m.failVulkan {
		return nil, errDecode("vulkan")
	}
	return m.encodeSegments(ids), nil
}

func (m *stubMemvid) encodeSegments(ids []int) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(encodeResidual(m.segments[id]))
	}
	return out
}

func errDisabled(backend string) error {
	return &stubError{msg: backend + " disabled"}
}

func errDecode(backend string) error {
	return &stubError{msg: backend + " decode failed"}
}

type stubError struct{ msg string }

func (e *stubError) Error() string { return e.msg }

func TestSelectVideoDecoderPrefersGPUWhenEnabled(t *testing.T) {
	mem := newStubMemvid()
	mem.allowCUDA = true

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{PreferredGPUDecode: "cuda"},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cuda", decoder.Mode())
}

func TestSelectVideoDecoderHonoursForceCPU(t *testing.T) {
	mem := newStubMemvid()
	mem.allowCUDA = true

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{ForceCPUDecode: true},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cpu", decoder.Mode())
}

func TestSelectVideoDecoderDisablesGPUInEcoMode(t *testing.T) {
	mem := newStubMemvid()
	mem.allowCUDA = true

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{PreferredGPUDecode: "cuda"},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Eco))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "cpu", decoder.Mode())
}

func TestSelectVideoDecoderProfileAdrenoDefaultsToVulkan(t *testing.T) {
	mem := newStubMemvid()

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{GPUProfile: "adreno"},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	decoder := store.selectVideoDecoder()
	require.Equal(t, "vulkan", decoder.Mode())
}

func TestDecodeCbCrUsesVulkanForAdrenoProfile(t *testing.T) {
	mem := newStubMemvid()
	mem.allowVulkan = true
	mem.segments[1] = [2]float32{1.5, -0.5}

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{GPUProfile: "adreno"},
		indexY:     make([]float32, 3),
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	pairs, mode, err := store.decodeCbCr(context.Background(), []int{1})
	require.NoError(t, err)
	require.Equal(t, "vulkan", mode)
	require.Equal(t, [2]float32{1.5, -0.5}, pairs[1])
	require.Equal(t, 1, mem.vulkanCalls)
	require.Equal(t, 0, mem.cpuCalls)
}

func TestDecodeCbCrFallsBackToCPUWhenVulkanFails(t *testing.T) {
	mem := newStubMemvid()
	mem.allowVulkan = true
	mem.failVulkan = true
	mem.segments[2] = [2]float32{0.25, 0.75}

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		cfg:        &Config{GPUProfile: "adreno"},
		indexY:     make([]float32, 4),
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Performance))

	pairs, mode, err := store.decodeCbCr(context.Background(), []int{2})
	require.NoError(t, err)
	require.Equal(t, "cpu", mode)
	require.Equal(t, [2]float32{0.25, 0.75}, pairs[2])
	require.Equal(t, 1, mem.vulkanCalls)
	require.Equal(t, 1, mem.cpuCalls)
}
