// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestSmokeSetupBuildxBuilderEmptyCacheDir(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "builder", "setup", "--dry-run")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CACHE_DIR=", "CGO_ENABLED=1")
	if err := cmd.Run(); err != nil {
		t.Fatalf("setup failed with empty CACHE_DIR: %v", err)
	}
}
