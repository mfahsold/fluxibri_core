package tests

import (
	"net"
	"net/http"
	"time"
)

// waitForPort repeatedly checks addr until it accepts connections or timeout elapses.
func waitForPort(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			return nil
		}
		// attempt HTTP GET for HTTP endpoints
		if _, err = http.Get("http://" + addr); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return &net.OpError{Op: "dial", Net: "tcp", Addr: nil, Err: errTimeout(addr)}
}

type errTimeout string

func (e errTimeout) Error() string { return "timeout waiting for " + string(e) }
