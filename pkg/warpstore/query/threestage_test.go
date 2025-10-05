// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"math"
	"testing"
)

// TestNewThreeStageRefiner validates ThreeStageRefiner construction.
func TestNewThreeStageRefiner(t *testing.T) {
	// Create mock refiners
	hybridRefiner := NewHybridRefiner()
	avqRefiner := createTestAVQRefiner(256, 1000)

	tests := []struct {
		name      string
		opts      ThreeStageOptions
		wantErr   bool
		errSubstr string
		checkMode string
		checkM1   float64
		checkM2   float64
	}{
		{
			name: "valid_performance_mode",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				EnergyMode:    "performance",
			},
			wantErr:   false,
			checkMode: "performance",
			checkM1:   5.0,
			checkM2:   1.5,
		},
		{
			name: "valid_balanced_mode",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				EnergyMode:    "balanced",
			},
			wantErr:   false,
			checkMode: "balanced",
			checkM1:   3.5,
			checkM2:   2.0,
		},
		{
			name: "valid_eco_mode",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				EnergyMode:    "eco",
			},
			wantErr:   false,
			checkMode: "eco",
			checkM1:   2.5,
			checkM2:   3.0,
		},
		{
			name: "default_balanced_mode",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
			},
			wantErr:   false,
			checkMode: "balanced",
			checkM1:   3.5,
			checkM2:   2.0,
		},
		{
			name: "custom_multipliers",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				EnergyMode:    "balanced",
				M1Multiplier:  4.0,
				M2Multiplier:  2.5,
			},
			wantErr:   false,
			checkMode: "balanced",
			checkM1:   4.0,
			checkM2:   2.5,
		},
		{
			name: "nil_hybrid_refiner",
			opts: ThreeStageOptions{
				HybridRefiner: nil,
				AVQRefiner:    avqRefiner,
			},
			wantErr:   true,
			errSubstr: "HybridRefiner is required",
		},
		{
			name: "nil_avq_refiner",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    nil,
			},
			wantErr:   true,
			errSubstr: "AVQRefiner is required",
		},
		{
			name: "invalid_energy_mode",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				EnergyMode:    "invalid",
			},
			wantErr:   true,
			errSubstr: "invalid energy mode",
		},
		{
			name: "invalid_m1_too_low",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				M1Multiplier:  0.5,
			},
			wantErr:   true,
			errSubstr: "M1 multiplier",
		},
		{
			name: "invalid_m2_too_high",
			opts: ThreeStageOptions{
				HybridRefiner: hybridRefiner,
				AVQRefiner:    avqRefiner,
				M2Multiplier:  15.0,
			},
			wantErr:   true,
			errSubstr: "M2 multiplier",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refiner, err := NewThreeStageRefiner(tt.opts)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.errSubstr)
					return
				}
				// Check error contains expected substring
				found := false
				errStr := err.Error()
				for i := 0; i <= len(errStr)-len(tt.errSubstr); i++ {
					if errStr[i:i+len(tt.errSubstr)] == tt.errSubstr {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected error containing %q, got %q", tt.errSubstr, errStr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if refiner.GetEnergyMode() != tt.checkMode {
				t.Errorf("energy mode: got %s, want %s", refiner.GetEnergyMode(), tt.checkMode)
			}

			m1, m2 := refiner.GetMultipliers()
			if math.Abs(m1-tt.checkM1) > 0.01 {
				t.Errorf("M1 multiplier: got %.2f, want %.2f", m1, tt.checkM1)
			}
			if math.Abs(m2-tt.checkM2) > 0.01 {
				t.Errorf("M2 multiplier: got %.2f, want %.2f", m2, tt.checkM2)
			}
		})
	}
}

// TestRefineThreeStage validates the three-stage refinement algorithm.
func TestRefineThreeStage(t *testing.T) {
	dim := 256
	k := 100

	// Create mock refiners
	hybridRefiner := NewHybridRefiner()
	avqRefiner := createTestAVQRefiner(dim, 1000)

	refiner, err := NewThreeStageRefiner(ThreeStageOptions{
		HybridRefiner: hybridRefiner,
		AVQRefiner:    avqRefiner,
		EnergyMode:    "balanced",
	})
	if err != nil {
		t.Fatalf("failed to create refiner: %v", err)
	}

	// Create query
	query := make([]float32, dim)
	for i := range query {
		query[i] = float32(i) / float32(dim)
	}

	// Test basic refinement
	t.Run("basic_refinement", func(t *testing.T) {
		candidateIDs := make([]int, 500)
		for i := range candidateIDs {
			candidateIDs[i] = i
		}

		results, err := refiner.RefineThreeStage(query, candidateIDs, k, nil, nil)
		if err != nil {
			t.Fatalf("refinement failed: %v", err)
		}

		if len(results) != k {
			t.Errorf("result count: got %d, want %d", len(results), k)
		}
	})

	// Test empty input
	t.Run("empty_input", func(t *testing.T) {
		results, err := refiner.RefineThreeStage(query, []int{}, k, nil, nil)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if len(results) != 0 {
			t.Errorf("expected empty results, got %d", len(results))
		}
	})

	// Test k > candidates (fast path)
	t.Run("k_greater_than_candidates", func(t *testing.T) {
		candidateIDs := []int{1, 2, 3, 4, 5}
		results, err := refiner.RefineThreeStage(query, candidateIDs, 10, nil, nil)
		if err != nil {
			t.Fatalf("refinement failed: %v", err)
		}

		if len(results) != len(candidateIDs) {
			t.Errorf("result count: got %d, want %d", len(results), len(candidateIDs))
		}
	})

	// Test invalid k
	t.Run("invalid_k", func(t *testing.T) {
		candidateIDs := []int{1, 2, 3}
		_, err := refiner.RefineThreeStage(query, candidateIDs, 0, nil, nil)
		if err == nil {
			t.Error("expected error for k=0, got nil")
		}
	})

	// Test two-stage fallback (< minCandidates)
	t.Run("two_stage_fallback", func(t *testing.T) {
		candidateIDs := make([]int, 150) // < 200 (minCandidates)
		for i := range candidateIDs {
			candidateIDs[i] = i
		}

		results, err := refiner.RefineThreeStage(query, candidateIDs, k, nil, nil)
		if err != nil {
			t.Fatalf("refinement failed: %v", err)
		}

		if len(results) != k {
			t.Errorf("result count: got %d, want %d", len(results), k)
		}
	})
}

// TestSetEnergyMode validates dynamic energy mode switching.
func TestSetEnergyMode(t *testing.T) {
	hybridRefiner := NewHybridRefiner()
	avqRefiner := createTestAVQRefiner(256, 1000)

	refiner, err := NewThreeStageRefiner(ThreeStageOptions{
		HybridRefiner: hybridRefiner,
		AVQRefiner:    avqRefiner,
		EnergyMode:    "balanced",
	})
	if err != nil {
		t.Fatalf("failed to create refiner: %v", err)
	}

	tests := []struct {
		mode    string
		wantM1  float64
		wantM2  float64
		wantErr bool
	}{
		{"performance", 5.0, 1.5, false},
		{"balanced", 3.5, 2.0, false},
		{"eco", 2.5, 3.0, false},
		{"invalid", 0, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			err := refiner.SetEnergyMode(tt.mode)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if refiner.GetEnergyMode() != tt.mode {
				t.Errorf("energy mode: got %s, want %s", refiner.GetEnergyMode(), tt.mode)
			}

			m1, m2 := refiner.GetMultipliers()
			if math.Abs(m1-tt.wantM1) > 0.01 {
				t.Errorf("M1: got %.2f, want %.2f", m1, tt.wantM1)
			}
			if math.Abs(m2-tt.wantM2) > 0.01 {
				t.Errorf("M2: got %.2f, want %.2f", m2, tt.wantM2)
			}
		})
	}
}

// BenchmarkRefineThreeStage benchmarks realistic three-stage refinement.
func BenchmarkRefineThreeStage(b *testing.B) {
	dim := 256
	k := 100
	numCandidates := 500

	// Create mock refiners
	hybridRefiner := NewHybridRefiner()
	avqRefiner := createTestAVQRefiner(dim, 10000)

	refiner, err := NewThreeStageRefiner(ThreeStageOptions{
		HybridRefiner: hybridRefiner,
		AVQRefiner:    avqRefiner,
		EnergyMode:    "balanced",
	})
	if err != nil {
		b.Fatalf("failed to create refiner: %v", err)
	}

	// Create query
	query := make([]float32, dim)
	for i := range query {
		query[i] = float32(i%100) / 100.0
	}

	// Create candidate IDs
	candidateIDs := make([]int, numCandidates)
	for i := range candidateIDs {
		candidateIDs[i] = i % 10000
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := refiner.RefineThreeStage(query, candidateIDs, k, nil, nil)
		if err != nil {
			b.Fatalf("refinement failed: %v", err)
		}
	}
}

// Helper functions

func createTestAVQRefiner(dim, n int) *AVQRefiner {
	// Create mock AVQ codes
	codes := make([][]uint8, n)
	for i := range codes {
		codes[i] = make([]uint8, dim)
		for d := range codes[i] {
			codes[i][d] = uint8((i + d) % 256)
		}
	}

	// Create mock mean and scale
	mean := make([]float32, dim)
	scale := make([]float32, dim)
	for d := range mean {
		mean[d] = 0.5
		scale[d] = 1.0 / 255.0
	}

	refiner, _ := NewAVQRefiner(codes, mean, scale)
	return refiner
}
