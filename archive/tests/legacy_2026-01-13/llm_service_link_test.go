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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestLLMServiceLinks(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Build Environment")
	// RequireLlamaEnv(t) // Commented out - llama library archived
	logger.SectionEnd("Setup Build Environment")

	logger.SectionStart("Compile LLM Service Package")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "test", "-c", "./pkg/llm_service")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "compilation should succeed")
	logger.SectionEnd("Compile LLM Service Package")

	logger.SectionStart("Check Linker Resolution")
	if bytes.Contains(out, []byte("undefined")) && strings.Contains(string(out), "ggml") {
		testutil.AssertFalse(t, true, "linker unresolved ggml symbols: %s", out)
	}
	logger.Success("LLM service linking test passed - no unresolved ggml symbols")
	logger.SectionEnd("Check Linker Resolution")
}
