// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestCheckLlamaEnvUndefinedSymbols(t *testing.T) {
	testhelpers.SkipIfCI(t)
	testhelpers.EnsureTool(t, "gcc")
	testhelpers.EnsureTool(t, config.PkgConfigBin())
	tmp := t.TempDir()
	cwd, _ := os.Getwd()
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir tmp: %v", err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatalf("chdir back: %v", err)
		}
	}()

	arch := runtime.GOARCH
	libDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(tmp, "dummy.c")
	if err := os.WriteFile(src, []byte("int bar(); int foo(){return bar();}"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	obj := filepath.Join(libDir, "dummy.o")
	if out, err := exec.Command(testhelpers.EnsureTool(t, "gcc"), "-c", src, "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v %s", err, out)
	}
	lib := filepath.Join(libDir, "libllama.a")
	if out, err := exec.Command(testhelpers.EnsureTool(t, "ar"), "rcs", lib, obj).CombinedOutput(); err != nil {
		t.Fatalf("ar: %v %s", err, out)
	}
	buildArchive(t, libDir, "libggml-cpu.a")
	buildArchive(t, libDir, "libggml.a")
	buildArchive(t, libDir, "libggml-base.a")

	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	if err := os.Setenv("CGO_LDFLAGS", ldflags); err != nil {
		t.Fatalf("setenv: %v", err)
	}

	if err := config.CheckLlamaEnv(context.Background()); err == nil || !strings.Contains(err.Error(), "undefined symbols") {
		t.Fatalf("expected undefined symbol error, got %v", err)
	}
}
