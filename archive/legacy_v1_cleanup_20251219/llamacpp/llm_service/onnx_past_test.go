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
)

func TestPastStateReuse(t *testing.T) {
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

	o := svc.(*onnxService)
	if len(o.past) == 0 {
		t.Skip("model has no past_key_values outputs")
	}

	if _, _, err := o.run([]int64{1}); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first := o.past[0]
	if _, _, err := o.run([]int64{2}); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if o.past[0] == first {
		t.Errorf("past tensor not updated")
	}
}
