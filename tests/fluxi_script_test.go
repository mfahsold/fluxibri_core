// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/cliutils"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSelectLlamaImageFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Select Llama Image Fallback Test Setup")
	os.Unsetenv("LLAMA_SERVER_IMAGE")
	dir := t.TempDir()
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir)
	defer os.Setenv("PATH", oldPath)
	logger.Metric("temp_dir", dir, "path")

	logger.SectionEnd("Select Llama Image Fallback Test Setup")

	logger.SectionStart("Select Llama Image Fallback Execution")
	img, _ := cliutils.SelectLlamaImage()
	logger.Metric("selected_image", img, "text")

	expected := "ghcr.io/ggml-org/llama.cpp:server"
	testutil.AssertEqual(t, expected, img, "fallback image selection")
	logger.Success("Llama image fallback working correctly")

	logger.SectionEnd("Select Llama Image Fallback Execution")
}
