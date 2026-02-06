// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration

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

	"github.com/mfahsold/fluxibri_core/pkg/portutil"
)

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
	t.Skip("integration heavy - runDevUp refactored")
}

func TestStartProcessError(t *testing.T) {
	cmd := exec.Command("/does/not/exist")
	if _, err := startProcess(cmd); err == nil {
		t.Fatal("expected error")
	}
}
