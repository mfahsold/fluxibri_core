// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"testing"
)

func TestPowerProfile_EstimatePowerConsumption(t *testing.T) {
	tests := []struct {
		name         string
		profile      PowerProfile
		promptTokens int
		maxTokens    int
		wantMin      float64
		wantMax      float64
	}{
		{
			name:         "ollama-micro simple query",
			profile:      DefaultPowerProfiles["ollama-micro"],
			promptTokens: 50,
			maxTokens:    100,
			wantMin:      5.0,  // At least 5 Watt-seconds
			wantMax:      10.0, // At most 10 Watt-seconds
		},
		{
			name:         "llmd-vllm-gpu complex query",
			profile:      DefaultPowerProfiles["llmd-vllm-gpu"],
			promptTokens: 500,
			maxTokens:    2048,
			wantMin:      1000.0, // At least 1000 Watt-seconds (GPU-heavy)
			wantMax:      1300.0, // At most 1300 Watt-seconds
		},
		{
			name:         "axera-npu balanced query",
			profile:      DefaultPowerProfiles["axera-npu"],
			promptTokens: 100,
			maxTokens:    512,
			wantMin:      50.0,  // At least 50 Watt-seconds
			wantMax:      80.0, // At most 80 Watt-seconds
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.profile.EstimatePowerConsumption(tt.promptTokens, tt.maxTokens)

			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("EstimatePowerConsumption() = %.2f Ws, want between %.2f and %.2f Ws",
					got, tt.wantMin, tt.wantMax)
			}

			t.Logf("%s: %d prompt + %d output tokens = %.2f Watt-seconds",
				tt.profile.BackendName, tt.promptTokens, tt.maxTokens, got)
		})
	}
}

func TestPowerProfile_EstimateLatencyMs(t *testing.T) {
	tests := []struct {
		name         string
		profile      PowerProfile
		promptTokens int
		maxTokens    int
		wantMin      int64
		wantMax      int64
	}{
		{
			name:         "ollama-micro fast response",
			profile:      DefaultPowerProfiles["ollama-micro"],
			promptTokens: 50,
			maxTokens:    100,
			wantMin:      3000,  // At least 3 seconds
			wantMax:      5000,  // At most 5 seconds
		},
		{
			name:         "llmd-vllm-gpu fast response",
			profile:      DefaultPowerProfiles["llmd-vllm-gpu"],
			promptTokens: 500,
			maxTokens:    2048,
			wantMin:      10000,  // At least 10 seconds (2048 tokens / 150 TPS)
			wantMax:      20000,  // At most 20 seconds
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.profile.EstimateLatencyMs(tt.promptTokens, tt.maxTokens)

			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("EstimateLatencyMs() = %d ms, want between %d and %d ms",
					got, tt.wantMin, tt.wantMax)
			}

			t.Logf("%s: %d tokens → %d ms (%.2f seconds)",
				tt.profile.BackendName, tt.maxTokens, got, float64(got)/1000.0)
		})
	}
}

func TestPowerProfileRegistry_GetProfile(t *testing.T) {
	registry := NewPowerProfileRegistry()

	tests := []struct {
		name        string
		profileName string
		wantErr     bool
	}{
		{
			name:        "existing profile ollama-micro",
			profileName: "ollama-micro",
			wantErr:     false,
		},
		{
			name:        "existing profile llmd-vllm-gpu",
			profileName: "llmd-vllm-gpu",
			wantErr:     false,
		},
		{
			name:        "non-existent profile",
			profileName: "does-not-exist",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile, err := registry.GetProfile(tt.profileName)

			if (err != nil) != tt.wantErr {
				t.Errorf("GetProfile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				if profile.BackendName != tt.profileName {
					t.Errorf("GetProfile() backend name = %v, want %v",
						profile.BackendName, tt.profileName)
				}

				t.Logf("Profile %s: %.2fW idle, %.3fW/token, %dms TTFT",
					profile.BackendName, profile.IdlePowerW,
					profile.PerTokenPowerW, profile.BaseLatencyMs)
			}
		})
	}
}

func TestPowerProfileRegistry_RegisterProfile(t *testing.T) {
	registry := NewPowerProfileRegistry()

	customProfile := PowerProfile{
		BackendName:     "custom-backend",
		HardwareType:    "cpu",
		IdlePowerW:      10.0,
		PerTokenPowerW:  0.1,
		PerPromptTokenW: 0.05,
		BaseLatencyMs:   200,
		ThroughputTPS:   50,
		MaxConcurrent:   2,
	}

	registry.RegisterProfile(customProfile)

	retrieved, err := registry.GetProfile("custom-backend")
	if err != nil {
		t.Errorf("GetProfile() after RegisterProfile() failed: %v", err)
		return
	}

	if retrieved.BackendName != customProfile.BackendName {
		t.Errorf("Retrieved profile name = %v, want %v",
			retrieved.BackendName, customProfile.BackendName)
	}

	if retrieved.IdlePowerW != customProfile.IdlePowerW {
		t.Errorf("Retrieved profile idle power = %.2f, want %.2f",
			retrieved.IdlePowerW, customProfile.IdlePowerW)
	}
}

func TestDefaultPowerProfiles_Coverage(t *testing.T) {
	expectedProfiles := []string{
		"ollama-micro",
		"ollama-small",
		"llmd-vllm-gpu",
		"llmd-tensorrt",
		"axera-npu",
		"ollama-coding",
		"ollama-ocr",
	}

	for _, name := range expectedProfiles {
		profile, exists := DefaultPowerProfiles[name]
		if !exists {
			t.Errorf("Missing default power profile: %s", name)
			continue
		}

		// Validate profile has reasonable values
		if profile.BackendName == "" {
			t.Errorf("Profile %s has empty BackendName", name)
		}
		if profile.IdlePowerW <= 0 {
			t.Errorf("Profile %s has invalid IdlePowerW: %.2f", name, profile.IdlePowerW)
		}
		if profile.PerTokenPowerW <= 0 {
			t.Errorf("Profile %s has invalid PerTokenPowerW: %.2f", name, profile.PerTokenPowerW)
		}
		if profile.ThroughputTPS <= 0 {
			t.Errorf("Profile %s has invalid ThroughputTPS: %.2f", name, profile.ThroughputTPS)
		}

		t.Logf("✓ Profile %s: %s, %.2fW idle, %.0f TPS",
			name, profile.HardwareType, profile.IdlePowerW, profile.ThroughputTPS)
	}
}

func BenchmarkPowerProfile_EstimatePowerConsumption(b *testing.B) {
	profile := DefaultPowerProfiles["ollama-micro"]

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		profile.EstimatePowerConsumption(100, 512)
	}
}

func BenchmarkPowerProfileRegistry_GetProfile(b *testing.B) {
	registry := NewPowerProfileRegistry()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		registry.GetProfile("ollama-micro")
	}
}
