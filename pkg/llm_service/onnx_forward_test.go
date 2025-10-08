// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx

package llm_service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestForwardRuns(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Test ONNX Model")
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	testutil.AssertNoError(t, err, "should read ONNX base64 data file")
	raw, err := base64.StdEncoding.DecodeString(string(data))
	testutil.AssertNoError(t, err, "should decode base64 ONNX data")

	tmpDir := t.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	err = os.WriteFile(modelPath, raw, 0o644)
	testutil.AssertNoError(t, err, "should write ONNX model to temp file")
	logger.SectionEnd("Load Test ONNX Model")

	logger.SectionStart("Create ONNX Service")
	svc, err := NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "should create ONNX service")
	defer svc.Close()
	logger.SectionEnd("Create ONNX Service")

	logger.SectionStart("Execute Forward Pass")
	o := svc.(*onnxService)
	logits, states, err := forward(o.session, []int64{0}, o.past)
	testutil.AssertNoError(t, err, "forward pass should succeed")
	logger.SectionEnd("Execute Forward Pass")

	logger.SectionStart("Validate Forward Results")
	testutil.AssertTrue(t, len(logits) > 0, "should return logits from forward pass")
	testutil.AssertEqual(t, len(states), len(o.past), "should return correct number of past states")
	logger.Success("ONNX forward pass working correctly")
	logger.SectionEnd("Validate Forward Results")
}
