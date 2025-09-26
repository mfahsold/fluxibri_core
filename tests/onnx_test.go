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
)

func TestONNXServiceGenerate(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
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

	svc, err := llmservice.NewONNXService(modelPath)
	if err != nil {
		t.Fatalf("load model: %v", err)
	}
	defer svc.Close()

	var out string
	if err := svc.Generate("hello world", llmservice.GenerateOptions{}, func(tok string) bool {
		out += tok
		return true
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if out != "hello world " {
		t.Errorf("unexpected output %q", out)
	}
}
