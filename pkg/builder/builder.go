// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package builder

import (
	"fmt"
	"io"
	"os"
)

// Stdout is the standard output writer for builder operations
var Stdout io.Writer = os.Stdout

// Stderr is the standard error writer for builder operations
var Stderr io.Writer = os.Stderr

// SetupOptions contains options for setting up the builder
type SetupOptions struct {
	Builder   string
	NodesFile string
	DryRun    bool
	Verbose   bool
}

// Setup configures the buildx builder
func Setup(opts SetupOptions) error {
	// Stub implementation - no-op for now
	return nil
}

// Build builds container images using buildx
func Build(builderName, platform string, registry bool, verbose bool) error {
	// Stub implementation - print what would be done
	if verbose {
		fmt.Fprintf(Stdout, "Would build with builder: %s, platform: %s, registry: %v\n", builderName, platform, registry)
	}
	// Stub implementation - always succeed
	return nil
}

// HostPlatform returns the host platform string
func HostPlatform() string {
	// Stub implementation - return a common platform
	return "linux/amd64"
}

// NormalizePlatforms normalizes platform strings
func NormalizePlatforms(platforms string) string {
	// Stub implementation - return as-is for now
	return platforms
}
