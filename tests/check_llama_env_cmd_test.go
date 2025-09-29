// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestCheckLlamaEnvCmd(t *testing.T) {
	RequireLlamaEnv(t)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("unable to resolve repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/check_llama_env")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
}
