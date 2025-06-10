package main

import (
	"fmt"
	"net"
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
