// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

type verificationState struct {
	mu             sync.Mutex
	baselineMin    int
	baselineTau    float64
	currentTau     float64
	minTau         float64
	maxTau         float64
	adjustStep     float64
	lowStreak      int
	highStreak     int
	lowTrigger     int
	highTrigger    int
	lastCandidates uint32
	lastTau        float64
	tauSeen        bool
	fallback       bool
}

func newVerificationState() *verificationState {
	baseMin := getIntEnv("WARP_MIN_RESULTS", 0)
	baseTau := getFloatEnv("WARP_REFINE_THRESHOLD", 0.0)
	adjust := getFloatEnv("WARP_TAU_ADJUST_STEP", 0.015)
	if adjust <= 0 {
		adjust = 0.015
	}
	lowTrig := getIntEnv("WARP_ADAPT_LOW_STREAK", 2)
	if lowTrig < 1 {
		lowTrig = 1
	}
	highTrig := getIntEnv("WARP_ADAPT_HIGH_STREAK", 4)
	if highTrig < 1 {
		highTrig = 1
	}
	minTau := baseTau - 3*adjust
	if minTau < 0.02 {
		minTau = 0.02
	}
	maxTau := baseTau + 2*adjust
	if maxTau <= 0 {
		maxTau = baseTau
	}
	return &verificationState{
		baselineMin: baseMin,
		baselineTau: baseTau,
		currentTau:  baseTau,
		minTau:      minTau,
		maxTau:      maxTau,
		adjustStep:  adjust,
		lowTrigger:  lowTrig,
		highTrigger: highTrig,
	}
}

func (v *verificationState) observeRetrieval(hint *pb.EnergyHint) {
	if v == nil || hint == nil {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lastCandidates = hint.GetRefinement()
	tau := parseTau(hint.GetDetail())
	if math.IsNaN(tau) {
		return
	}
	v.lastTau = tau
	if !v.tauSeen || v.currentTau == 0 {
		v.currentTau = tau
	}
	if v.baselineTau <= 0 {
		v.baselineTau = tau
	}
	if v.maxTau <= 0 {
		v.maxTau = v.baselineTau + 2*v.adjustStep
	}
	v.tauSeen = true
}

func (v *verificationState) record(resultCount int) {
	if v == nil {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	threshold := selfVerifyMinResults()
	if threshold < 1 {
		threshold = 1
	}
	if resultCount < threshold {
		v.lowStreak++
		v.highStreak = 0
		v.setFallbackLocked(true, threshold)
		if v.lowStreak >= v.lowTrigger {
			v.lowStreak = 0
			direction := -1
			if v.lastCandidates > uint32(threshold*2) {
				direction = 1
			}
			v.adjustTauLocked(direction)
		}
		return
	}
	v.lowStreak = 0
	v.setFallbackLocked(false, v.baselineMin)
	if resultCount >= threshold+1 {
		v.highStreak++
		if v.highStreak >= v.highTrigger {
			v.highStreak = 0
			v.adjustTauLocked(0)
		}
	} else {
		v.highStreak = 0
		v.adjustTauLocked(0)
	}
}

func (v *verificationState) setFallbackLocked(enable bool, minResults int) {
	if enable {
		if minResults < 1 {
			minResults = 1
		}
		if !v.fallback {
			logging.Logger.Sugar().Infow("verification fallback enabled", "min_results", minResults, "candidates", v.lastCandidates)
		}
		_ = os.Setenv("WARP_FALLBACK_REDIS", "1")
		_ = os.Setenv("WARP_MIN_RESULTS", strconv.Itoa(minResults))
		v.fallback = true
		return
	}
	if v.fallback {
		logging.Logger.Sugar().Infow("verification fallback cleared")
	}
	if v.baselineMin > 0 {
		_ = os.Setenv("WARP_MIN_RESULTS", strconv.Itoa(v.baselineMin))
	} else {
		_ = os.Unsetenv("WARP_MIN_RESULTS")
	}
	_ = os.Setenv("WARP_FALLBACK_REDIS", "0")
	v.fallback = false
}

func (v *verificationState) adjustTauLocked(direction int) {
	if v.baselineTau <= 0 || v.adjustStep <= 0 {
		return
	}
	current := v.currentTau
	if current <= 0 {
		current = v.baselineTau
	}
	var target float64
	var label string
	switch {
	case direction < 0:
		target = current - v.adjustStep
		if target < v.minTau {
			target = v.minTau
		}
		label = "down"
	case direction > 0:
		target = current + v.adjustStep
		limit := v.maxTau
		if limit <= 0 {
			limit = v.baselineTau + v.adjustStep
		}
		if target > limit {
			target = limit
		}
		label = "up"
	default:
		if almostEqual(current, v.baselineTau) {
			return
		}
		if current < v.baselineTau {
			target = math.Min(v.baselineTau, current+v.adjustStep)
			label = "recover_up"
		} else {
			target = math.Max(v.baselineTau, current-v.adjustStep)
			label = "recover_down"
		}
	}
	if almostEqual(target, v.currentTau) {
		return
	}
	v.applyTauLocked(target, label)
}

func (v *verificationState) applyTauLocked(value float64, label string) {
	if value <= 0 {
		return
	}
	v.currentTau = value
	tauStr := fmt.Sprintf("%.4f", value)
	viper.Set("WARP_REFINE_THRESHOLD", tauStr)
	_ = os.Setenv("WARP_REFINE_THRESHOLD", tauStr)
	metrics.WarpTauAdjust.WithLabelValues(strings.ToLower(currentEnergyMode()), label).Inc()
	logging.Logger.Sugar().Infow("adaptive tau applied", "value", value, "label", label, "candidates", v.lastCandidates)
}

func currentEnergyMode() string {
	profile := energy.Current()
	label := profile.String()
	if label == "" {
		return "unknown"
	}
	return label
}

func parseTau(detail string) float64 {
	if detail == "" {
		return math.NaN()
	}
	tokens := strings.FieldsFunc(detail, func(r rune) bool { return r == ' ' || r == ',' })
	for _, token := range tokens {
		if strings.HasPrefix(token, "tau=") {
			val := strings.TrimPrefix(token, "tau=")
			if f, err := strconv.ParseFloat(val, 64); err == nil {
				return f
			}
		}
	}
	return math.NaN()
}

func getFloatEnv(key string, def float64) float64 {
	v := strings.TrimSpace(viper.GetString(key))
	if v == "" {
		v = strings.TrimSpace(os.Getenv(key))
	}
	if v == "" {
		return def
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return f
	}
	return def
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= 1e-4
}
