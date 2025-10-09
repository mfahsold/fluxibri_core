// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"log"
	"time"
)

// ExampleUsage demonstrates how to use the new structured configuration system
// This file shows practical examples of the enhanced configuration features
func ExampleUsage() {
	fmt.Println("=== Fluxibri Configuration Enhancement Demo ===")

	// Example 1: Create a structured configuration
	fmt.Println("1. Creating structured configuration...")
	config := FluxibriConfig{
		Core: CoreConfig{
			Environment:  "development",
			LogLevel:     "info",
			DocRoot:      "/docs",
			ContextStore: "warp",
		},
		Redis: RedisConfig{
			Host:     "localhost",
			Port:     6379,
			PoolSize: 10,
		},
		Workers: WorkerConfig{
			Threads: 4,
			JobQueues: JobQueueConfig{
				Micro: "jobs.micro",
				Small: "jobs.small",
				Big:   "jobs.big",
				Voice: "jobs.voice",
			},
		},
		Models: ModelConfig{
			Cache: ModelCacheConfig{
				Directory: "/models",
			},
		},
	}

	// Example 2: Validate the configuration
	fmt.Println("2. Validating configuration...")
	result := ValidateConfiguration(&config)

	if result.Valid {
		fmt.Println("✅ Configuration is valid!")
	} else {
		fmt.Println("❌ Configuration has errors:")
		for _, err := range result.Errors {
			fmt.Printf("  • %s: %s\n", err.Field, err.Message)
			if err.Suggestion != "" {
				fmt.Printf("    Suggestion: %s\n", err.Suggestion)
			}
		}
	}

	// Show warnings if any
	if len(result.Warnings) > 0 {
		fmt.Println("\n⚠️  Warnings:")
		for _, warning := range result.Warnings {
			fmt.Printf("  • %s: %s\n", warning.Field, warning.Message)
		}
	}

	// Example 3: Demonstrate helper methods
	fmt.Println("\n3. Using configuration helper methods...")
	fmt.Printf("Default timeout: %v\n", config.Workers.GetTimeout("default"))
	fmt.Printf("Micro worker timeout: %v\n", config.Workers.GetTimeout("micro"))
	fmt.Printf("Micro job queue: %s\n", config.Workers.GetJobQueue("micro"))

	// Example 4: Feature flags
	fmt.Println("\n4. Feature flag usage...")
	features := FeatureFlag{Enabled: true, Description: "Web research functionality"}
	fmt.Printf("Web research feature: %s (%s)\n", features.String(), features.Description)

	// Example 5: Show validation output formatting
	fmt.Println("\n5. Validation result formatting...")
	output := PrintValidationResult(result)
	fmt.Println(output)

	fmt.Println("=== Demo Complete ===")
}

// ValidateCurrentConfig demonstrates how to validate the current running configuration
// This would be used in production to validate configuration at startup
func ValidateCurrentConfig() error {
	// This would load the actual configuration from Viper
	// For now, we'll create a sample configuration that matches typical usage

	config := FluxibriConfig{
		Core: CoreConfig{
			Environment:  "development",
			LogLevel:     "info",
			DocRoot:      "./docs",
			ContextStore: "warp",
		},
		Redis: RedisConfig{
			Host:          "localhost",
			Port:          6379,
			PoolSize:      100,
			ContainerName: "redis-stack",
		},
		Workers: WorkerConfig{
			Threads: 6,
			JobQueues: JobQueueConfig{
				Micro: "jobs.micro",
				Small: "jobs.small",
				Big:   "jobs.big",
				Voice: "jobs.voice",
			},
			Timeouts: TimeoutConfig{
				Default: 180 * time.Second,
				Micro:   10 * time.Second,
				Small:   30 * time.Second,
				Big:     180 * time.Second,
			},
		},
		Models: ModelConfig{
			Cache: ModelCacheConfig{
				Directory: "./models",
			},
		},
		WebResearch: WebResearchConfig{
			Enabled:            false, // Disabled by default
			ProviderPriority:   []string{"brave", "searxng"},
			MaxParallelFetches: 3,
			MaxSnippets:        6,
			UserAgent:          "FluxibriWebResearch/1.0 (+https://fluxibri.ai)",
		},
	}

	result := ValidateConfiguration(&config)
	if !result.Valid {
		return fmt.Errorf("configuration validation failed:\n%s", PrintValidationResult(result))
	}

	log.Printf("Configuration validation successful: %s", PrintValidationResult(result))
	return nil
}

// ExamplePartialValidation shows how to validate only specific parts of configuration
// This is useful during development when only some settings are being tested
func ExamplePartialValidation() {
	fmt.Println("=== Partial Configuration Validation Demo ===")

	// Create a partial configuration (only some fields set)
	partialConfig := FluxibriConfig{
		Core: CoreConfig{
			Environment: "production", // This should trigger a warning in partial validation
		},
		Redis: RedisConfig{
			Port: 6379, // Valid port
		},
		Workers: WorkerConfig{
			Threads: 0, // This should trigger an error
		},
	}

	fmt.Println("Validating partial configuration...")
	result := ValidatePartialConfig(&partialConfig)

	if result.Valid {
		fmt.Println("✅ Partial configuration is valid!")
	} else {
		fmt.Println("❌ Partial configuration has issues:")
		for _, err := range result.Errors {
			fmt.Printf("  • %s: %s\n", err.Field, err.Message)
		}
	}

	fmt.Println("\n=== Partial Validation Demo Complete ===")
}
