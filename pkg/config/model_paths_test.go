// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeModelEnv(t *testing.T) {
	home := filepath.Join("/tmp", "tester")
	t.Setenv("HOME", home)
	t.Setenv("MODEL_CACHE", "\"/fluxibri-models/cache\"")
	t.Setenv("SMALL_MODEL_PATH", "'/fluxibri-models/models/small.gguf'")

	values, changed := NormalizeModelEnv()

	wantCache := filepath.Join(home, "fluxibri-models", "cache")
	if got := values["MODEL_CACHE"]; got != wantCache {
		t.Fatalf("MODEL_CACHE normalized to %q, want %q", got, wantCache)
	}
	wantSmall := filepath.Join(home, "fluxibri-models", "models", "small.gguf")
	if got := values["SMALL_MODEL_PATH"]; got != wantSmall {
		t.Fatalf("SMALL_MODEL_PATH normalized to %q, want %q", got, wantSmall)
	}

	if env := os.Getenv("MODEL_CACHE"); env != wantCache {
		t.Fatalf("process env MODEL_CACHE = %q, want %q", env, wantCache)
	}
	if env := os.Getenv("SMALL_MODEL_PATH"); env != wantSmall {
		t.Fatalf("process env SMALL_MODEL_PATH = %q, want %q", env, wantSmall)
	}

	if !contains(changed, "MODEL_CACHE") || !contains(changed, "SMALL_MODEL_PATH") {
		t.Fatalf("expected both keys marked changed, got %v", changed)
	}
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}
