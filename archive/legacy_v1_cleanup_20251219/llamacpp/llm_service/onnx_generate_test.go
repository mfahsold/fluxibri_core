// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx

package llm_service

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGenerateValidShape(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewONNXService(modelPath)
	if err != nil {
		t.Fatalf("load model: %v", err)
	}
	defer svc.Close()

	err = svc.Generate(context.Background(), "hi", GenerateOptions{}, func(string) bool { return false })
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
}

func TestGenerateTokens(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewONNXService(modelPath)
	if err != nil {
		t.Fatalf("load model: %v", err)
	}
	defer svc.Close()

	var out string
	if err := svc.Generate(context.Background(), "hello world", GenerateOptions{}, func(tok string) bool {
		out += tok
		return len(out) < 12
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if out == "" {
		t.Errorf("no tokens streamed")
	}
}
