// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import "github.com/spf13/viper"

// TierType represents the computational tier for a query based on complexity
type TierType int

const (
	// TierMicro: Ultra-fast queries (1-2s latency)
	// Examples: Greetings, yes/no questions, simple lookups
	// Model: 1B parameters (TinyLlama, Llama-3.2-1B)
	TierMicro TierType = iota

	// TierSmall: Fast queries (2-5s latency)
	// Examples: Short answers, code snippets, summaries
	// Model: 7-8B parameters (Mistral-7B, Llama-3.1-8B)
	TierSmall

	// TierBig: Complex queries (5-15s latency)
	// Examples: Long-form content, debugging, refactoring
	// Model: 70B parameters (Llama-3.1-70B)
	TierBig

	// TierCoding: Code generation and analysis (3-8s latency)
	// Examples: Code completion, debugging, refactoring, test generation
	// Model: Qwen2.5-Coder-7B (specialized for code)
	TierCoding

	// TierOCR: Document OCR and parsing (2-5s latency)
	// Examples: PDF extraction, table parsing, handwriting recognition
	// Model: GOT-OCR 2.0 (General OCR Theory)
	TierOCR

	// TierDiffusion: Image generation (10-60s latency, HIGH energy)
	// Examples: Text-to-image, image-to-image, inpainting
	// Model: Stable Diffusion XL (requires GPU)
	TierDiffusion
)

// String returns the string representation of the TierType
func (t TierType) String() string {
	switch t {
	case TierMicro:
		return "micro"
	case TierSmall:
		return "small"
	case TierBig:
		return "big"
	case TierCoding:
		return "coding"
	case TierOCR:
		return "ocr"
	case TierDiffusion:
		return "diffusion"
	default:
		return "unknown"
	}
}

// TierFromString converts a tier string into a TierType. Unknown values fall back to TierSmall.
func TierFromString(tier string) TierType {
	switch tier {
	case "micro":
		return TierMicro
	case "small":
		return TierSmall
	case "big":
		return TierBig
	case "coding":
		return TierCoding
	case "ocr":
		return TierOCR
	case "diffusion":
		return TierDiffusion
	default:
		return TierSmall
	}
}

// NextUp returns the next larger tier if available, otherwise returns the current tier.
func (t TierType) NextUp() TierType {
	switch t {
	case TierMicro:
		return TierSmall
	case TierSmall:
		return TierBig
	default:
		return t
	}
}

// NextDown returns the next smaller tier if available, otherwise returns the current tier.
func (t TierType) NextDown() TierType {
	switch t {
	case TierBig:
		return TierSmall
	case TierSmall:
		return TierMicro
	default:
		return t
	}
}

// ModelName returns the model identifier for this tier from configuration
//
// Configuration keys:
//   - TierMicro: LLMD_MICRO_MODEL (default: "meta-llama/Llama-3.2-1B-Instruct")
//   - TierSmall: LLMD_SMALL_MODEL (default: "meta-llama/Llama-3.1-8B-Instruct")
//   - TierBig: LLMD_BIG_MODEL (default: "meta-llama/Llama-3.1-70B-Instruct")
//
// Falls back to small tier model if tier is unknown
func (t TierType) ModelName() string {
	switch t {
	case TierMicro:
		model := viper.GetString("LLMD_MICRO_MODEL")
		if model == "" {
			return "meta-llama/Llama-3.2-1B-Instruct" // Default micro model
		}
		return model
	case TierSmall:
		model := viper.GetString("LLMD_SMALL_MODEL")
		if model == "" {
			return "meta-llama/Llama-3.1-8B-Instruct" // Default small model
		}
		return model
	case TierBig:
		model := viper.GetString("LLMD_BIG_MODEL")
		if model == "" {
			return "meta-llama/Llama-3.1-70B-Instruct" // Default big model
		}
		return model
	default:
		// Fallback to small tier for unknown tiers
		model := viper.GetString("LLMD_SMALL_MODEL")
		if model == "" {
			return "meta-llama/Llama-3.1-8B-Instruct"
		}
		return model
	}
}
