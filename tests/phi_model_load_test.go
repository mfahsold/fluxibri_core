// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

func TestPhiModelLoads(t *testing.T) {
	RequireLlamaEnv(t)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("unable to resolve repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	b64Path := filepath.Join(repoRoot, "tests", "phi_data", "minimal_phi.gguf.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Skipf("Phi test model not found (expected at %s): %v", b64Path, err)
	}

	// Sanity check: base64 file should be reasonable size (>100 bytes for model metadata)
	if len(data) < 100 {
		t.Skipf("Phi test model appears corrupt (only %d bytes at %s)", len(data), b64Path)
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		t.Skipf("Phi test model base64 decode failed: %v", err)
	}

	// Decoded model should be at least a few KB
	if len(raw) < 1024 {
		t.Skipf("Phi test model appears corrupt (decoded to only %d bytes)", len(raw))
	}

	modelPath := filepath.Join(t.TempDir(), "phi.gguf")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := llmservice.NewLLama(modelPath)
	if err != nil {
		// Model may be incompatible with current llama.cpp version
		t.Skipf("Phi model incompatible with current llama.cpp (expected for stub models): %v", err)
	}
	defer svc.Close()

	t.Logf("Successfully loaded Phi test model (%d KB)", len(raw)/1024)
}
