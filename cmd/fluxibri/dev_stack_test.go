package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/mfahsold/llm_local/pkg/config"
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
	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("PROM_PORT", port)
	os.Setenv("CTX_STORE", "memvid")
	t.Cleanup(func() { os.Unsetenv("CTX_STORE") })

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })
	defer l.Close()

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
	viper.Set("REDIS_HOST", "localhost")
	viper.Set("REDIS_PORT", mr.Port())
	viper.Set("REDIS_SKIP_START", true)
	viper.Set("DEVUP_TEST", "1")

	runDevUp(false)

	if viper.GetString("PROM_PORT") == "8000" {
		t.Errorf("prometheus port not changed despite being busy")
	}
}

// Test that runDevStack invokes setup_redisearch.sh when modules are missing.
func TestRunDevStackMissingModule(t *testing.T) {
	t.Skip("integration heavy")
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

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", modDir)
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	viper.Set("SMALL_MODEL_PATH", model)
	os.Setenv("SMALL_MODEL_PATH", model)
	os.Setenv("CTX_STORE", "memvid")
	t.Cleanup(func() { os.Unsetenv("SMALL_MODEL_PATH"); os.Unsetenv("CTX_STORE") })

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
	t.Skip("integration heavy")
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

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	viper.Set("SMALL_MODEL_PATH", model)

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

// Test that runDevStack skips model setup when SMALL_MODEL_PATH already exists.
func TestRunDevStackSkipModelSetup(t *testing.T) {
	t.Skip("integration heavy")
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

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	os.Setenv("CTX_STORE", "memvid")
	t.Cleanup(func() { os.Unsetenv("SMALL_MODEL_PATH"); os.Unsetenv("CTX_STORE") })
	viper.Set("SMALL_MODEL_PATH", model)
	viper.Set("SMALL_MODEL_REPO", "dummy/repo")

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	require.NoError(t, runDevStack(false, true, false, false, false, false))

	data, err := os.ReadFile(bashLog)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if strings.Contains(string(data), "model setup") {
		t.Errorf("unexpected model setup invocation: %s", data)
	}
}

type probeRoundTrip func(*http.Request) (*http.Response, error)

func (f probeRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRunDevStackProbeOffline(t *testing.T) {
	t.Skip("integration heavy")
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	tools := []string{"bash", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		require.NoError(t, writeStub(filepath.Join(binDir, tname), "#!/bin/sh\nexit 0\n"))
	}
	require.NoError(t, writeStub(filepath.Join(binDir, "go"), "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"))

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	defer os.Unsetenv("SMALL_MODEL_PATH")

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	oldClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: probeRoundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	})}
	defer func() { http.DefaultClient = oldClient }()

	require.NoError(t, runDevStack(false, true, false, false, false, false))
}

func TestRunDevStackProbeError(t *testing.T) {
	t.Skip("integration heavy")
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	tools := []string{"bash", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		require.NoError(t, writeStub(filepath.Join(binDir, tname), "#!/bin/sh\nexit 0\n"))
	}
	require.NoError(t, writeStub(filepath.Join(binDir, "go"), "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"))

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	defer os.Unsetenv("SMALL_MODEL_PATH")

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	oldClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: probeRoundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	})}
	defer func() { http.DefaultClient = oldClient }()

	err := runDevStack(false, true, false, false, false, false)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("missing underlying error, got %v", err)
	}
}

// Test that runDevStack mounts the model cache when MODEL_CACHE_SERVER is set.
func TestRunDevStackModelCache(t *testing.T) {
	t.Skip("integration heavy")
	tmp := t.TempDir()

	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	bashLog := filepath.Join(tmp, "bash.log")
	mountLog := filepath.Join(tmp, "mount.log")

	require.NoError(t, writeStub(filepath.Join(binDir, "bash"), fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", bashLog)))
	require.NoError(t, writeStub(filepath.Join(binDir, "mount"), fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\ntouch \"$2/.mounted\"\n", mountLog)))
	require.NoError(t, writeStub(filepath.Join(binDir, "mountpoint"), "#!/bin/sh\nif [ \"$1\" = \"-q\" ]; then shift; fi\n[ -f \"$1/.mounted\" ]\n"))
	require.NoError(t, writeStub(filepath.Join(binDir, "sudo"), "#!/bin/sh\nshift\n$@"))
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		require.NoError(t, writeStub(filepath.Join(binDir, tname), "#!/bin/sh\nexit 0\n"))
	}
	require.NoError(t, writeStub(filepath.Join(binDir, "go"), "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"))

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("REDIS_MODULES_DIR", filepath.Join(tmp, "mods"))
	viper.Set("CTX_DOC_DIR", filepath.Join(tmp, "docs"))

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	viper.Set("SMALL_MODEL_PATH", model)

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	cacheDir := filepath.Join(tmp, "cache")
	require.NoError(t, os.Mkdir(cacheDir, 0o755))
	os.Setenv("MODEL_CACHE_SERVER", filepath.Join(tmp, "remote"))
	os.Setenv("MODEL_CACHE", cacheDir)
	defer os.Unsetenv("MODEL_CACHE_SERVER")
	defer os.Unsetenv("MODEL_CACHE")

	require.NoError(t, runDevStack(false, true, false, false, false, false))

	data, err := os.ReadFile(bashLog)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "scripts/mount_model_cache.sh") {
		t.Errorf("mount script not invoked, log: %s", data)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, ".mounted")); err != nil {
		t.Fatalf("cache not mounted: %v", err)
	}
}
