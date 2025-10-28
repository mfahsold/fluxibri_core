// Package orchestrator contains placeholder tests to preserve legacy coverage.
package orchestrator

import (
	"testing"
)

// skipLegacyBackendTests is a helper to skip all legacy backend selector tests
// These tests expect deploy/config/backends.yaml.example with HTTP backend configs
// Phase 3 uses llm-d distributed inference with tier-based routing instead
func skipLegacyBackendTests(t *testing.T, testName string) {
	t.Skip("LEGACY: Backend selector replaced by llm-d tier routing (Phase 3). " +
		testName + " expects deploy/config/backends.yaml.example with HTTP backend configs (LocalAI, Ollama). " +
		"Current behavior routes inference with tier-based orchestration (micro->small->big). " +
		"Historical coverage preserved in docs/technical/guides/Testing_Patterns.md and " +
		"docs/technical/tasks/LEGACY_TEST_CLEANUP_PLAN.md#task-5-adapt-legacy-backend-selector-tests.")
}

func TestBackendRegistryLoading(t *testing.T) {
	skipLegacyBackendTests(t, "TestBackendRegistryLoading")
}
func TestComplexityBasedSelection(t *testing.T) {
	skipLegacyBackendTests(t, "TestComplexityBasedSelection")
}
func TestEnergyAwareSelection(t *testing.T) { skipLegacyBackendTests(t, "TestEnergyAwareSelection") }
func TestVoiceModeLatency(t *testing.T)     { skipLegacyBackendTests(t, "TestVoiceModeLatency") }
func TestStructuredOutputRouting(t *testing.T) {
	skipLegacyBackendTests(t, "TestStructuredOutputRouting")
}
func TestAirGapConstraints(t *testing.T) { skipLegacyBackendTests(t, "TestAirGapConstraints") }
func TestFallbackChains(t *testing.T)    { skipLegacyBackendTests(t, "TestFallbackChains") }
