package tests

import (
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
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

// waitForMetric polls metric until it reaches want or timeout expires.
func waitForMetric(t *testing.T, metric prometheus.Counter, want float64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if testutil.ToFloat64(metric) >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("metric %v did not reach %v", metric.Desc(), want)
}
