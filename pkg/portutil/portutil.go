package portutil

import (
	"fmt"
	"net"
)

// IsFree reports whether the given port can be bound.
func IsFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// FindFree returns an available port or 0 when none can be allocated.
func FindFree() int {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
