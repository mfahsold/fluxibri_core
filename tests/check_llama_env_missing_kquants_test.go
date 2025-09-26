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

func TestCheckLlamaEnvMissingKQuants(t *testing.T) {
	testhelpers.SkipIfCI(t)
	testhelpers.EnsureTool(t, "gcc")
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
	src := filepath.Join(tmp, "dummy.c")
	if err := os.WriteFile(src, []byte("void ggml_backend_cpu_repack_buffer_type(){}"), 0o644); err != nil {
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
	cpuSrc := filepath.Join(tmp, "dummy_cpu.c")
	if err := os.WriteFile(cpuSrc, []byte("void dummy(){}"), 0o644); err != nil {
		t.Fatalf("write cpu src: %v", err)
	}
	cpuObj := filepath.Join(libDir, "dummy_cpu.o")
	if out, err := exec.Command(testhelpers.EnsureTool(t, "gcc"), "-c", cpuSrc, "-o", cpuObj).CombinedOutput(); err != nil {
		t.Fatalf("gcc cpu: %v %s", err, out)
	}
	cpuLib := filepath.Join(libDir, "libggml-cpu.a")
	if out, err := exec.Command(testhelpers.EnsureTool(t, "ar"), "rcs", cpuLib, cpuObj).CombinedOutput(); err != nil {
		t.Fatalf("ar cpu: %v %s", err, out)
	}
	buildArchive(t, libDir, "libggml.a")
	buildArchive(t, libDir, "libggml-base.a")

	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	os.Setenv("CGO_LDFLAGS", ldflags)

	if err := config.CheckLlamaEnv(context.Background()); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("expected force rebuild error, got %v", err)
	}
}
