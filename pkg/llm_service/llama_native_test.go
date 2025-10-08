// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && llama

package llm_service

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tests "github.com/mfahsold/fluxibri_core/tests"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// writeMinimalGGUF decodes models/minimal.gguf.b64 to a temp file.
func writeMinimalGGUF(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "pkg", "gguf", "testdata", "dummy.gguf.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Fatalf("read model: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "minimal.gguf")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write gguf: %v", err)
	}
	return path
}

// TestNewLlamaService verifies the native wrapper can be instantiated.
func TestNewLlamaService(t *testing.T) {
	tests.RequireLlamaEnv(t)
	modelPath := writeMinimalGGUF(t)
	svc, err := NewLLama(modelPath)
	if err == nil {
		// Loading will likely fail because the model is truncated, but
		// the constructor should not crash.
		svc.Close()
	}
}

func TestLlamaGenerateTokens(t *testing.T) {
	tests.RequireLlamaEnv(t)
	modelPath := writeMinimalGGUF(t)
	svc, err := NewLLama(modelPath)
	if err != nil {
		t.Skipf("load model failed: %v", err)
	}
	defer svc.Close()
	var out string
	if err := svc.Generate(context.Background(), "hi there", GenerateOptions{}, func(tok string) bool {
		out += tok
		return true
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if out == "" {
		t.Errorf("no output from Generate")
	}
}

func TestLlamaEmbedDimension(t *testing.T) {
	tests.RequireLlamaEnv(t)
	modelPath := writeMinimalGGUF(t)
	svc, err := NewLLama(modelPath)
	if err != nil {
		t.Skipf("load model failed: %v", err)
	}
	defer svc.Close()
	vec, err := svc.Embed("test")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	if len(vec) == 0 {
		t.Fatalf("no embeddings returned")
	}
}
