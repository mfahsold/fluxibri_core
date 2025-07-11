package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

func writeStub(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o755)
}

// Test that runDevUp picks a different port when the default is taken.
func TestRunDevUpPortBusy(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	os.Setenv("PROM_PORT", fmt.Sprintf("%d", port))
	defer func() {
		l.Close()
		os.Unsetenv("PROM_PORT")
	}()

	tmp := t.TempDir()
	stub := filepath.Join(tmp, "go")
	goLog := filepath.Join(tmp, "go.log")
	script := fmt.Sprintf(`#!/bin/sh
echo "$@" >> "%s"
last=""
for a in "$@"; do last=$a; done
if [ "$last" = ./cmd/retriever ]; then port=$RETRIEVER_PORT
elif [ "$last" = ./cmd/orchestrator ]; then port=$ORCHESTRATOR_GRPC_PORT
else port=
fi
if [ -n "$port" ]; then nc -l 127.0.0.1 "$port" >/dev/null & pid=$!; wait $pid; fi
`, goLog)
	if err := writeStub(stub, script); err != nil {
		t.Fatalf("stub go: %v", err)
	}

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	mr := miniredis.RunT(t)
	os.Setenv("REDIS_HOST", "localhost")
	os.Setenv("REDIS_PORT", mr.Port())
	os.Setenv("REDIS_SKIP_START", "1")
	os.Setenv("DEVUP_TEST", "1")
	defer func() {
		os.Unsetenv("REDIS_HOST")
		os.Unsetenv("REDIS_PORT")
		os.Unsetenv("REDIS_SKIP_START")
		os.Unsetenv("DEVUP_TEST")
	}()

	runDevUp(false, false)

	if os.Getenv("PROM_PORT") == "8000" {
		t.Errorf("prometheus port not changed despite being busy")
	}
}

// Test that runDevStack invokes setup_redisearch.sh when modules are missing.
func TestRunDevStackMissingModule(t *testing.T) {
	tmp := t.TempDir()
	modDir := filepath.Join(tmp, "mods")
	if err := os.Mkdir(modDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	bashLog := filepath.Join(tmp, "bash.log")
	bashStub := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\nexit 0\n", bashLog)
	if err := writeStub(filepath.Join(binDir, "bash"), bashStub); err != nil {
		t.Fatalf("stub bash: %v", err)
	}
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		if err := writeStub(filepath.Join(binDir, tname), "#!/bin/sh\nexit 0\n"); err != nil {
			t.Fatalf("stub %s: %v", tname, err)
		}
	}
	if err := writeStub(filepath.Join(binDir, "go"), "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"); err != nil {
		t.Fatalf("stub go: %v", err)
	}

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	os.Setenv("REDIS_MODULES_DIR", modDir)
	defer os.Unsetenv("REDIS_MODULES_DIR")

	os.Setenv("CTX_DOC_DIR", filepath.Join(tmp, "docs"))
	defer os.Unsetenv("CTX_DOC_DIR")

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	t.Cleanup(func() { os.Unsetenv("SMALL_MODEL_PATH") })

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	if err := runDevStack(false, true, false, false, false, false); err != nil {
		t.Fatalf("runDevStack: %v", err)
	}

	data, err := os.ReadFile(bashLog)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "scripts/setup_redisearch.sh") {
		t.Errorf("setup_redisearch.sh not invoked, log: %s", data)
	}
}

// Test that runDevStack invokes setup_llama_cpp.sh when rebuildBinding is requested.
func TestRunDevStackRebuildBinding(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	bashLog := filepath.Join(tmp, "bash.log")
	bashStub := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", bashLog)
	require.NoError(t, writeStub(filepath.Join(binDir, "bash"), bashStub))
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		require.NoError(t, writeStub(filepath.Join(binDir, tname), "#!/bin/sh\nexit 0\n"))
	}
	require.NoError(t, writeStub(filepath.Join(binDir, "go"), "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"))

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	os.Setenv("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	defer os.Unsetenv("REDIS_MODULES_DIR")
	os.Setenv("CTX_DOC_DIR", filepath.Join(tmp, "docs"))
	defer os.Unsetenv("CTX_DOC_DIR")

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	t.Cleanup(func() { os.Unsetenv("SMALL_MODEL_PATH") })

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	require.NoError(t, runDevStack(false, true, false, false, false, true))

	data, err := os.ReadFile(bashLog)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "scripts/setup_llama_cpp.sh") {
		t.Errorf("setup_llama_cpp.sh not invoked, log: %s", data)
	}
}
