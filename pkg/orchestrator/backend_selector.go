//go:build deprecated_llmd_api

// Package orchestrator implements multi-backend inference orchestration
// Reference: docs/technical/architecture/Multi_Backend_Strategy.md
package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

var (
	ErrNoBackendsDefined          = errors.New("no backends defined in config")
	ErrNoBackendsMatchConstraints = errors.New("no backends match constraints")
	ErrNoBackendsMatchRules       = errors.New("no backends match selection rules")
	ErrNoBackendsSupportFeatures  = errors.New("no backends support required features")
)

// BackendDefinition represents a single inference backend from backends.yaml
type BackendDefinition struct {
	Name        string              `yaml:"name"`
	Type        string              `yaml:"type"`
	Description string              `yaml:"description"`
	Models      []string            `yaml:"models"`
	Hardware    HardwareRequirement `yaml:"hardware"`
	Exec        ExecConfig          `yaml:"exec"`
	Metrics     PerformanceMetrics  `yaml:"metrics"`
	Features    []string            `yaml:"features,omitempty"`
	Constraints Constraints         `yaml:"constraints"`
	Priority    int                 `yaml:"priority"` // 1-10, higher = preferred
	Notes       string              `yaml:"notes,omitempty"`
}

// HardwareRequirement specifies minimum hardware needs
type HardwareRequirement struct {
	CPUCores     int      `yaml:"cpu_cores,omitempty"`
	MemoryGB     int      `yaml:"memory_gb,omitempty"`
	GPU          string   `yaml:"gpu,omitempty"` // "required", "optional", "none"
	VRAMGB       int      `yaml:"vram_gb,omitempty"`
	GPUCount     int      `yaml:"gpu_count,omitempty"`
	CUDACompute  string   `yaml:"cuda_compute,omitempty"`
	CPUFeatures  []string `yaml:"cpu_features,omitempty"`
	Interconnect string   `yaml:"interconnect,omitempty"` // "NVLink", "PCIe"
}

// ExecConfig defines how to start the backend
type ExecConfig struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
}

// PerformanceMetrics stores benchmark data for routing decisions
type PerformanceMetrics struct {
	AvgTokensPerSec  float64 `yaml:"avg_tokens_per_sec"`
	AvgLatencyMS     float64 `yaml:"avg_latency_ms"`
	EnergyPerTokenMW float64 `yaml:"energy_per_token_mw"`
}

// Constraints define operational limits
type Constraints struct {
	AirGap      bool   `yaml:"air_gap"`
	Offline     bool   `yaml:"offline"`
	License     string `yaml:"license"`
	ModelFormat string `yaml:"model_format,omitempty"`
}

// BackendRegistry holds all available backends and selection rules
type BackendRegistry struct {
	Backends       []BackendDefinition `yaml:"backends"`
	SelectionRules SelectionRules      `yaml:"selection_rules"`
	FallbackChains map[string][]string `yaml:"fallback_chains"`
	Monitoring     MonitoringConfig    `yaml:"monitoring"`
}

// SelectionRules define routing heuristics
type SelectionRules struct {
	VoiceMode         VoiceModeRule         `yaml:"voice_mode"`
	StructuredOutput  StructuredOutputRule  `yaml:"structured_output"`
	AirGap            AirGapRule            `yaml:"air_gap"`
	EnergyConstrained EnergyConstrainedRule `yaml:"energy_constrained"`
	HighThroughput    HighThroughputRule    `yaml:"high_throughput"`
	ComplexityRouting ComplexityRoutingRule `yaml:"complexity_routing"`
}

type VoiceModeRule struct {
	MaxLatencyMS      float64  `yaml:"max_latency_ms"`
	PreferredBackends []string `yaml:"preferred_backends"`
}

type StructuredOutputRule struct {
	RequiredFeatures  []string `yaml:"required_features"`
	PreferredBackends []string `yaml:"preferred_backends"`
}

type AirGapRule struct {
	Constraint        string   `yaml:"constraint"`
	PreferredBackends []string `yaml:"preferred_backends"`
}

type EnergyConstrainedRule struct {
	MaxEnergyPerTokenMW float64  `yaml:"max_energy_per_token_mw"`
	PreferredBackends   []string `yaml:"preferred_backends"`
}

type HighThroughputRule struct {
	MinTokensPerSec   float64  `yaml:"min_tokens_per_sec"`
	PreferredBackends []string `yaml:"preferred_backends"`
}

type ComplexityRoutingRule struct {
	Simple  []string `yaml:"simple"`
	Medium  []string `yaml:"medium"`
	Complex []string `yaml:"complex"`
}

type MonitoringConfig struct {
	MetricsIntervalSec     int                    `yaml:"metrics_interval_sec"`
	HealthCheckIntervalSec int                    `yaml:"health_check_interval_sec"`
	Prometheus             PrometheusConfig       `yaml:"prometheus"`
	SelectionLogging       SelectionLoggingConfig `yaml:"selection_logging"`
}

type PrometheusConfig struct {
	Enabled bool `yaml:"enabled"`
	Port    int  `yaml:"port"`
}

type SelectionLoggingConfig struct {
	Enabled          bool   `yaml:"enabled"`
	LogLevel         string `yaml:"log_level"`
	IncludeReasoning bool   `yaml:"include_reasoning"`
}

// QueryInfo encapsulates request characteristics
type QueryInfo struct {
	Text             string
	TextTokens       int
	Complexity       QueryComplexity // use existing type from query_complexity.go
	RequiresRAG      bool
	StructuredOutput bool
	VoiceMode        bool
	UserPreferences  map[string]any
}

// SelectionOptions defines runtime constraints and preferences
type SelectionOptions struct {
	HardwareAvailable    []string       // ["cpu", "gpu_rtx4090", "cuda_8.6", "avx2"]
	EnergyBudget         float64        // mW·s total budget (0 = unlimited)
	MaxLatencyMS         float64        // hard latency SLA (0 = no limit)
	HighThroughput       bool           // batch processing mode
	EdgeDevice           bool           // running on constrained hardware
	AirGapRequired       bool           // no internet access
	PreferredBackend     string         // user override (empty = auto)
	EnergyBudgetMWs      float64        // mW·s budget from X-Energy-Budget header (new)
	EnergyMode           EnergyMode     // strict|dynamic|advisory (new)
	LatencySLAMs         float64        // latency SLA from X-Energy-Budget header (new)
	EnergyPriority       EnergyPriority // latency|throughput|efficiency|balanced (new)
	EnergyPriorityWeight int            // 0-100, modulates priority weight (new)
}

// BackendSelector chooses optimal backend based on query and constraints
type BackendSelector struct {
	registry BackendRegistry
}

// NewBackendSelector loads backends.yaml and initializes selector
func NewBackendSelector(configPath string) (*BackendSelector, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read backends config: %w", err)
	}

	var registry BackendRegistry
	if err := yaml.Unmarshal(data, &registry); err != nil {
		return nil, fmt.Errorf("failed to parse backends YAML: %w", err)
	}

	// Validate registry
	if len(registry.Backends) == 0 {
		return nil, ErrNoBackendsDefined
	}

	return &BackendSelector{registry: registry}, nil
}

// SelectBackend applies multi-criteria decision logic
// Integrates energy-aware selection based on X-Energy-Budget, X-Energy-Priority headers
// (Reference: docs/technical/guides/Energy_API_Headers.md)
func (bs *BackendSelector) SelectBackend(
	ctx context.Context,
	queryInfo QueryInfo,
	options SelectionOptions,
) (BackendDefinition, error) {

	// User override takes precedence
	if options.PreferredBackend != "" {
		backend := bs.findBackendByName(options.PreferredBackend)
		if backend != nil {
			return *backend, nil
		}
	}

	// Phase 1: Filter by hard constraints
	candidates := bs.filterByConstraints(options)
	if len(candidates) == 0 {
		return BackendDefinition{}, fmt.Errorf("%w (air-gap: %v, hardware: %v)",
			ErrNoBackendsMatchConstraints, options.AirGapRequired, options.HardwareAvailable)
	}

	// Phase 2: Apply selection rules
	candidates = bs.applySelectionRules(candidates, queryInfo, options)
	if len(candidates) == 0 {
		return BackendDefinition{}, ErrNoBackendsMatchRules
	}

	// Phase 3: Feature matching
	requiredFeatures := bs.extractRequiredFeatures(queryInfo)
	candidates = bs.filterByFeatures(candidates, requiredFeatures)
	if len(candidates) == 0 {
		return BackendDefinition{}, fmt.Errorf("%w: %v", ErrNoBackendsSupportFeatures, requiredFeatures)
	}

	// Phase 4: Energy-aware filtering (NEW - uses EstimatedEnergyMetrics)
	// Validate against both legacy EnergyBudget and new Energy Headers fields
	energyBudget := options.EnergyBudgetMWs
	if energyBudget <= 0 && options.EnergyBudget > 0 {
		energyBudget = options.EnergyBudget // fallback to legacy field
	}
	if energyBudget > 0 {
		var energyMode EnergyMode = options.EnergyMode
		if energyMode == "" {
			energyMode = EnergyModeAdvisory // default: permissive
		}
		candidates = bs.filterByEnergyBudgetNew(candidates, queryInfo, energyBudget, energyMode)
		if len(candidates) == 0 && energyMode == EnergyModeStrict {
			return BackendDefinition{}, fmt.Errorf("insufficient energy budget: %.1f mW·s required, %.1f mW·s available",
				bs.estimateMinEnergyNeeded(candidates, queryInfo), energyBudget)
		}
	}

	// Phase 5: Latency SLA enforcement (NEW - uses LatencySLAMs from headers)
	maxLatency := options.LatencySLAMs
	if maxLatency <= 0 {
		maxLatency = options.MaxLatencyMS // fallback to legacy field
	}
	if maxLatency > 0 {
		candidates = bs.filterByLatency(candidates, maxLatency)
	}

	// Phase 6: Score and rank remaining candidates (NEW - weighted by EnergyPriority)
	best := bs.scoreAndRankWithEnergy(candidates, queryInfo, options)

	return best, nil
}

// GetFallbackChain returns ordered list of fallback backends
func (bs *BackendSelector) GetFallbackChain(primaryBackend string) []string {
	if chain, ok := bs.registry.FallbackChains[primaryBackend]; ok {
		return chain
	}
	return []string{}
}

// evaluateComplexity estimates query complexity (0.0 = trivial, 1.0 = expert)
func (bs *BackendSelector) evaluateComplexity(qi QueryInfo) float64 {
	score := 0.0

	// Token length scaling
	if qi.TextTokens < 100 {
		score += 0.1
	} else if qi.TextTokens < 500 {
		score += 0.3
	} else if qi.TextTokens < 2000 {
		score += 0.6
	} else {
		score += 0.9
	}

	// Complexity level override
	switch qi.Complexity {
	case ComplexitySimple:
		score = math.Min(score, 0.3)
	case ComplexityMedium:
		score = math.Max(score, 0.4)
	case ComplexityComplex:
		score = math.Max(score, 0.7)
	}

	// RAG adds reasoning overhead
	if qi.RequiresRAG {
		score += 0.2
	}

	// Voice mode requires low latency (often simpler models)
	if qi.VoiceMode {
		score = math.Min(score, 0.4)
	}

	return math.Min(score, 1.0)
}

// filterByConstraints removes backends that don't meet hard requirements
func (bs *BackendSelector) filterByConstraints(opts SelectionOptions) []BackendDefinition {
	var result []BackendDefinition

	for _, backend := range bs.registry.Backends {
		// Air-gap check
		if opts.AirGapRequired && !backend.Constraints.AirGap {
			continue
		}

		// Hardware availability check
		if !bs.hardwareMatches(backend.Hardware, opts.HardwareAvailable) {
			continue
		}

		result = append(result, backend)
	}

	return result
}

// applySelectionRules filters candidates based on predefined heuristics
func (bs *BackendSelector) applySelectionRules(
	candidates []BackendDefinition,
	qi QueryInfo,
	opts SelectionOptions,
) []BackendDefinition {

	rules := bs.registry.SelectionRules

	// Voice mode: enforce latency limit
	if qi.VoiceMode {
		preferred := bs.findBackendsByNames(candidates, rules.VoiceMode.PreferredBackends)
		if len(preferred) > 0 {
			return preferred
		}
		// Fallback: filter by max latency
		var voiceCandidates []BackendDefinition
		for _, c := range candidates {
			if c.Metrics.AvgLatencyMS <= rules.VoiceMode.MaxLatencyMS {
				voiceCandidates = append(voiceCandidates, c)
			}
		}
		if len(voiceCandidates) > 0 {
			return voiceCandidates
		}
	}

	// Structured output: prefer SGLang
	if qi.StructuredOutput {
		preferred := bs.findBackendsByNames(candidates, rules.StructuredOutput.PreferredBackends)
		if len(preferred) > 0 {
			return preferred
		}
	}

	// Energy constrained: filter by power budget
	if opts.EdgeDevice || opts.EnergyBudget > 0 {
		preferred := bs.findBackendsByNames(candidates, rules.EnergyConstrained.PreferredBackends)
		if len(preferred) > 0 {
			return preferred
		}
	}

	// High throughput: prefer fast backends
	if opts.HighThroughput {
		preferred := bs.findBackendsByNames(candidates, rules.HighThroughput.PreferredBackends)
		if len(preferred) > 0 {
			return preferred
		}
	}

	// Complexity-based routing
	complexityScore := bs.evaluateComplexity(qi)
	var targetBackends []string
	if complexityScore < 0.3 {
		targetBackends = rules.ComplexityRouting.Simple
	} else if complexityScore < 0.7 {
		targetBackends = rules.ComplexityRouting.Medium
	} else {
		targetBackends = rules.ComplexityRouting.Complex
	}
	preferred := bs.findBackendsByNames(candidates, targetBackends)
	if len(preferred) > 0 {
		return preferred
	}

	return candidates
}

// extractRequiredFeatures maps QueryInfo to backend feature requirements
func (bs *BackendSelector) extractRequiredFeatures(qi QueryInfo) []string {
	features := []string{}

	if qi.StructuredOutput {
		features = append(features, "structured_output")
	}

	if qi.RequiresRAG {
		features = append(features, "radix_attention") // prefer KV-cache reuse
	}

	return features
}

// filterByFeatures ensures backends support required features
func (bs *BackendSelector) filterByFeatures(candidates []BackendDefinition, required []string) []BackendDefinition {
	if len(required) == 0 {
		return candidates
	}

	var result []BackendDefinition
	for _, backend := range candidates {
		if bs.hasAllFeatures(backend.Features, required) {
			result = append(result, backend)
		}
	}

	// If no backend has all features, return all candidates (graceful degradation)
	if len(result) == 0 {
		return candidates
	}

	return result
}

// hasAllFeatures checks if backend supports all required features
func (bs *BackendSelector) hasAllFeatures(available, required []string) bool {
	availableSet := make(map[string]bool)
	for _, f := range available {
		availableSet[f] = true
	}

	for _, req := range required {
		if !availableSet[req] {
			return false
		}
	}

	return true
}

// filterByEnergyBudget removes backends exceeding energy budget
func (bs *BackendSelector) filterByEnergyBudget(
	candidates []BackendDefinition,
	qi QueryInfo,
	budget float64,
) []BackendDefinition {
	var result []BackendDefinition

	// Estimate total energy: tokens * energy_per_token
	estimatedTokens := float64(qi.TextTokens)
	if estimatedTokens == 0 {
		estimatedTokens = 500 // default assumption
	}

	for _, backend := range candidates {
		totalEnergy := estimatedTokens * backend.Metrics.EnergyPerTokenMW
		if totalEnergy <= budget {
			result = append(result, backend)
		}
	}

	// Graceful degradation: if all exceed budget, return lowest energy options
	if len(result) == 0 {
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].Metrics.EnergyPerTokenMW < candidates[j].Metrics.EnergyPerTokenMW
		})
		return candidates[:1] // return most efficient
	}

	return result
}

// filterByLatency removes backends exceeding latency SLA
func (bs *BackendSelector) filterByLatency(candidates []BackendDefinition, maxLatency float64) []BackendDefinition {
	var result []BackendDefinition
	for _, backend := range candidates {
		if backend.Metrics.AvgLatencyMS <= maxLatency {
			result = append(result, backend)
		}
	}

	// Graceful degradation: return fastest if all exceed SLA
	if len(result) == 0 {
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].Metrics.AvgLatencyMS < candidates[j].Metrics.AvgLatencyMS
		})
		return candidates[:1]
	}

	return result
}

// scoreAndRank applies weighted scoring to select best backend
func (bs *BackendSelector) scoreAndRank(
	candidates []BackendDefinition,
	qi QueryInfo,
	opts SelectionOptions,
) BackendDefinition {

	type scoredBackend struct {
		backend BackendDefinition
		score   float64
	}

	scores := make([]scoredBackend, 0, len(candidates))

	for _, backend := range candidates {
		score := float64(backend.Priority) // base score from priority (1-10)

		// Throughput preference
		if opts.HighThroughput {
			throughputScore := backend.Metrics.AvgTokensPerSec / 500.0
			score += throughputScore * 2.0
		}

		// Latency preference (voice mode, interactive)
		if qi.VoiceMode || opts.MaxLatencyMS > 0 {
			latencyScore := 1.0 - (backend.Metrics.AvgLatencyMS / 200.0)
			score += math.Max(latencyScore, 0.0) * 3.0 // triple weight for latency
		}

		// Energy efficiency (edge devices, solar kiosks)
		if opts.EdgeDevice || opts.EnergyBudget > 0 {
			energyScore := 1.0 - (backend.Metrics.EnergyPerTokenMW / 3000.0)
			score += math.Max(energyScore, 0.0) * 2.0
		}

		scores = append(scores, scoredBackend{backend: backend, score: score})
	}

	// Sort by score descending
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].score > scores[j].score
	})

	return scores[0].backend
}

// hardwareMatches checks if backend hardware requirements are met
func (bs *BackendSelector) hardwareMatches(req HardwareRequirement, available []string) bool {
	availableSet := make(map[string]bool)
	for _, hw := range available {
		availableSet[strings.ToLower(hw)] = true
	}

	// GPU requirement check
	switch strings.ToLower(req.GPU) {
	case "required":
		hasGPU := false
		for key := range availableSet {
			if strings.Contains(key, "gpu") || strings.Contains(key, "cuda") {
				hasGPU = true
				break
			}
		}
		if !hasGPU {
			return false
		}
	case "none":
		// Explicitly CPU-only, no GPU should be used
		// (still matches if GPU available, just won't use it)
	}

	// CPU feature check (e.g., AVX2, AVX512)
	for _, feature := range req.CPUFeatures {
		if !availableSet[strings.ToLower(feature)] {
			return false
		}
	}

	return true
}

// findBackendByName returns backend by exact name match
func (bs *BackendSelector) findBackendByName(name string) *BackendDefinition {
	for _, backend := range bs.registry.Backends {
		if backend.Name == name {
			return &backend
		}
	}
	return nil
}

// findBackendsByNames returns all matching backends from preferred list
func (bs *BackendSelector) findBackendsByNames(candidates []BackendDefinition, names []string) []BackendDefinition {
	nameSet := make(map[string]bool)
	for _, name := range names {
		nameSet[name] = true
	}

	var result []BackendDefinition
	for _, backend := range candidates {
		if nameSet[backend.Name] {
			result = append(result, backend)
		}
	}

	return result
}

// filterByEnergyBudgetNew filters candidates using EstimatedEnergyMetrics (NEW)
// Supports EnergyMode-based filtering (strict/dynamic/advisory)
// Returns candidates sorted by efficiency (most efficient first)
func (bs *BackendSelector) filterByEnergyBudgetNew(
	candidates []BackendDefinition,
	qi QueryInfo,
	budgetMWs float64,
	mode EnergyMode,
) []BackendDefinition {
	if budgetMWs <= 0 {
		return candidates
	}

	type candidateWithMetrics struct {
		backend BackendDefinition
		metrics EstimatedEnergyMetrics
	}

	var evaluated []candidateWithMetrics

	// Evaluate energy for each candidate
	for _, backend := range candidates {
		metrics := bs.estimateEnergyForQuery(qi, backend)
		evaluated = append(evaluated, candidateWithMetrics{backend: backend, metrics: metrics})
	}

	// Filter based on mode
	var withinBudget []candidateWithMetrics
	for _, eval := range evaluated {
		if eval.metrics.EnergyEstimateMWs <= budgetMWs {
			withinBudget = append(withinBudget, eval)
		}
	}

	// Mode-specific behavior
	var result []candidateWithMetrics
	switch mode {
	case EnergyModeStrict:
		// Only return backends within budget
		result = withinBudget
	case EnergyModeDynamic:
		// If options available, return all; orchestrator handles fallback
		if len(withinBudget) > 0 {
			result = withinBudget
		} else {
			// Return most efficient as fallback
			sort.Slice(evaluated, func(i, j int) bool {
				return evaluated[i].metrics.EfficiencyEstimate > evaluated[j].metrics.EfficiencyEstimate
			})
			result = evaluated[:1]
		}
	case EnergyModeAdvisory:
		// Return all, sorted by efficiency
		result = evaluated
	}

	// Sort by efficiency (highest first)
	sort.Slice(result, func(i, j int) bool {
		return result[i].metrics.EfficiencyEstimate > result[j].metrics.EfficiencyEstimate
	})

	// Convert back to BackendDefinition slice
	var backends []BackendDefinition
	for _, eval := range result {
		backends = append(backends, eval.backend)
	}

	// Graceful degradation: return most efficient if empty
	if len(backends) == 0 && len(candidates) > 0 {
		// Find most efficient from original candidates
		bestMetrics := bs.estimateEnergyForQuery(qi, candidates[0])
		best := candidates[0]
		for i := 1; i < len(candidates); i++ {
			metrics := bs.estimateEnergyForQuery(qi, candidates[i])
			if metrics.EfficiencyEstimate > bestMetrics.EfficiencyEstimate {
				bestMetrics = metrics
				best = candidates[i]
			}
		}
		return []BackendDefinition{best}
	}

	return backends
}

// estimateMinEnergyNeeded finds minimum energy required among candidates
// Used for error reporting when budget is insufficient
func (bs *BackendSelector) estimateMinEnergyNeeded(
	candidates []BackendDefinition,
	qi QueryInfo,
) float64 {
	if len(candidates) == 0 {
		return 0
	}

	minEnergy := bs.estimateEnergyForQuery(qi, candidates[0]).EnergyEstimateMWs
	for i := 1; i < len(candidates); i++ {
		energy := bs.estimateEnergyForQuery(qi, candidates[i]).EnergyEstimateMWs
		if energy < minEnergy {
			minEnergy = energy
		}
	}
	return minEnergy
}

// scoreAndRankWithEnergy applies weighted scoring with energy priority
// (NEW - replaces scoreAndRank when energy headers are present)
func (bs *BackendSelector) scoreAndRankWithEnergy(
	candidates []BackendDefinition,
	qi QueryInfo,
	opts SelectionOptions,
) BackendDefinition {

	type scoredBackend struct {
		backend BackendDefinition
		metrics EstimatedEnergyMetrics
		score   float64
	}

	scores := make([]scoredBackend, 0, len(candidates))

	// Calculate max values for normalization
	maxLatencyMS := 1000.0
	maxTokensPerSec := 100.0
	maxTokensPerMW := 5.0

	// Debug logging header
	logging.Logger.Debug("energy: scoreAndRankWithEnergy",
		zap.Int("candidates", len(candidates)),
		zap.String("priority", string(opts.EnergyPriority)),
		zap.Int("weight", opts.EnergyPriorityWeight))

	for _, backend := range candidates {
		metrics := bs.estimateEnergyForQuery(qi, backend)
		score := float64(backend.Priority) // base score from priority (1-10)

		// Apply energy priority weighting
		if opts.EnergyPriority != "" {
			weight := opts.EnergyPriorityWeight
			if weight < 0 {
				weight = 0
			}
			if weight > 100 {
				weight = 100
			}

			energyScore := CalculateEnergyScore(
				metrics,
				opts.EnergyPriority,
				weight,
				maxLatencyMS,
				maxTokensPerSec,
				maxTokensPerMW,
			)
			score += energyScore * 3.0 // weight energy priority heavily

			// Debug: log score breakdown
			logging.Logger.Debug("energy: backend score breakdown",
				zap.String("backend", backend.Name),
				zap.Float64("energy_score", energyScore*3.0),
				zap.Int("base_priority", backend.Priority),
				zap.Float64("latency_ms", metrics.LatencyEstimateMS),
				zap.Int("tokens_out", metrics.TokensOutEstimate),
				zap.Float64("energy_mw_s", metrics.EnergyEstimateMWs),
				zap.Float64("efficiency", metrics.EfficiencyEstimate))
		}

		// Legacy weights (backward compatible)
		// Throughput preference
		if opts.HighThroughput {
			throughputScore := backend.Metrics.AvgTokensPerSec / 500.0
			score += throughputScore * 2.0
		}

		// Latency preference (voice mode, interactive)
		if qi.VoiceMode || opts.MaxLatencyMS > 0 || opts.LatencySLAMs > 0 {
			latencyScore := 1.0 - (backend.Metrics.AvgLatencyMS / 200.0)
			score += math.Max(latencyScore, 0.0) * 3.0
		}

		// Energy efficiency (edge devices, solar kiosks)
		if opts.EdgeDevice || opts.EnergyBudgetMWs > 0 || opts.EnergyBudget > 0 {
			energyScore := 1.0 - (backend.Metrics.EnergyPerTokenMW / 3000.0)
			score += math.Max(energyScore, 0.0) * 2.0
		}

		scores = append(scores, scoredBackend{backend: backend, metrics: metrics, score: score})
	}

	// Sort by score descending
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].score > scores[j].score
	})

	// Log final selection
	if len(scores) > 0 {
		best := scores[0]
		logging.Logger.Info("energy: backend selected",
			zap.String("backend", best.backend.Name),
			zap.Float64("score", best.score),
			zap.Float64("energy_mw_s", best.metrics.EnergyEstimateMWs),
			zap.Float64("efficiency", best.metrics.EfficiencyEstimate))
	}

	return scores[0].backend
}
