// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/metrics"
)

type energySampler func() (uint64, error)

type energyMonitor struct {
	sampler  energySampler
	wrapUj   uint64
	source   string
	enabled  atomic.Bool
	reporter func(string, string, float64, time.Duration)
	once     sync.Once
}

type energySpan struct {
	monitor   *energyMonitor
	operation string
	startUj   uint64
	started   time.Time
}

const defaultEnergyWrap = 1 << 32

func newEnergyMonitor() *energyMonitor {
    enabled, origin := monitorToggle()
    if !enabled {
        return nil
    }
    sampler, source, wrap, err := buildEnergySampler()
    if err != nil {
        logging.Logger.Sugar().Warnf("memvid energy monitor disabled (%s): %v", origin, err)
        return nil
    }
	mon := &energyMonitor{
		sampler:  sampler,
		wrapUj:   wrap,
		source:   source,
		reporter: reportEnergyMetrics,
	}
	mon.enabled.Store(true)
	logging.Logger.Sugar().Infof("memvid energy monitor enabled via %s (sensor=%s, wrap=%d µJ)", origin, source, wrap)
	return mon
}

func monitorToggle() (bool, string) {
	if v, ok := parseToggle("MEMVID_ENERGY_MONITOR"); ok {
		return v, "MEMVID_ENERGY_MONITOR"
	}
	if v, ok := parseToggle("ENERGY_MONITOR_HEAVY"); ok {
		return v, "ENERGY_MONITOR_HEAVY"
	}
	return false, ""
}

func parseToggle(key string) (bool, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return false, false
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes", "on", "auto":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		logging.Logger.Sugar().Warnf("memvid energy monitor: ignoring unknown value %q for %s", raw, key)
		return false, true
	}
}

// buildRaplSampler returns an energy counter sampler based on Intel RAPL.
func buildRaplSampler() (energySampler, string, uint64, error) {
    path := strings.TrimSpace(os.Getenv("MEMVID_ENERGY_FILE"))
    if path == "" {
        paths, err := detectEnergyFiles()
        if err != nil {
            return nil, "", 0, err
        }
        path = paths[0]
    }
    if err := ensureReadable(path); err != nil {
        return nil, "", 0, err
    }
    wrap := detectWrap(path)
    sampler := func() (uint64, error) {
        data, err := os.ReadFile(path)
        if err != nil {
            return 0, err
        }
        val, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
        if err != nil {
            return 0, err
        }
        return val, nil
    }
    return sampler, path, wrap, nil
}

func detectEnergyFiles() ([]string, error) {
	matches, err := filepath.Glob("/sys/class/powercap/intel-rapl:*/energy_uj")
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, errors.New("no intel rapl energy counter found")
	}
	return matches, nil
}

func ensureReadable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

func detectWrap(path string) uint64 {
	if override := strings.TrimSpace(os.Getenv("MEMVID_ENERGY_WRAP_UJ")); override != "" {
		if v, err := strconv.ParseUint(override, 10, 64); err == nil && v > 0 {
			return v
		}
	}
	candidate := filepath.Join(filepath.Dir(path), "max_energy_range_uj")
	data, err := os.ReadFile(candidate)
	if err != nil {
		return defaultEnergyWrap
	}
	val, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || val == 0 {
		return defaultEnergyWrap
	}
	return val
}

// buildEnergySampler selects the energy source based on MEMVID_ENERGY_SOURCE.
// Supported values: rapl|nvml|levelzero|auto (default: auto -> rapl, then nvml, then levelzero).
func buildEnergySampler() (energySampler, string, uint64, error) {
    src := strings.ToLower(strings.TrimSpace(os.Getenv("MEMVID_ENERGY_SOURCE")))
    if src == "" || src == "auto" {
        // Prefer RAPL (present today); fall back to NVML, then Level Zero.
        if s, path, wrap, err := buildRaplSampler(); err == nil {
            return s, "rapl:" + path, wrap, nil
        }
        if s, tag, wrap, err := buildNVMLSampler(); err == nil {
            return s, "nvml:" + tag, wrap, nil
        }
        if s, tag, wrap, err := buildLevelZeroSampler(); err == nil {
            return s, "levelzero:" + tag, wrap, nil
        }
        return nil, "", 0, fmt.Errorf("no energy source available (auto)")
    }
    switch src {
    case "rapl":
        s, path, wrap, err := buildRaplSampler()
        if err != nil { return nil, "", 0, err }
        return s, "rapl:" + path, wrap, nil
    case "nvml":
        s, tag, wrap, err := buildNVMLSampler()
        if err != nil { return nil, "", 0, err }
        return s, "nvml:" + tag, wrap, nil
    case "levelzero", "level_zero", "l0":
        s, tag, wrap, err := buildLevelZeroSampler()
        if err != nil { return nil, "", 0, err }
        return s, "levelzero:" + tag, wrap, nil
    default:
        return nil, "", 0, fmt.Errorf("unknown MEMVID_ENERGY_SOURCE=%s", src)
    }
}


func (m *energyMonitor) begin(op string) *energySpan {
	if m == nil || !m.enabled.Load() {
		return nil
	}
	start, err := m.sampler()
	if err != nil {
		m.disable(err)
		return nil
	}
	return &energySpan{monitor: m, operation: op, startUj: start, started: time.Now()}
}

func (m *energyMonitor) disable(err error) {
	if m == nil {
		return
	}
	m.enabled.Store(false)
	m.once.Do(func() {
		logging.Logger.Sugar().Warnf("memvid energy monitor disabled: %v", err)
	})
}

func (s *energySpan) end(status string) {
	if s == nil || s.monitor == nil || !s.monitor.enabled.Load() {
		return
	}
	end, err := s.monitor.sampler()
	if err != nil {
		s.monitor.disable(err)
		return
	}
	diff := end - s.startUj
	if end < s.startUj {
		wrap := s.monitor.wrapUj
		if wrap == 0 {
			wrap = defaultEnergyWrap
		}
		diff = (wrap - s.startUj) + end
	}
	energyJ := float64(diff) / 1_000_000.0
	dur := time.Since(s.started)
	if s.monitor.reporter != nil {
		s.monitor.reporter(s.operation, status, energyJ, dur)
	}
}

func reportEnergyMetrics(operation, status string, energyJ float64, dur time.Duration) {
	metrics.MemvidOperationEnergy.WithLabelValues(operation, status).Observe(energyJ)
	metrics.MemvidOperationDuration.WithLabelValues(operation, status).Observe(dur.Seconds())
	logging.Logger.Sugar().Debugw(
		"memvid energy sample",
		"operation", operation,
		"status", status,
		"joules", energyJ,
		"duration_s", dur.Seconds(),
	)
}

func newEnergyMonitorWithSampler(s energySampler, wrap uint64, reporter func(string, string, float64, time.Duration)) *energyMonitor {
	mon := &energyMonitor{
		sampler:  s,
		wrapUj:   wrap,
		reporter: reporter,
	}
	if wrap == 0 {
		mon.wrapUj = defaultEnergyWrap
	}
	mon.enabled.Store(true)
	return mon
}
