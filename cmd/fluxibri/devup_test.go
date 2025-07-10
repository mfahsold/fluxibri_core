package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
)

func TestIsPortFree(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if isPortFree(port) {
		t.Fatalf("port %d should not be free", port)
	}
	l.Close()
	if !isPortFree(port) {
		t.Fatalf("port %d should be free", port)
	}
}

func TestFindFreePort(t *testing.T) {
	busy, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer busy.Close()
	port := findFreePort()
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
	// remove helpers so command fails
	path := os.Getenv("PATH")
	tmp := t.TempDir()
	os.Setenv("PATH", tmp)
	defer os.Setenv("PATH", path)
	if err := freePort(port); err == nil {
		t.Fatal("expected error without fuser or lsof")
	}
	l.Close()
}
