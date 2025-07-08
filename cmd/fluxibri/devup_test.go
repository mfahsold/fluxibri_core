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
	port := findFreePort()
	if port == 0 {
		t.Fatal("invalid port")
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
