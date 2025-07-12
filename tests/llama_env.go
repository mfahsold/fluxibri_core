package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
		return
	}

	if os.Getenv("CI") == "" {
		if os.Getenv("AUTO_SETUP_LLAMA") == "1" || isTerminal(os.Stdin.Fd()) {
			if os.Getenv("AUTO_SETUP_LLAMA") != "1" {
				fmt.Fprintf(os.Stdout, "libllama.a missing (%s). Run setup now? [y/N]: ", lib)
				var resp string
				fmt.Scanln(&resp)
				if strings.ToLower(strings.TrimSpace(resp)) != "y" {
					t.Skipf("libllama.a missing (%s). Run scripts/setup_llama_cpp.sh", lib)
					return
				}
			}
			cmd := exec.Command("bash", filepath.Join(repoRoot, "scripts", "setup_llama_cpp.sh"))
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err == nil {
				if _, err := os.Stat(lib); err == nil {
					return
				}
			}
		}
	}

	t.Skipf("libllama.a missing (%s). Run scripts/setup_llama_cpp.sh", lib)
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

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("cannot determine repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	expected := filepath.Join(repoRoot, "third_party", "llama.cpp", "build", arch)

	flags := os.Getenv("CGO_LDFLAGS")
	if !strings.Contains(flags, expected) || !strings.Contains(flags, "-llama") {
		t.Skipf("CGO_LDFLAGS missing llama path; run 'source <(scripts/setup_llama_cpp.sh --export)'")
	}
}

func isTerminal(fd uintptr) bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
