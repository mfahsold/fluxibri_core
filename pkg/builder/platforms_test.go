// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import "testing"

func TestHostPlatformOverride(t *testing.T) {
	t.Setenv("FLUXIBRI_HOST_PLATFORM", "linux/test-arch")
	if got := HostPlatform(); got != "linux/test-arch" {
		t.Fatalf("expected override to be respected, got %q", got)
	}
}

func TestNormalizePlatformsAddsHost(t *testing.T) {
	t.Setenv("FLUXIBRI_HOST_PLATFORM", "linux/arm64")
	got := NormalizePlatforms("linux/amd64")
	if got != "linux/amd64,linux/arm64" {
		t.Fatalf("expected host platform appended, got %q", got)
	}
}

func TestNormalizePlatformsDeduplicates(t *testing.T) {
	t.Setenv("FLUXIBRI_HOST_PLATFORM", "linux/amd64")
	got := NormalizePlatforms(" linux/AMD64 , linux/amd64 ,")
	if got != "linux/amd64" {
		t.Fatalf("expected deduplicated amd64, got %q", got)
	}
}

func TestNormalizePlatformsUsesHostWhenEmpty(t *testing.T) {
	t.Setenv("FLUXIBRI_HOST_PLATFORM", "linux/riscv64")
	got := NormalizePlatforms("")
	if got != "linux/riscv64" {
		t.Fatalf("expected host when empty, got %q", got)
	}
}
