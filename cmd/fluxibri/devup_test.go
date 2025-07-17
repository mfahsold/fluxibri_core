package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/portutil"
)

func TestIsPortFree(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if portutil.IsFree(port) {
		t.Fatalf("port %d should not be free", port)
	}
	l.Close()
	if !portutil.IsFree(port) {
		t.Fatalf("port %d should be free", port)
	}
}

func TestFindFreePort(t *testing.T) {
	busy, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer busy.Close()
	port := portutil.FindFree()
	if port == 0 || port == busy.Addr().(*net.TCPAddr).Port {
		t.Fatalf("invalid port %d", port)
	}
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatalf("listen on %d: %v", port, err)
	}
	l.Close()
}

func TestStartProcessPreservesEnv(t *testing.T) {
	cmd := exec.Command("true")
	cmd.Env = []string{"FOO=BAR"}
	p, err := startProcess(cmd)
	if err != nil {
		t.Fatalf("startProcess failed: %v", err)
	}
	<-p.done
	preserved := false
	for _, e := range cmd.Env {
		if e == "FOO=BAR" {
			preserved = true
			break
		}
	}
	if !preserved {
		t.Fatalf("environment variables not preserved: %v", cmd.Env)
	}
}

func TestStartProcessForwardsStdin(t *testing.T) {
	cmd := exec.Command("true")
	if cmd.Stdin != nil {
		t.Fatalf("unexpected stdin: %v", cmd.Stdin)
	}
	p, err := startProcess(cmd)
	if err != nil {
		t.Fatalf("startProcess failed: %v", err)
	}
	<-p.done
	if cmd.Stdin != os.Stdin {
		t.Fatalf("stdin not forwarded")
	}
}

func TestFreePort(t *testing.T) {
	// free port should succeed immediately
	if err := freePort(0); err != nil {
		t.Fatalf("freePort on random port: %v", err)
	}
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	path := os.Getenv("PATH")
	tmp := t.TempDir()
	os.Setenv("PATH", tmp)
	defer os.Setenv("PATH", path)

	cmd := exec.Command("nc", "-l", "127.0.0.1", strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Skipf("nc not available: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	err = freePort(port)
	if runtime.GOOS == "linux" {
		if err != nil {
			t.Fatalf("freePort failed: %v", err)
		}
		cmd.Process.Wait()
		if !portutil.IsFree(port) {
			t.Fatalf("port %d not freed", port)
		}
	} else {
		if err == nil {
			t.Fatal("expected error without helpers on non-linux")
		}
		cmd.Process.Kill()
	}
}

// Test startGoProcess launches the go command with extra environment variables
// and the spawned process can be terminated cleanly.
func TestStartGoProcess(t *testing.T) {
	t.Skip("integration heavy")
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "go.log")
	stub := filepath.Join(tmp, "go")
	script := fmt.Sprintf("#!/bin/sh\necho $@ >> %s\n[ -n \"$FOO\" ] && echo $FOO >> %s\n", logFile, logFile)
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub go: %v", err)
	}

	lookPath = func(string) (string, error) { return stub, nil }
	defer func() { lookPath = exec.LookPath }()

	p, err := startGoProcess("../retriever", map[string]string{"FOO": "BAR"}, false)
	if err != nil {
		t.Fatalf("startGoProcess: %v", err)
	}
	<-p.done

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "run ./cmd/dummy") || !strings.Contains(string(data), "BAR") {
		t.Errorf("unexpected invocation log: %s", data)
	}
}

// Test waitForPort succeeds once the port becomes available and fails on timeout.
func TestWaitForPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	go func() {
		time.Sleep(100 * time.Millisecond)
		ln, _ := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		defer ln.Close()
		conn, _ := ln.Accept()
		if conn != nil {
			conn.Close()
		}
	}()
	if err := waitForPort(fmt.Sprintf("localhost:%d", port), time.Second); err != nil {
		t.Fatalf("waitForPort: %v", err)
	}

	if err := waitForPort(fmt.Sprintf("localhost:%d", port+1), 200*time.Millisecond); err == nil {
		t.Fatalf("expected timeout error")
	}
}

// Test runDevUp stops all child processes and frees ports.
func TestRunDevUpCleanup(t *testing.T) {
	t.Skip("integration heavy")
	tmp := t.TempDir()
	stub := filepath.Join(tmp, "go")
	logFile := filepath.Join(tmp, "go.log")
	script := fmt.Sprintf(`#!/bin/sh
echo "$@" >> %[1]s
last=""
for a in "$@"; do last=$a; done
if [ "$last" = ./cmd/retriever ]; then port=$RETRIEVER_PORT
elif [ "$last" = ./cmd/orchestrator ]; then port=$ORCHESTRATOR_GRPC_PORT
else port=""; fi
if [ -n "$port" ]; then nc -l 127.0.0.1 "$port" >/dev/null & pid=$!; trap "kill $pid" TERM; wait $pid; fi
`, logFile)
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub go: %v", err)
	}

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	os.Setenv("REDIS_SKIP_START", "1")
	os.Setenv("DEVUP_TEST", "1")
	os.Setenv("CTX_STORE", "memvid")
	defer func() { os.Unsetenv("REDIS_SKIP_START"); os.Unsetenv("DEVUP_TEST") }()
	defer os.Unsetenv("CTX_STORE")

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	defer os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build"))

	runDevUp(false)

	orchPort, _ := strconv.Atoi(os.Getenv("ORCHESTRATOR_GRPC_PORT"))
	retrPort, _ := strconv.Atoi(os.Getenv("RETRIEVER_PORT"))
	if !portutil.IsFree(orchPort) || !portutil.IsFree(retrPort) {
		t.Fatalf("ports not freed after runDevUp")
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "./cmd/retriever") || !strings.Contains(string(data), "./cmd/orchestrator") {
		t.Errorf("commands not executed: %s", data)
	}
}
func TestStartProcessError(t *testing.T) {
	cmd := exec.Command("/does/not/exist")
	if _, err := startProcess(cmd); err == nil {
		t.Fatal("expected error")
	}
}
