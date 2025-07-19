package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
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
	requireTool(t, "docker")
	requireTool(t, "ffmpeg")
	requireTool(t, "pkg-config")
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
