// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package init

import (
	"fmt"
	"os"
	"testing"

	"github.com/spf13/viper"
)

// phase2TestVar defines a single Phase 2 extracted configuration variable for testing.
type phase2TestVar struct {
	name        string
	viperKey    string
	varType     string // "string", "int", "float64"
	envOverride string
	expectedDef interface{}
	expectedEnv interface{}
}

// phase2Variables lists all 7 Phase 2 extracted hardcoded defaults (WRK-CF-004).
var phase2Variables = []phase2TestVar{
	{
		name:        "LATENT_REASONER_HOST",
		viperKey:    "LATENT_REASONER_HOST",
		varType:     "string",
		envOverride: "remote.example.com",
		expectedDef: "localhost",
		expectedEnv: "remote.example.com",
	},
	{
		name:        "LATENT_REASONER_PORT",
		viperKey:    "LATENT_REASONER_PORT",
		varType:     "string",
		envOverride: "9999",
		expectedDef: "5001",
		expectedEnv: "9999",
	},
	{
		name:        "LATENT_MODEL_SIZE",
		viperKey:    "LATENT_MODEL_SIZE",
		varType:     "int",
		envOverride: "64",
		expectedDef: 32,
		expectedEnv: 64,
	},
	{
		name:        "LATENT_MODEL_VECTOR_DIM",
		viperKey:    "LATENT_MODEL_VECTOR_DIM",
		varType:     "int",
		envOverride: "512",
		expectedDef: 256,
		expectedEnv: 512,
	},
	{
		name:        "VOICE_DEFAULT_LANGUAGE",
		viperKey:    "VOICE_DEFAULT_LANGUAGE",
		varType:     "string",
		envOverride: "es",
		expectedDef: "en",
		expectedEnv: "es",
	},
	{
		name:        "VOICE_DEFAULT_VOICE",
		viperKey:    "VOICE_DEFAULT_VOICE",
		varType:     "string",
		envOverride: "alice",
		expectedDef: "default",
		expectedEnv: "alice",
	},
	{
		name:        "VOICE_VAD_THRESHOLD",
		viperKey:    "VOICE_VAD_THRESHOLD",
		varType:     "float64",
		envOverride: "0.3",
		expectedDef: 0.5,
		expectedEnv: 0.3,
	},
}

// getConfigValue retrieves a configuration value from Viper using the appropriate type.
func getConfigValue(viperKey, varType string) interface{} {
	switch varType {
	case "string":
		return viper.GetString(viperKey)
	case "int":
		return viper.GetInt(viperKey)
	case "float64":
		return viper.GetFloat64(viperKey)
	default:
		panic(fmt.Sprintf("Unsupported type: %s", varType))
	}
}

// TestConfigHierarchyEnvOverride verifies that environment variables
// take precedence over defaults using table-driven tests (DRY pattern).
// NOTE: Cannot use t.Parallel() with t.Setenv() - Go limitation
func TestConfigHierarchyEnvOverride(t *testing.T) {
	for _, v := range phase2Variables {
		t.Run(fmt.Sprintf("ENV_override_%s", v.name), func(t *testing.T) {
			viper.Reset()
			t.Setenv(v.viperKey, v.envOverride)
			viper.AutomaticEnv()

			got := getConfigValue(v.viperKey, v.varType)
			if got != v.expectedEnv {
				t.Errorf("ENV override failed for %s: expected %v, got %v", v.viperKey, v.expectedEnv, got)
			}
		})
	}
}

// TestConfigHierarchyDefaults verifies defaults are used when no ENV/file sources exist.
// Uses consolidated table-driven tests (DRY pattern).
func TestConfigHierarchyDefaults(t *testing.T) {
	t.Parallel()

	for _, v := range phase2Variables {
		t.Run(fmt.Sprintf("Default_%s", v.name), func(t *testing.T) {
			viper.Reset()
			_ = LoadConfig("micro")

			got := getConfigValue(v.viperKey, v.varType)
			if got != v.expectedDef {
				t.Errorf("Default failed for %s: expected %v, got %v", v.viperKey, v.expectedDef, got)
			}
		})
	}

	// Also test Phase 1 defaults for compatibility
	phase1Tests := []struct {
		key string
		typ string
		val interface{}
	}{
		{"JOB_QUEUE_MICRO", "string", "jobs.micro"},
		{"JOB_QUEUE_SMALL", "string", "jobs.small"},
		{"WORKER_HEALTH_PORT_MICRO", "int", 8083},
		{"WORKER_HEALTH_PORT_SMALL", "int", 8082},
	}

	for _, test := range phase1Tests {
		t.Run(fmt.Sprintf("Phase1_Default_%s", test.key), func(t *testing.T) {
			viper.Reset()
			_ = LoadConfig("micro")

			got := getConfigValue(test.key, test.typ)
			if got != test.val {
				t.Errorf("Phase 1 default %s: expected %v, got %v", test.key, test.val, got)
			}
		})
	}
}

// TestConfigHierarchyEnvTakesAbsolutePrecedence verifies ENV vars override defaults.
// NOTE: Cannot use t.Parallel() with t.Setenv() - Go limitation
func TestConfigHierarchyEnvTakesAbsolutePrecedence(t *testing.T) {
	viper.Reset()
	t.Setenv("LATENT_REASONER_PORT", "12345")
	viper.AutomaticEnv()
	_ = LoadConfig("micro")

	got := viper.GetString("LATENT_REASONER_PORT")
	if got != "12345" {
		t.Errorf("ENV var should override defaults: expected 12345, got %s", got)
	}
}

// TestConfigHierarchyMultipleOverridesChain tests full precedence chain.
// NOTE: Cannot use t.Parallel() with t.Setenv() - Go limitation
func TestConfigHierarchyMultipleOverridesChain(t *testing.T) {
	// Step 1: Verify default is set
	viper.Reset()
	viper.SetDefault("LATENT_MODEL_SIZE", 32)
	if val := viper.GetInt("LATENT_MODEL_SIZE"); val != 32 {
		t.Fatalf("Default not set: expected 32, got %d", val)
	}

	// Step 2: Verify ENV override works
	t.Setenv("LATENT_MODEL_SIZE", "64")
	viper.AutomaticEnv()
	if val := viper.GetInt("LATENT_MODEL_SIZE"); val != 64 {
		t.Errorf("ENV override failed: expected 64, got %d", val)
	}

	// Step 3: Verify default is used after ENV cleared
	os.Unsetenv("LATENT_MODEL_SIZE")
	viper.Reset()
	viper.SetDefault("LATENT_MODEL_SIZE", 32)
	if val := viper.GetInt("LATENT_MODEL_SIZE"); val != 32 {
		t.Errorf("Default fallback failed: expected 32, got %d", val)
	}
}

// TestConfigHierarchyLoadsAllDefaults verifies all tiers load their defaults.
// Uses consolidated table-driven tests (DRY pattern).
func TestConfigHierarchyLoadsAllDefaults(t *testing.T) {
	t.Parallel()

	tiers := []string{"micro", "small", "big", "pico"}

	for _, tier := range tiers {
		t.Run(fmt.Sprintf("LoadConfig_%s", tier), func(t *testing.T) {
			viper.Reset()
			cfg := LoadConfig(tier)

			// Verify tier
			if cfg.Tier != tier {
				t.Errorf("Expected tier %s, got %s", tier, cfg.Tier)
			}

			// Verify queue and health port set
			if cfg.Queue == "" {
				t.Errorf("Queue not set for tier %s", tier)
			}
			if cfg.HealthPort == 0 {
				t.Errorf("Health port not set for tier %s", tier)
			}

			// Verify all Phase 2 variables available
			for _, v := range phase2Variables {
				got := getConfigValue(v.viperKey, v.varType)
				zero := v.expectedDef == "" || v.expectedDef == 0 || v.expectedDef == 0.0
				if zero && got == v.expectedDef {
					continue // Allow zero values
				}
				if got != v.expectedDef && !zero {
					t.Errorf("Tier %s: %s expected %v, got %v",
						tier, v.viperKey, v.expectedDef, got)
				}
			}
		})
	}
}

// TestPhase1Phase2Compatibility verifies Phase 1 and Phase 2 vars coexist.
func TestPhase1Phase2Compatibility(t *testing.T) {
	t.Parallel()

	viper.Reset()
	cfg := LoadConfig("micro")

	// Test Phase 1 vars still work
	phase1Checks := map[string]interface{}{
		"JOB_QUEUE_MICRO":          "jobs.micro",
		"WORKER_HEALTH_PORT_MICRO": 8083,
	}

	for key, expected := range phase1Checks {
		var got interface{}
		if _, ok := expected.(string); ok {
			got = viper.GetString(key)
		} else if _, ok := expected.(int); ok {
			got = viper.GetInt(key)
		}

		if got != expected {
			t.Errorf("Phase 1 var %s: expected %v, got %v", key, expected, got)
		}
	}

	// Test Phase 2 vars work
	for _, v := range phase2Variables {
		got := getConfigValue(v.viperKey, v.varType)
		if got != v.expectedDef {
			t.Errorf("Phase 2 var %s: expected %v, got %v", v.viperKey, v.expectedDef, got)
		}
	}

	// Verify WorkerConfig still correct
	if cfg.Tier != "micro" || cfg.Queue != "jobs.micro" || cfg.HealthPort != 8083 {
		t.Error("WorkerConfig structure broken")
	}
}
