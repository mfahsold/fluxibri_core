// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os/exec"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// GetBuildVersion returns the best available version identifier for worker service registration.
// Priority order: FLUXIBRI_VERSION, TAG, GIT_SHA, GIT_COMMIT, git rev-parse --short HEAD.
// Falls back to "unknown" with a warning log if nothing is available.
func GetBuildVersion() string {
	// Try environment/config sources first (reproducible builds)
	if version := viper.GetString("FLUXIBRI_VERSION"); version != "" {
		return version
	}
	if version := viper.GetString("TAG"); version != "" {
		return version
	}
	if sha := viper.GetString("GIT_SHA"); sha != "" {
		return sha
	}
	if sha := viper.GetString("GIT_COMMIT"); sha != "" {
		return sha
	}

	// Fallback to git command (development environments)
	if gitSha := getGitSHA(); gitSha != "" {
		return gitSha
	}

	// Absolute last resort - should not happen in production
	logging.Logger.Sugar().Warn("No version information available for worker registration - using 'unknown'")
	return "unknown"
}

// getGitSHA returns the short git SHA if available, empty string otherwise.
func getGitSHA() string {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// GetCommitHash returns the current git commit hash with uncommitted changes detection.
// Returns empty string if git is not available or not in a repository.
func GetCommitHash() string {
	commitHash := getGitSHA()
	if commitHash == "" {
		return ""
	}

	// Check for uncommitted changes and append -dirty suffix if found
	cmd := exec.Command("git", "status", "--porcelain")
	if output, err := cmd.Output(); err == nil {
		if len(strings.TrimSpace(string(output))) > 0 {
			commitHash += "-dirty"
		}
	}

	return commitHash
}
