// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestCheckLlamaEnvMissingNm(t *testing.T) {
	testhelpers.SkipIfCI(t)
	testhelpers.EnsureTool(t, config.PkgConfigBin())
	tmp := t.TempDir()
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)

	arch := runtime.GOARCH
	libDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	lib := filepath.Join(libDir, "libllama.a")
	if err := os.WriteFile(lib, []byte("x"), 0o644); err != nil {
		t.Fatalf("write lib: %v", err)
	}
	for _, name := range []string{"libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if err := os.WriteFile(filepath.Join(libDir, name), nil, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	os.Setenv("CGO_LDFLAGS", ldflags)

	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir)
	defer os.Setenv("PATH", oldPath)

	if err := config.CheckLlamaEnv(context.Background()); err == nil || !strings.Contains(err.Error(), "'nm' not found") {
		t.Fatalf("expected nm not found error, got %v", err)
	}
}
