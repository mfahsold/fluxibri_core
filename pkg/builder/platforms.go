// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"fmt"
	"runtime"
	"strings"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
)

// HostPlatform returns the docker platform string that matches the local
// machine architecture. Tests can override the detected value via the
// FLUXIBRI_HOST_PLATFORM environment variable.
func HostPlatform() string {
	if override := strings.TrimSpace(cfgpkg.GetStringWithFallback("FLUXIBRI_HOST_PLATFORM", cfgpkg.GetEnvDirect("FLUXIBRI_HOST_PLATFORM"))); override != "" {
		return strings.ToLower(override)
	}

	arch := runtime.GOARCH
	switch arch {
	case "amd64", "arm64", "ppc64le", "s390x", "riscv64", "386":
		return fmt.Sprintf("linux/%s", arch)
	case "arm":
		variant := sanitizeArmVariant(cfgpkg.GetEnvDirect("GOARM"))
		return fmt.Sprintf("linux/arm/v%s", variant)
	default:
		return strings.ToLower(fmt.Sprintf("linux/%s", arch))
	}
}

// NormalizePlatforms ensures the returned comma-separated list contains the
// host platform at least once and removes duplicates/whitespace.
func NormalizePlatforms(platforms string) string {
	host := HostPlatform()
	platforms = strings.TrimSpace(platforms)
	if platforms == "" {
		return host
	}

	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, part := range strings.Split(platforms, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		if !seen[p] {
			out = append(out, p)
			seen[p] = true
		}
	}
	if !seen[host] {
		out = append(out, host)
	}
	if len(out) == 0 {
		out = append(out, host)
	}
	return strings.Join(out, ",")
}

func sanitizeArmVariant(in string) string {
	in = strings.TrimSpace(in)
	digits := strings.Builder{}
	for _, r := range in {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return "7"
	}
	return digits.String()
}
