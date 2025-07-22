package portutil

import (
	"fmt"
	"net"
	"testing"
)

func TestFindFree(t *testing.T) {
	port := FindFree()
	if port == 0 {
		t.Fatal("expected free port")
	}
	if !IsFree(port) {
		t.Fatalf("port %d should be free", port)
	}
}

func TestIsFree(t *testing.T) {
	port := FindFree()
	if port == 0 {
		t.Fatal("expected free port")
	}
	if !IsFree(port) {
		t.Fatalf("port %d should be free", port)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	if IsFree(port) {
		t.Fatalf("port %d should not be free", port)
	}
}

func TestGetFreePort(t *testing.T) {
	port, err := GetFreePort()
	if err != nil {
		t.Fatalf("failed to get free port: %v", err)
	}
	if port == 0 {
		t.Fatal("expected free port")
	}
	if !IsFree(port) {
		t.Fatalf("port %d should be free", port)
	}
}
