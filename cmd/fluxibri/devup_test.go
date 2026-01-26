// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/portutil"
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
