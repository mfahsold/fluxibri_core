// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestLlamaFlagsCommand(t *testing.T) {
	RequireLlamaEnv(t)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("unable to resolve repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	cmdPath := filepath.Join(repoRoot, "cmd", "llama_flags")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", cmdPath)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	s := string(out)
	if !strings.Contains(s, "CGO_CFLAGS") || !strings.Contains(s, "CGO_LDFLAGS") {
		t.Fatalf("unexpected output: %s", s)
	}
}
