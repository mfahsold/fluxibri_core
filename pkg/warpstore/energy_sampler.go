// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mindprince/gonvml"
)

func (s *Store) startEnergySampler() {
	if s == nil {
		return
	}
	if !s.gpuEnabled || !s.memvidUsed || !envBoolDefault("WARP_GPU_SIGNALS_ENABLED", true) {
		return
	}
	s.gpuSamplerOnce.Do(func() {
		sampler, err := newNVMLSampler(parseEnvInt("WARP_GPU_DEVICE_INDEX", 0))
		if err != nil {
			logging.Logger.Sugar().Debugw("warpstore: NVML sampler disabled", "error", err)
			return
		}
		interval := parseEnvDuration("WARP_GPU_SIGNALS_INTERVAL", 2*time.Second)
		if interval <= 0 {
			interval = 2 * time.Second
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.gpuSamplerCancel = cancel
		go sampler.run(ctx, interval, s)
	})
}

func (s *Store) stopEnergySampler() {
	if s == nil {
		return
	}
	if cancel := s.gpuSamplerCancel; cancel != nil {
		cancel()
	}
}

type nvmlSampler struct {
	device gonvml.Device
}

func newNVMLSampler(index int) (*nvmlSampler, error) {
	if err := gonvml.Initialize(); err != nil {
		return nil, err
	}
	dev, err := gonvml.DeviceHandleByIndex(uint(index))
	if err != nil {
		return nil, err
	}
	return &nvmlSampler{device: dev}, nil
}

func (s *nvmlSampler) run(ctx context.Context, interval time.Duration, store *Store) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			signals, err := s.sample()
			if err != nil {
				logging.Logger.Sugar().Debugw("warpstore: GPU sampler read failed", "error", err)
				continue
			}
			signals.PendingGPURefines = atomic.LoadInt64(&store.gpuInFlight)
			if store.cfg != nil && store.cfg.GPUMaxInFlight > 0 {
				signals.AvailableGPURefines = int64(store.cfg.GPUMaxInFlight)
			}
			signals.SystemLoadRatio = systemLoadRatio()
			store.UpdateEnergySignals(signals)
		}
	}
}

func (s *nvmlSampler) sample() (energy.Signals, error) {
	gpu, mem, err := s.device.UtilizationRates()
	if err != nil {
		return energy.Signals{}, err
	}
	powerMw, err := s.device.PowerUsage()
	if err != nil {
		return energy.Signals{}, err
	}
	return energy.Signals{
		Timestamp:         time.Now(),
		GPUUtilisation:    float64(gpu) / 100,
		MemoryUtilisation: float64(mem) / 100,
		GPUPowerWatts:     float64(powerMw) / 1000,
	}, nil
}

func systemLoadRatio() float64 {
	file, err := os.Open("/proc/loadavg")
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()

	reader := bufio.NewReader(file)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return 0
	}
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0
	}
	load, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	cpus := float64(runtime.NumCPU())
	if cpus <= 0 {
		cpus = 1
	}
	ratio := load / cpus
	if math.IsNaN(ratio) || ratio < 0 {
		return 0
	}
	return ratio
}
