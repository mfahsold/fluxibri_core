// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelupdate

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestLoadEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Save Original Viper State")
	// Save and restore viper state
	origSmallRepo := viper.GetString("SMALL_MODEL_REPO")
	origSmallPath := viper.GetString("SMALL_MODEL_PATH")
	origSmallSHA := viper.GetString("SMALL_MODEL_SHA256")
	origMicroRepo := viper.GetString("MICRO_MODEL_REPO")
	origMicroPath := viper.GetString("MICRO_MODEL_PATH")
	origMicroSHA := viper.GetString("MICRO_MODEL_SHA256")
	origBigRepo := viper.GetString("BIG_MODEL_REPO")
	origBigPath := viper.GetString("BIG_MODEL_PATH")
	origBigSHA := viper.GetString("BIG_MODEL_SHA256")
	origOnnxRepo := viper.GetString("ONNX_MODEL_REPO")
	origOnnxPath := viper.GetString("ONNX_MODEL_PATH")
	origOnnxSHA := viper.GetString("ONNX_MODEL_SHA256")
	defer func() {
		viper.Set("SMALL_MODEL_REPO", origSmallRepo)
		viper.Set("SMALL_MODEL_PATH", origSmallPath)
		viper.Set("SMALL_MODEL_SHA256", origSmallSHA)
		viper.Set("MICRO_MODEL_REPO", origMicroRepo)
		viper.Set("MICRO_MODEL_PATH", origMicroPath)
		viper.Set("MICRO_MODEL_SHA256", origMicroSHA)
		viper.Set("BIG_MODEL_REPO", origBigRepo)
		viper.Set("BIG_MODEL_PATH", origBigPath)
		viper.Set("BIG_MODEL_SHA256", origBigSHA)
		viper.Set("ONNX_MODEL_REPO", origOnnxRepo)
		viper.Set("ONNX_MODEL_PATH", origOnnxPath)
		viper.Set("ONNX_MODEL_SHA256", origOnnxSHA)
	}()
	logger.SectionEnd("Save Original Viper State")

	logger.SectionStart("Configure Test Environment")
	viper.Set("SMALL_MODEL_REPO", "repo1")
	viper.Set("SMALL_MODEL_PATH", "/tmp/m1")
	viper.Set("SMALL_MODEL_SHA256", "abc")
	viper.Set("MICRO_MODEL_REPO", "")
	viper.Set("MICRO_MODEL_PATH", "")
	viper.Set("MICRO_MODEL_SHA256", "")
	viper.Set("BIG_MODEL_REPO", "")
	viper.Set("BIG_MODEL_PATH", "")
	viper.Set("BIG_MODEL_SHA256", "")
	viper.Set("ONNX_MODEL_REPO", "")
	viper.Set("ONNX_MODEL_PATH", "")
	viper.Set("ONNX_MODEL_SHA256", "")
	logger.SectionEnd("Configure Test Environment")

	logger.SectionStart("Load Models from Environment")
	models, err := Load()
	testutil.AssertNoError(t, err, "loading models should succeed")
	testutil.AssertLen(t, models, 1, "should load exactly one model")
	logger.Metric("models_loaded", len(models), "count")
	logger.SectionEnd("Load Models from Environment")

	logger.SectionStart("Validate Loaded Model")
	expectedSrc := "repo1/resolve/main/m1"
	model := models[0]
	testutil.AssertEqual(t, model.Name, "small", "model name should be 'small'")
	testutil.AssertEqual(t, model.Src, expectedSrc, "model source should match expected")
	testutil.AssertEqual(t, model.Path, "/tmp/m1", "model path should match")
	testutil.AssertEqual(t, model.SHA256, "abc", "model SHA256 should match")
	logger.Success("Environment-based model loading working correctly")
	logger.SectionEnd("Validate Loaded Model")
}

func TestLoadYAML(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Test YAML File")
	dir := t.TempDir()
	path := filepath.Join(dir, "models.yaml")
	data := []byte("- name: test\n  src: r\n  path: /tmp/x\n  sha256: deadbeef")
	err := os.WriteFile(path, data, 0644)
	testutil.AssertNoError(t, err, "should write test YAML file")
	logger.SectionEnd("Create Test YAML File")

	logger.SectionStart("Configure Viper for YAML File")
	// Save and restore viper state
	origModelsFile := viper.GetString("MODELS_FILE")
	defer func() { viper.Set("MODELS_FILE", origModelsFile) }()

	viper.Set("MODELS_FILE", path)
	logger.SectionEnd("Configure Viper for YAML File")

	logger.SectionStart("Load Models from YAML")
	models, err := Load()
	testutil.AssertNoError(t, err, "loading models from YAML should succeed")
	testutil.AssertLen(t, models, 1, "should load exactly one model from YAML")
	logger.Metric("yaml_models_loaded", len(models), "count")
	logger.SectionEnd("Load Models from YAML")

	logger.SectionStart("Validate YAML Model")
	model := models[0]
	testutil.AssertEqual(t, model.Name, "test", "YAML model name should be 'test'")
	testutil.AssertEqual(t, model.SHA256, "deadbeef", "YAML model SHA256 should match")
	logger.Success("YAML-based model loading working correctly")
	logger.SectionEnd("Validate YAML Model")
}

func TestNormalizeSource(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Define Normalization Test Cases")
	tests := []struct {
		name string
		repo string
		path string
		want string
	}{
		{"basic", "repo1", "/tmp/m1", "repo1/resolve/main/m1"},
		{"already_full", "repo1/resolve/main/m1", "/tmp/m1", "repo1/resolve/main/m1"},
		{"resolve_subdir", "repo1/resolve/main/subdir", "/tmp/m1", "repo1/resolve/main/subdir/m1"},
		{"blob_subdir", "repo1/blob/main/subdir", "/tmp/m1", "repo1/blob/main/subdir/m1"},
		{"url", "https://example.com/file", "/tmp/m1", "https://example.com/file"},
		{"leading_trailing_slash", "/repo1/", "/tmp/m1", "repo1/resolve/main/m1"},
		{"phi3_basic", "microsoft/Phi-3-mini-4k-instruct-onnx", "/tmp/phi-3-mini-4k-instruct/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx", "microsoft/Phi-3-mini-4k-instruct-onnx/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"},
		{"phi3_resolve_prefix", "microsoft/Phi-3-mini-4k-instruct-onnx/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32", "/tmp/phi-3-mini-4k-instruct/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx", "microsoft/Phi-3-mini-4k-instruct-onnx/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"},
	}
	logger.Metric("test_cases", len(tests), "count")
	logger.SectionEnd("Define Normalization Test Cases")

	logger.SectionStart("Run Normalization Tests")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeSource(tc.repo, tc.path)
			testutil.AssertEqual(t, got, tc.want, "NormalizeSource(%q,%q) should match expected", tc.repo, tc.path)
		})
	}
	logger.Success("Source normalization working correctly for all test cases")
	logger.SectionEnd("Run Normalization Tests")
}

func TestUpdateAll(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Files and Server")
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "m.gguf")
	srcFile := filepath.Join(dir, "src.gguf")
	err := os.WriteFile(srcFile, []byte("hello"), 0644)
	testutil.AssertNoError(t, err, "should write source file")
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()
	logger.SectionEnd("Setup Test Files and Server")

	logger.SectionStart("Create Model Configuration")
	m := Model{Src: srv.URL + "/src.gguf", Path: modelPath, SHA256: ""}
	logger.SectionEnd("Create Model Configuration")

	logger.SectionStart("Update All Models")
	st := UpdateAll([]Model{m}, "", false)[modelPath]
	testutil.AssertEqual(t, st.Error, "", "model update should succeed without error")
	logger.SectionEnd("Update All Models")

	logger.SectionStart("Verify File Content")
	data, err := os.ReadFile(modelPath)
	testutil.AssertNoError(t, err, "should read updated model file")
	testutil.AssertEqual(t, string(data), "hello", "model file should contain expected content")
	logger.Success("Model update and file download working correctly")
	logger.SectionEnd("Verify File Content")
}
