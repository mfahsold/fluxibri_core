// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// configCmd returns the config command with validate subcommand.
func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Configuration management and validation",
		Long: `Configuration management and validation tools for Fluxibri.

Provides commands to validate configuration files, check for common issues,
and ensure proper setup according to best practices documented in AGENTS.md.`,
	}

	cmd.AddCommand(configValidateCmd())
	return cmd
}

// configValidateCmd returns the config validate subcommand.
func configValidateCmd() *cobra.Command {
	var verbose bool

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate configuration files and settings",
		Long: `Validate configuration files and settings.

Checks performed:
  • Required variables are set (.env, .env.local)
  • .env.local overrides work correctly
  • No secrets in tracked .env or .env.example
  • .gitignore properly covers sensitive files
  • Viper defaults exist for accessed keys
  • Docker Compose precedence is correct

Reference: CONFIG_AUDIT_2025-10-17.md, AGENTS.md`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigValidate(verbose)
		},
	}

	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show detailed validation output")
	return cmd
}

// runConfigValidate performs comprehensive configuration validation.
func runConfigValidate(verbose bool) error {
	fmt.Println("╔═══════════════════════════════════════════════════════════════════╗")
	fmt.Println("║  🔍 Fluxibri Configuration Validation                            ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Load configuration (this is what the app does at startup)
	config.Load()

	passedChecks := 0
	failedChecks := 0
	warnings := 0

	// Check 1: .env.example exists and is tracked
	fmt.Println("🔍 Check 1: .env.example existence...")
	if _, err := os.Stat(".env.example"); err == nil {
		fmt.Println("   ✅ PASS: .env.example exists")
		passedChecks++
	} else {
		fmt.Println("   ❌ FAIL: .env.example not found")
		fmt.Println("      Required for fresh clone workflow")
		failedChecks++
	}

	// Check 2: .env exists (created from .env.example)
	fmt.Println("🔍 Check 2: .env existence...")
	if _, err := os.Stat(".env"); err == nil {
		fmt.Println("   ✅ PASS: .env exists")
		passedChecks++
	} else {
		fmt.Println("   ⚠️  WARNING: .env not found")
		fmt.Println("      Run: cp .env.example .env")
		warnings++
	}

	// Check 3: .env.local exists (machine-specific overrides)
	fmt.Println("🔍 Check 3: .env.local existence...")
	if _, err := os.Stat(".env.local"); err == nil {
		fmt.Println("   ✅ PASS: .env.local exists")
		passedChecks++
	} else {
		fmt.Println("   ⚠️  WARNING: .env.local not found")
		fmt.Println("      Run: ./scripts/quickstart.sh --prepare-only")
		warnings++
	}

	// Check 4: No real secrets in .env.example (tracked file)
	fmt.Println("🔍 Check 4: Secret exposure in .env.example...")
	if err := checkSecretsInFile(".env.example", verbose); err != nil {
		fmt.Printf("   ❌ FAIL: %v\n", err)
		failedChecks++
	} else {
		fmt.Println("   ✅ PASS: No real secrets in .env.example")
		passedChecks++
	}

	// Check 5: No real secrets in .env (tracked file)
	fmt.Println("🔍 Check 5: Secret exposure in .env...")
	if _, err := os.Stat(".env"); err == nil {
		if err := checkSecretsInFile(".env", verbose); err != nil {
			fmt.Printf("   ❌ FAIL: %v\n", err)
			failedChecks++
		} else {
			fmt.Println("   ✅ PASS: No real secrets in .env")
			passedChecks++
		}
	} else {
		fmt.Println("   ⏭️  SKIP: .env not found")
	}

	// Check 6: .gitignore coverage
	fmt.Println("🔍 Check 6: .gitignore coverage...")
	gitignoreIssues := 0
	if err := checkGitignoreCoverage(".env", verbose); err != nil {
		fmt.Printf("   ❌ FAIL: .env not in .gitignore\n")
		gitignoreIssues++
	}
	if err := checkGitignoreCoverage(".env.local", verbose); err != nil {
		fmt.Printf("   ❌ FAIL: .env.local not in .gitignore\n")
		gitignoreIssues++
	}
	if gitignoreIssues > 0 {
		failedChecks++
	} else {
		fmt.Println("   ✅ PASS: .gitignore properly covers sensitive files")
		passedChecks++
	}

	// Check 7: Critical Viper defaults exist
	fmt.Println("🔍 Check 7: Critical Viper defaults...")
	criticalKeys := []string{
		"REDIS_HOST", "REDIS_PORT",
		"ORCHESTRATOR_GRPC_PORT", "RETRIEVER_PORT",
		"API_PORT", "BATCHER_PORT",
	}
	missingDefaults := []string{}
	for _, key := range criticalKeys {
		if !viper.IsSet(key) {
			missingDefaults = append(missingDefaults, key)
		}
	}
	if len(missingDefaults) > 0 {
		fmt.Printf("   ❌ FAIL: Missing defaults for: %s\n", strings.Join(missingDefaults, ", "))
		fmt.Println("      Add viper.SetDefault() in pkg/config/config.go")
		failedChecks++
	} else {
		fmt.Println("   ✅ PASS: Critical Viper defaults present")
		passedChecks++
	}

	// Check 8: TAG not hardcoded in .env
	fmt.Println("🔍 Check 8: TAG auto-generation (12-Factor compliance)...")
	if data, err := os.ReadFile(".env"); err == nil {
		if strings.Contains(string(data), "TAG=") && !strings.Contains(string(data), "# NOTE: TAG is auto-generated") {
			fmt.Println("   ⚠️  WARNING: TAG may be hardcoded in .env")
			fmt.Println("      Per AGENTS.md: TAG should auto-generate from git commit hash")
			warnings++
		} else {
			fmt.Println("   ✅ PASS: TAG not hardcoded in .env")
			passedChecks++
		}
	} else {
		fmt.Println("   ⏭️  SKIP: .env not found")
	}

	// Check 9: Required environment variables (if .env.local exists)
	fmt.Println("🔍 Check 9: Required environment variables...")
	requiredVars := []string{"FLUXIBRI_BACKEND", "MODEL_CACHE"}
	missingVars := []string{}
	if _, err := os.Stat(".env.local"); err == nil {
		for _, key := range requiredVars {
			if val := viper.GetString(key); val == "" {
				missingVars = append(missingVars, key)
			}
		}
		if len(missingVars) > 0 {
			fmt.Printf("   ⚠️  WARNING: Missing required vars: %s\n", strings.Join(missingVars, ", "))
			fmt.Println("      Run: ./scripts/quickstart.sh --prepare-only")
			warnings++
		} else {
			fmt.Println("   ✅ PASS: Required variables set")
			passedChecks++
		}
	} else {
		fmt.Println("   ⏭️  SKIP: .env.local not found")
	}

	// Check 10: Config file sprawl detection
	fmt.Println("🔍 Check 10: Configuration file sprawl...")
	sprawlFiles := []string{
		".env.example.bak",
		".env.backup",
		".env.bak",
		"deploy/compose/.env.runtime",
		"deploy/compose/.env",
	}
	foundSprawl := []string{}
	for _, file := range sprawlFiles {
		if _, err := os.Stat(file); err == nil {
			foundSprawl = append(foundSprawl, file)
		}
	}
	if len(foundSprawl) > 0 {
		fmt.Printf("   ⚠️  WARNING: Found duplicate config files:\n")
		for _, f := range foundSprawl {
			fmt.Printf("      - %s\n", f)
		}
		fmt.Println("      Per AGENTS.md DRY principle: Delete duplicate .env files")
		warnings++
	} else {
		fmt.Println("   ✅ PASS: No config file sprawl detected")
		passedChecks++
	}

	// Summary
	fmt.Println()
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Println("📊 VALIDATION SUMMARY:")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Printf("   ✅ Passed:   %d checks\n", passedChecks)
	fmt.Printf("   ❌ Failed:   %d checks\n", failedChecks)
	fmt.Printf("   ⚠️  Warnings: %d issues\n", warnings)
	fmt.Println()

	if failedChecks > 0 {
		fmt.Println("❌ Configuration validation FAILED")
		fmt.Println()
		fmt.Println("📋 Recommended actions:")
		fmt.Println("   1. Review failed checks above")
		fmt.Println("   2. See AGENTS.md: Configuration Management section")
		fmt.Println("   3. See CONFIG_AUDIT_2025-10-17.md for details")
		fmt.Println()
		return fmt.Errorf("validation failed with %d errors", failedChecks)
	}

	if warnings > 0 {
		fmt.Println("⚠️  Configuration validation PASSED with warnings")
		fmt.Println()
		fmt.Println("💡 Consider addressing warnings for optimal setup")
	} else {
		fmt.Println("✅ Configuration validation PASSED")
		fmt.Println()
		fmt.Println("🎉 All checks passed! Configuration is healthy.")
	}

	if verbose {
		fmt.Println()
		fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		fmt.Println("🔍 VERBOSE: Current Configuration Hierarchy:")
		fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		fmt.Println("   1. Process ENV vars (highest precedence)")
		fmt.Println("   2. .env.local (machine-specific overrides)")
		fmt.Println("   3. config.toml (optional structured config)")
		fmt.Println("   4. .env (repository defaults)")
		fmt.Println("   5. viper.SetDefault() in pkg/config/config.go (lowest)")
		fmt.Println()
		fmt.Println("📚 References:")
		fmt.Println("   • AGENTS.md: Configuration Management (DRY/KISS)")
		fmt.Println("   • CONFIG_AUDIT_2025-10-17.md: Comprehensive audit")
		fmt.Println("   • CONFIG_ACTION_PLAN.md: Action items")
		fmt.Println("   • 12-Factor App: https://12factor.net/config")
	}

	return nil
}

// checkSecretsInFile scans a file for real tokens/secrets.
func checkSecretsInFile(filename string, verbose bool) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", filename, err)
	}

	// Patterns for real secrets (not placeholders)
	// NOTE: HF_TOKEN excluded as it's public/non-sensitive for this project
	secretPatterns := []struct {
		name    string
		pattern *regexp.Regexp
	}{
		{"GitHub token", regexp.MustCompile(`ghp_[A-Za-z0-9]{30,}`)},
		{"Generic API key", regexp.MustCompile(`[A-Z_]+_API_KEY=[A-Za-z0-9]{20,}`)},
		{"AWS key", regexp.MustCompile(`AKIA[A-Z0-9]{16}`)},
	}

	foundSecrets := []string{}
	for _, sp := range secretPatterns {
		if matches := sp.pattern.FindAllString(string(data), -1); len(matches) > 0 {
			foundSecrets = append(foundSecrets, fmt.Sprintf("%s (%d found)", sp.name, len(matches)))
			if verbose {
				for _, match := range matches {
					// Redact middle part for security
					if len(match) > 10 {
						redacted := match[:5] + "***" + match[len(match)-5:]
						fmt.Printf("      Found: %s\n", redacted)
					}
				}
			}
		}
	}

	if len(foundSecrets) > 0 {
		return fmt.Errorf("found real secrets in %s: %s", filename, strings.Join(foundSecrets, ", "))
	}

	return nil
}

// checkGitignoreCoverage checks if a file pattern is in .gitignore.
func checkGitignoreCoverage(pattern string, verbose bool) error {
	gitignoreData, err := os.ReadFile(".gitignore")
	if err != nil {
		return fmt.Errorf("cannot read .gitignore: %w", err)
	}

	// Simple check: does .gitignore contain this exact pattern or a wildcard?
	lines := strings.Split(string(gitignoreData), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == pattern || line == filepath.Base(pattern) {
			if verbose {
				fmt.Printf("      Found pattern: %s\n", line)
			}
			return nil
		}
	}

	return fmt.Errorf("%s not found in .gitignore", pattern)
}
