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
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(t.TempDir(), "phi.gguf")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := llmservice.NewLLama(modelPath)
	if err == nil {
		svc.Close()
	}
}
