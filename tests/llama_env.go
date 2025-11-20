// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// RequireLlamaLib ensures libllama.a exists or skips the test.
func RequireLlamaLib(t *testing.T) {
	t.Helper()

	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	}

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("cannot determine repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	lib := filepath.Join(repoRoot, "third_party", "llama.cpp", "build", arch, "libllama.a")

	if _, err := os.Stat(lib); err == nil {
		wd, _ := os.Getwd()
		if wd != repoRoot {
			if err := os.Chdir(repoRoot); err == nil {
				t.Cleanup(func() { _ = os.Chdir(wd) })
			} else {
				t.Logf("RequireLlamaEnv: failed to chdir to %s: %v", repoRoot, err)
			}
		}
		return
	}

	if os.Getenv("CI") == "" {
		if os.Getenv("AUTO_SETUP_LLAMA") == "1" || isTerminal(os.Stdin.Fd()) {
			if os.Getenv("AUTO_SETUP_LLAMA") != "1" {
				fmt.Fprintf(os.Stdout, "libllama.a missing (%s). Run setup now with --arch %s? [y/N]: ", lib, arch)
				var resp string
				fmt.Scanln(&resp)
				if strings.ToLower(strings.TrimSpace(resp)) != "y" {
					t.Skipf("libllama.a missing (%s). Run scripts/setup_llama_cpp.sh --arch %s", lib, arch)
					return
				}
			}
			cmd := exec.Command(testhelpers.EnsureTool(t, "bash"), filepath.Join(repoRoot, "scripts", "setup_llama_cpp.sh"), "--arch", arch)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err == nil {
				if _, err := os.Stat(lib); err == nil {
					return
				}
			}
		}
	}

	t.Skipf("libllama.a missing (%s). Run scripts/setup_llama_cpp.sh --arch %s", lib, arch)
}

// RequireLlamaEnv validates CGO_LDFLAGS contains the llama path.
func RequireLlamaEnv(t *testing.T) {
	t.Helper()
	RequireLlamaLib(t)

	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	}

	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Skipf("llama flags: %v", err)
	}

	if err := os.Setenv("CGO_CFLAGS", cflags); err != nil {
		testutil.AssertNoError(t, err, "set CGO_CFLAGS")
	}
	if err := os.Setenv("CGO_CXXFLAGS", cflags); err != nil {
		testutil.AssertNoError(t, err, "set CGO_CXXFLAGS")
	}
	if err := os.Setenv("CGO_LDFLAGS", ldflags); err != nil {
		testutil.AssertNoError(t, err, "set CGO_LDFLAGS")
	}

	flags := os.Getenv("CGO_LDFLAGS")
	if !strings.Contains(flags, ldflags) {
		t.Skipf("CGO_LDFLAGS missing llama path; run 'go run ./cmd/llama_flags > config/env/llama_env.sh' and ensure the library via 'scripts/setup_llama_cpp.sh --arch %s'", arch)
	}
}

func isTerminal(fd uintptr) bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// buildArchive creates a static archive with one empty function.
func buildArchive(t *testing.T, dir, name string) {
	t.Helper()
	testhelpers.EnsureTool(t, "gcc")
	base := strings.TrimSuffix(name, filepath.Ext(name))
	src := filepath.Join(dir, base+".c")
	if err := os.WriteFile(src, []byte("void "+base+"(){}"), 0o644); err != nil {
		testutil.AssertNoError(t, err, "write %s src", name)
	}
	obj := filepath.Join(dir, base+".o")
	if out, err := exec.Command(testhelpers.EnsureTool(t, "gcc"), "-c", src, "-o", obj).CombinedOutput(); err != nil {
		testutil.AssertNoError(t, err, "gcc %s: %s", name, out)
	}
	lib := filepath.Join(dir, name)
	if out, err := exec.Command(testhelpers.EnsureTool(t, "ar"), "rcs", lib, obj).CombinedOutput(); err != nil {
		testutil.AssertNoError(t, err, "ar %s: %s", name, out)
	}
}
