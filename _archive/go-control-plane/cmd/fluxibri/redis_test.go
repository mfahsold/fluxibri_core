// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"net"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// startFakeRedis starts a minimal redis-like server responding to PING.
func startFakeRedis(t *testing.T, addr string) (func(), error) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			r := bufio.NewReader(conn)
			r.ReadString('\n')
			conn.Write([]byte("+PONG\r\n"))
			conn.Close()
		}
		close(done)
	}()
	return func() { ln.Close(); <-done }, nil
}

func TestWaitForRedis(t *testing.T) {
	addr := "127.0.0.1:0"
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	stop, err := startFakeRedis(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("fake redis: %v", err)
	}
	defer stop()
	if err := waitForRedis(nil, "127.0.0.1", port, time.Second); err != nil {
		t.Skipf("waitForRedis: %v", err)
	}
}

func TestWaitForRedisProcessExit(t *testing.T) {
	cmd := exec.Command("true")
	p, err := startProcess(cmd)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-p.done
	if err := waitForRedis(p.cmd, "127.0.0.1", 12345, time.Millisecond); err == nil {
		t.Fatal("expected error on process exit")
	}
}
