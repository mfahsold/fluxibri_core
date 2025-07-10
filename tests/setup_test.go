package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// requireLlamaLib skips the test when the compiled llama.cpp archive is missing.
func requireLlamaLib(t *testing.T) {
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

	if _, err := os.Stat(lib); err != nil {
		t.Skipf("libllama.a missing (%s). Run scripts/setup_llama_cpp.sh first", lib)
	}
}
