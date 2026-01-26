package orchestrator

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/energy"
)

func TestClassifyQueryTier(t *testing.T) {
	perfProfile := energy.Profile{Mode: energy.Performance}
	ecoProfile := energy.Profile{Mode: energy.Eco}
	config := DefaultClassifierConfig()

	tests := []struct {
		name         string
		query        string
		isComplex    bool
		contextCount int
		profile      energy.Profile
		expectedTier TierType
	}{
		{
			name:         "Simple query in Performance mode",
			query:        "Hello",
			isComplex:    false,
			contextCount: 0,
			profile:      perfProfile,
			expectedTier: TierMicro,
		},
		{
			name:         "Simple query in Eco mode",
			query:        "Hello",
			isComplex:    false,
			contextCount: 0,
			profile:      ecoProfile,
			expectedTier: TierMicro,
		},
		{
			name:         "Image query forces Small tier",
			query:        "describe this image",
			isComplex:    false,
			contextCount: 0,
			profile:      perfProfile,
			expectedTier: TierSmall,
		},
		{
			name:         "Coding query forces Coding tier",
			query:        "write a python func",
			isComplex:    false,
			contextCount: 0,
			profile:      perfProfile,
			expectedTier: TierCoding,
		},
		{
			name:         "Diffusion query forces Diffusion tier",
			query:        "generate an image of a cat",
			isComplex:    false,
			contextCount: 0,
			profile:      perfProfile,
			expectedTier: TierDiffusion,
		},
		{
			name:         "Complex math query in Performance mode",
			query:        "solve for x: 3x^2 + 5x + 2 = 0",
			isComplex:    true,
			contextCount: 5,
			profile:      perfProfile,
			expectedTier: TierBig,
		},
		{
			name:         "Complex math query in Eco mode might stay Small",
			query:        "solve for x: 3x^2 + 5x + 2 = 0",
			isComplex:    false, // Reduced complexity flag
			contextCount: 5,
			profile:      ecoProfile,
			expectedTier: TierSmall,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := classifyQueryTier(tt.query, tt.isComplex, tt.contextCount, tt.profile, config)
			if decision.Tier != tt.expectedTier {
				t.Errorf("classifyQueryTier() Tier = %v, want %v (score: %f, reasons: %v)",
					decision.Tier, tt.expectedTier, decision.Score, decision.Reasons)
			}
		})
	}
}
