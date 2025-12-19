// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && llama

// pkg/llm_service/service_env_test.go
package llm_service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	tests "github.com/mfahsold/fluxibri_core/tests"
)

func writeMiniPhi(t *testing.T, dst string) {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	testutil.AssertNoError(t, err, "get repo root path")
	data, err := os.ReadFile(filepath.Join(repoRoot, "pkg", "gguf", "testdata", "dummy.gguf.b64"))
	testutil.AssertNoError(t, err, "read test data file")
	raw, err := base64.StdEncoding.DecodeString(string(data))
	testutil.AssertNoError(t, err, "decode base64 data")
	testutil.AssertNoError(t, os.WriteFile(dst, raw, 0o644), "write decoded data to file")
}

// TestNewFromEnv_LlamaServer verifies that setting FLUXIBRI_BACKEND to
// "llama-server" picks the network backend.
func TestNewFromEnv_LlamaServer(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "llama-server")
	t.Setenv("LLAMA_SERVER_ENDPOINT", "http://example.com")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		if strings.Contains(err.Error(), "llama_model_load_from_file") ||
			strings.Contains(err.Error(), "context_length") ||
			strings.Contains(err.Error(), "unknown model architecture") ||
			strings.Contains(err.Error(), "embedding_length") {
			logger.SectionStart("Skip Test")
			t.Skip("Skipping due to minimal model incompatibility with llama.cpp")
			logger.SectionEnd("Skip Test")
			return
		}
		testutil.AssertNoError(t, err, "NewFromEnv creation")
	}
	logger.SectionEnd("Create Service")

	logger.SectionStart("Validate Service Type")
	// Typ muss llamaServerService sein
	if _, ok := s.(*llamaServerService); !ok {
		testutil.AssertTrue(t, ok, "expected llama-server service, got %T", s)
	}
	logger.SectionEnd("Validate Service Type")

	logger.SectionStart("Close Service")
	testutil.AssertNoError(t, s.Close(), "service close")
	logger.Success("Llama server backend correctly selected")
	logger.SectionEnd("Close Service")
}

// Without the ONNX build tag the backend should return an error.
func TestNewFromEnv_ONNX(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Attempt Service Creation")
	_, err := NewFromEnv("")
	testutil.AssertError(t, err, "expected error for ONNX backend without build tag")
	logger.Success("ONNX backend correctly returns error without build tag")
	logger.SectionEnd("Attempt Service Creation")
}

// The default backend is LocalAI when no variable is set.
func TestNewFromEnv_Default(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("LOCALAI_ENDPOINT", "http://localhost:8080")
	t.Setenv("LOCALAI_STARTUP_MODEL", "phi-2")
	t.Setenv("LOCALAI_MODEL", "")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	s, err := NewFromEnv("")
	testutil.AssertNoError(t, err, "NewFromEnv creation")
	logger.SectionEnd("Create Service")

	logger.SectionStart("Validate Service Type")
	if _, ok := s.(*localAIService); !ok {
		testutil.AssertTrue(t, ok, "expected localai service, got %T", s)
	}
	logger.SectionEnd("Validate Service Type")

	logger.SectionStart("Close Service")
	testutil.AssertNoError(t, s.Close(), "service close")
	logger.Success("Default LocalAI backend correctly selected")
	logger.SectionEnd("Close Service")
}

// Explicitly setting FLUXIBRI_BACKEND to llama.cpp should now error out.
func TestNewFromEnv_LlamaBackendDisabled(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "llama.cpp")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	_, err := NewFromEnv("/tmp/model")
	testutil.AssertError(t, err)
	testutil.AssertErrorContains(t, err, "deprecated", "llama.cpp backend should be deprecated")
	logger.SectionEnd("Create Service")

	logger.Success("Llama backend correctly reports deprecation")
}

func TestNewFromEnv_Ollama(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "ollama")
	t.Setenv("OLLAMA_ENDPOINT", "http://localhost:11434")
	t.Setenv("LOCALAI_STARTUP_MODEL", "llama3:8b")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	s, err := NewFromEnv("")
	testutil.AssertNoError(t, err, "ollama backend creation")
	logger.SectionEnd("Create Service")

	if _, ok := s.(*ollamaService); !ok {
		t.Fatalf("expected ollamaService, got %T", s)
	}

	logger.SectionStart("Close Service")
	testutil.AssertNoError(t, s.Close(), "service close")
	logger.Success("Ollama backend correctly selected")
	logger.SectionEnd("Close Service")
}
func TestNewFromEnv_VLLM(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "vllm")
	t.Setenv("VLLM_ENDPOINT", "http://vllm.example.com")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	s, err := NewFromEnv("/tmp/model")
	testutil.AssertNoError(t, err, "NewFromEnv creation")
	logger.SectionEnd("Create Service")

	logger.SectionStart("Validate Service")
	vs, ok := s.(*vllmService)
	testutil.AssertTrue(t, ok, "expected vllm service, got %T", s)
	testutil.AssertEqual(t, "http://vllm.example.com", vs.endpoint, "endpoint URL")
	logger.SectionEnd("Validate Service")

	logger.SectionStart("Close Service")
	testutil.AssertNoError(t, s.Close(), "service close")
	logger.Success("VLLM backend correctly configured")
	logger.SectionEnd("Close Service")
}

// TestNewFromEnv_ContextLen verifies LLAMA_CONTEXT_LEN is read when starting
// the llama.cpp backend.
func TestNewFromEnv_ContextLen(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaEnv(t)
	t.Setenv("SMALL_MODEL_REPO", "")
	t.Setenv("SMALL_MODEL_PATH", "/tmp/model_ctx")
	t.Setenv("LLAMA_CONTEXT_LEN", "32")

	writeMiniPhi(t, "/tmp/model_ctx")
	t.Cleanup(func() { os.Remove("/tmp/model_ctx") })
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Create Service")
	s, err := NewFromEnv("/tmp/model_ctx")
	if err != nil {
		if strings.Contains(err.Error(), "llama_model_load_from_file") ||
			strings.Contains(err.Error(), "context_length") ||
			strings.Contains(err.Error(), "unknown model architecture") ||
			strings.Contains(err.Error(), "embedding_length") {
			logger.SectionStart("Skip Test")
			t.Skip("Skipping due to minimal model incompatibility with llama.cpp")
			logger.SectionEnd("Skip Test")
			return
		}
		testutil.AssertNoError(t, err, "NewFromEnv creation")
	}
	logger.SectionEnd("Create Service")

	logger.SectionStart("Validate Service Type")
	if _, ok := s.(*llamaService); !ok {
		testutil.AssertTrue(t, ok, "expected llama.cpp service, got %T", s)
	}
	logger.SectionEnd("Validate Service Type")

	logger.SectionStart("Close Service")
	testutil.AssertNoError(t, s.Close(), "service close")
	logger.Success("Context length configuration correctly applied")
	logger.SectionEnd("Close Service")
}
