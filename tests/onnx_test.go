// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx

package tests

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestONNXServiceGenerate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	repoRoot, err := filepath.Abs("..")
	testutil.AssertNoError(t, err, "get repository root path")

	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	testutil.AssertNoError(t, err, "read ONNX base64 data file")

	raw, err := base64.StdEncoding.DecodeString(string(data))
	testutil.AssertNoError(t, err, "decode base64 ONNX data")

	tmpDir := t.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		testutil.AssertNoError(t, err, "write ONNX model to temp file")
	}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Model Loading")
	svc, err := llmservice.NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "load ONNX model")
	defer svc.Close()
	logger.SectionEnd("Model Loading")

	logger.SectionStart("Text Generation")
	var out string
	if err := svc.Generate("hello world", llmservice.GenerateOptions{}, func(tok string) bool {
		out += tok
		return true
	}); err != nil {
		testutil.AssertNoError(t, err, "generate text from ONNX model")
	}

	testutil.AssertEqual(t, "hello world ", out, "generated output")
	logger.Success("ONNX text generation completed successfully")
	logger.SectionEnd("Text Generation")
}
