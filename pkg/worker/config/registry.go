// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides centralized configuration management for all worker types.
// This eliminates duplication of configuration patterns across worker implementations.
package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// WorkerConfigTemplate defines the configuration template for a worker tier.
type WorkerConfigTemplate struct {
	// Core configuration
	Tier         string
	ModelEnv     string
	AltModelEnv  string
	QueueEnv     string
	DefaultQueue string

	// Operational settings
	HealthPort     int
	DefaultThreads int
	Backends       []string

	// Environment variables to set
	Environment map[string]string

	// Feature flags
	EnableStreaming bool
	EnableKVCache   bool
	EnableLatentOps bool
}

var configRegistry = make(map[string]*WorkerConfigTemplate)

// GetConfig retrieves the configuration template for the specified tier.
func GetConfig(tier string) (*WorkerConfigTemplate, error) {
	template, exists := configRegistry[tier]
	if !exists {
		return nil, fmt.Errorf("unknown worker tier: %s", tier)
	}
	return template, nil
}

// ApplyEnvironment applies tier-specific environment variables.
func (c *WorkerConfigTemplate) ApplyEnvironment() {
	for key, value := range c.Environment {
		// Only set if not already set by user
		if viper.GetString(key) == "" {
			viper.Set(key, value)
		}
	}
}

// ValidateConfig validates the configuration for this tier.
func (c *WorkerConfigTemplate) ValidateConfig() error {
	var errors []string

	if c.Tier == "" {
		errors = append(errors, "tier is required")
	}

	if c.QueueEnv == "" && c.DefaultQueue == "" {
		errors = append(errors, "either QueueEnv or DefaultQueue must be specified")
	}

	if c.ModelEnv == "" {
		errors = append(errors, "ModelEnv is required")
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed for %s tier:\n%s",
			c.Tier, strings.Join(errors, "\n"))
	}

	return nil
}

// GetQueueName returns the queue name for this tier, checking environment first.
func (c *WorkerConfigTemplate) GetQueueName() string {
	if c.QueueEnv != "" {
		if queue := viper.GetString(c.QueueEnv); queue != "" {
			return queue
		}
	}
	return c.DefaultQueue
}
