// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"github.com/spf13/viper"
)

// ClassifierConfig holds regex patterns and keywords for query classification
type ClassifierConfig struct {
	VisionKeywords    []string `mapstructure:"vision_keywords"`
	CodeKeywords      []string `mapstructure:"code_keywords"`
	DiffusionKeywords []string `mapstructure:"diffusion_keywords"`
	MathThreshold     float32  `mapstructure:"math_threshold"`
}

// DefaultClassifierConfig returns the default configuration
func DefaultClassifierConfig() ClassifierConfig {
	return ClassifierConfig{
		VisionKeywords:    []string{"image", "picture", "photo", "describe", "visual", "look at", "sight", "video"},
		CodeKeywords:      []string{"func", "class", "def", "module", "struct", "interface", "export", "import", "package", "sql", "git", "bash"},
		DiffusionKeywords: []string{"generate an image", "paint", "draw", "diffusion", "create a picture", "rendering"},
		MathThreshold:     0.5,
	}
}

// LoadClassifierConfig loads the configuration from Viper
func LoadClassifierConfig() ClassifierConfig {
	var cfg ClassifierConfig
	if err := viper.UnmarshalKey("orchestrator.classifier", &cfg); err != nil {
		return DefaultClassifierConfig()
	}
	return cfg
}
