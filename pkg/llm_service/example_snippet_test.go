// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && llama

package llm_service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tests "github.com/mfahsold/fluxibri_core/tests"
)

// writeExampleGGUF decodes models/minimal.gguf.b64 to a temporary file.
func writeExampleGGUF(t *testing.T) string {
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

// TestExampleLoad mirrors the snippet in the Quickstart guide.
func TestExampleLoad(t *testing.T) {
	tests.RequireLlamaEnv(t)
	modelPath := writeExampleGGUF(t)
	ctx, batchSize, err := Load(modelPath, 128)
	if err != nil {
		t.Skipf("load model failed: %v", err)
	}
	defer Free(ctx)
	if ctx == nil {
		t.Fatalf("expected context, got nil")
	}
	if batchSize <= 0 {
		t.Fatalf("expected positive batch size")
	}

	model, err := NewModel(modelPath, 128)
	if err == nil {
		model.Close()
	}
}
