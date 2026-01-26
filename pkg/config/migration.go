// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// MigrationHelper assists with migrating from direct viper access to structured configuration
type MigrationHelper struct {
	accessors *ConfigAccessors
}

// NewMigrationHelper creates a new migration helper
func NewMigrationHelper() *MigrationHelper {
	return &MigrationHelper{
		accessors: GetConfigAccessors(),
	}
}

// AnalyzeFile analyzes a Go file for direct viper usage that should be migrated
func (mh *MigrationHelper) AnalyzeFile(filePath string) (*MigrationAnalysis, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	analysis := &MigrationAnalysis{
		FilePath: filePath,
		Issues:   make([]MigrationIssue, 0),
	}

	// Find direct viper.GetString calls
	viperGetPattern := regexp.MustCompile(`viper\.GetString\(["']([^"']+)["']\)`)
	matches := viperGetPattern.FindAllStringSubmatch(string(content), -1)

	for _, match := range matches {
		if len(match) >= 2 {
			key := match[1]
			analysis.Issues = append(analysis.Issues, MigrationIssue{
				Type:        "viper.GetString",
				Key:         key,
				LineContent: match[0],
				Suggestion:  mh.suggestStructuredAccess(key),
			})
		}
	}

	// Find viper.GetInt calls
	viperGetIntPattern := regexp.MustCompile(`viper\.GetInt\(["']([^"']+)["']\)`)
	intMatches := viperGetIntPattern.FindAllStringSubmatch(string(content), -1)

	for _, match := range intMatches {
		if len(match) >= 2 {
			key := match[1]
			analysis.Issues = append(analysis.Issues, MigrationIssue{
				Type:        "viper.GetInt",
				Key:         key,
				LineContent: match[0],
				Suggestion:  mh.suggestStructuredAccess(key),
			})
		}
	}

	// Find viper.GetBool calls
	viperGetBoolPattern := regexp.MustCompile(`viper\.GetBool\(["']([^"']+)["']\)`)
	boolMatches := viperGetBoolPattern.FindAllStringSubmatch(string(content), -1)

	for _, match := range boolMatches {
		if len(match) >= 2 {
			key := match[1]
			analysis.Issues = append(analysis.Issues, MigrationIssue{
				Type:        "viper.GetBool",
				Key:         key,
				LineContent: match[0],
				Suggestion:  mh.suggestStructuredAccess(key),
			})
		}
	}

	return analysis, nil
}

// AnalyzeDirectory recursively analyzes all Go files in a directory
func (mh *MigrationHelper) AnalyzeDirectory(dirPath string) (*MigrationAnalysis, error) {
	analysis := &MigrationAnalysis{
		FilePath: dirPath,
		Issues:   make([]MigrationIssue, 0),
	}

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		fileAnalysis, err := mh.AnalyzeFile(path)
		if err != nil {
			logging.Logger.Sugar().Warnf("Failed to analyze file %s: %v", path, err)
			return nil
		}

		analysis.Issues = append(analysis.Issues, fileAnalysis.Issues...)
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	return analysis, nil
}

// suggestStructuredAccess suggests the structured configuration access pattern for a viper key
func (mh *MigrationHelper) suggestStructuredAccess(key string) string {

	switch {
	case key == "FLUXIBRI_BACKEND":
		return "accessors.LLMBackend()"
	case key == "LLAMA_SERVER_ENDPOINT":
		return "accessors.LLMServerEndpoint()"
	case key == "VLLM_ENDPOINT":
		return "accessors.VLLMEndpoint()"
	case key == "REDIS_HOST":
		return "accessors.RedisHost()"
	case key == "REDIS_PORT":
		return "accessors.RedisPort()"
	case key == "WEB_RESEARCH_ENABLED":
		return "accessors.WebResearchEnabled()"
	case key == "LATENT_REASONER_ENABLED":
		return "accessors.LatentReasonerEnabled()"
	case strings.HasPrefix(key, "MODEL_CACHE"):
		return fmt.Sprintf("accessors.ModelCacheDir() // for %s", key)
	case strings.HasSuffix(key, "_MODEL_PATH"):
		// Extract model name from key like SMALL_MODEL_PATH -> SmallModelPath
		modelName := strings.TrimSuffix(key, "_MODEL_PATH")
		modelName = strings.Title(strings.ToLower(modelName))
		return fmt.Sprintf("accessors.%sModelPath()", modelName)
	default:
		return fmt.Sprintf("accessors.%s() // NOTE: Structured accessor needed for key '%s'", strings.Title(strings.ToLower(key)), key)
	}
}

// MigrationAnalysis contains the results of analyzing code for migration opportunities
type MigrationAnalysis struct {
	FilePath string           `json:"file_path"`
	Issues   []MigrationIssue `json:"issues"`
}

// MigrationIssue represents a specific migration opportunity found in code
type MigrationIssue struct {
	Type        string `json:"type"`
	Key         string `json:"key"`
	LineContent string `json:"line_content"`
	Suggestion  string `json:"suggestion"`
}

// PrintAnalysis prints a human-readable analysis report
func (ma *MigrationAnalysis) PrintAnalysis() string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("Migration Analysis for: %s\n", ma.FilePath))
	sb.WriteString(fmt.Sprintf("Found %d migration opportunities:\n\n", len(ma.Issues)))

	for i, issue := range ma.Issues {
		sb.WriteString(fmt.Sprintf("%d. %s: %s\n", i+1, issue.Type, issue.Key))
		sb.WriteString(fmt.Sprintf("   Current: %s\n", issue.LineContent))
		sb.WriteString(fmt.Sprintf("   Suggested: %s\n\n", issue.Suggestion))
	}

	return sb.String()
}

// GenerateMigrationGuide creates a comprehensive migration guide
func (mh *MigrationHelper) GenerateMigrationGuide() string {
	guide := `
# Fluxibri Configuration Migration Guide

## Overview
This guide helps migrate from direct Viper access to structured configuration patterns.

## Migration Patterns

### Before (Direct Viper Access)
` + "```go" + `
backend := viper.GetString("FLUXIBRI_BACKEND")
endpoint := viper.GetString("LLAMA_SERVER_ENDPOINT")
redisHost := viper.GetString("REDIS_HOST")
` + "```" + `

### After (Structured Access)
` + "```go" + `
accessors := config.GetConfigAccessors()
backend := accessors.LLMBackend()
endpoint := accessors.LLMServerEndpoint()
redisHost := accessors.RedisHost()
` + "```" + `

## Common Migrations

| Viper Key | Structured Access |
|-----------|------------------|
| FLUXIBRI_BACKEND | accessors.LLMBackend() |
| LLAMA_SERVER_ENDPOINT | accessors.LLMServerEndpoint() |
| VLLM_ENDPOINT | accessors.VLLMEndpoint() |
| REDIS_HOST | accessors.RedisHost() |
| REDIS_PORT | accessors.RedisPort() |
| WEB_RESEARCH_ENABLED | accessors.WebResearchEnabled() |
| LATENT_REASONER_ENABLED | accessors.LatentReasonerEnabled() |

## Benefits of Migration

1. **Type Safety**: Compile-time checking of configuration access
2. **Better Validation**: Structured validation with detailed error messages
3. **Documentation**: Self-documenting configuration access patterns
4. **Maintainability**: Centralized configuration access logic

## Migration Steps

1. Add import: ` + "`github.com/mfahsold/fluxibri_core/pkg/config`" + `
2. Get accessors: ` + "`accessors := config.GetConfigAccessors()`" + `
3. Replace direct calls with accessor methods
4. Test configuration changes work correctly

## Example Migration

See ` + "`pkg/config/example_usage.go`" + ` for complete examples.
`

	return guide
}
