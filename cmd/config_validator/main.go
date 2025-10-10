// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

func main() {
	var (
		configFile = flag.String("config", "", "Path to config file to validate")
		generate   = flag.Bool("generate", false, "Generate example configuration")
		output     = flag.String("output", "", "Output file for generated config")
		verbose    = flag.Bool("verbose", false, "Verbose output")
		jsonOutput = flag.Bool("json", false, "JSON output format")
		strict     = flag.Bool("strict", false, "Treat warnings as errors")
	)
	flag.Parse()

	// Initialize logging
	logging.Init("info")

	if *generate {
		generateExampleConfig(*output, *jsonOutput)
		return
	}

	if *configFile == "" {
		fmt.Fprintf(os.Stderr, "Usage: %s -config <file> [options]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "       %s -generate [options]\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(1)
	}

	if err := validateConfigFile(*configFile, *verbose, *jsonOutput, *strict); err != nil {
		fmt.Fprintf(os.Stderr, "Configuration validation failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("✅ Configuration is valid")
}

func validateConfigFile(configPath string, verbose, jsonOutput, strict bool) error {
	// Load the configuration file
	if !filepath.IsAbs(configPath) {
		absPath, err := filepath.Abs(configPath)
		if err != nil {
			return fmt.Errorf("failed to resolve config path: %w", err)
		}
		configPath = absPath
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return fmt.Errorf("config file not found: %s", configPath)
	}

	// Load structured configuration
	cfg, err := config.LoadStructuredFromFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Validate configuration
	result := config.ValidateConfiguration(cfg)

	// Handle output
	if jsonOutput {
		return outputJSON(result, verbose)
	}

	return outputText(result, verbose, strict)
}

func outputText(result *config.ValidationResult, verbose, strict bool) error {
	if result.Valid {
		fmt.Println("✅ Configuration is valid")
	} else {
		fmt.Println("❌ Configuration has errors:")
		for _, err := range result.Errors {
			fmt.Printf("  • %s: %s\n", err.Field, err.Message)
			if err.Suggestion != "" {
				fmt.Printf("    Suggestion: %s\n", err.Suggestion)
			}
		}
	}

	if verbose && len(result.Warnings) > 0 {
		fmt.Println("\n⚠️  Warnings:")
		for _, warning := range result.Warnings {
			fmt.Printf("  • %s: %s\n", warning.Field, warning.Message)
			if warning.Suggestion != "" {
				fmt.Printf("    Suggestion: %s\n", warning.Suggestion)
			}
		}
	}

	if !result.Valid || (strict && len(result.Warnings) > 0) {
		return fmt.Errorf("configuration validation failed")
	}

	return nil
}

func outputJSON(result *config.ValidationResult, verbose bool) error {
	type jsonResult struct {
		Valid    bool                     `json:"valid"`
		Errors   []config.ValidationError `json:"errors,omitempty"`
		Warnings []config.ValidationError `json:"warnings,omitempty"`
	}

	jsonRes := jsonResult{
		Valid:  result.Valid,
		Errors: result.Errors,
	}

	if verbose {
		jsonRes.Warnings = result.Warnings
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(jsonRes)
}

func generateExampleConfig(outputPath string, jsonFormat bool) {
	example := config.GenerateExampleConfig()

	if outputPath == "" {
		outputPath = "config.example.toml"
		if jsonFormat {
			outputPath = "config.example.json"
		}
	}

	var data []byte
	var err error

	if jsonFormat {
		data, err = json.MarshalIndent(example, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to marshal example config: %v\n", err)
			os.Exit(1)
		}
	} else {
		// For TOML, we'd need a TOML library, for now just show JSON
		data, err = json.MarshalIndent(example, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to marshal example config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Note: TOML output not implemented yet, generating JSON instead.\n")
		fmt.Printf("Rename to %s and convert to TOML format.\n\n", outputPath)
	}

	if err := os.WriteFile(outputPath, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write example config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Generated example configuration: %s\n", outputPath)
}
