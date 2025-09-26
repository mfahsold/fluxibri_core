// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestLLMServiceLinks(t *testing.T) {
	RequireLlamaEnv(t)
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "test", "-c", "./pkg/llm_service")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	if bytes.Contains(out, []byte("undefined")) && strings.Contains(string(out), "ggml") {
		t.Fatalf("linker unresolved ggml symbols:\n%s", out)
	}
}
