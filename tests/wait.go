package tests

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// waitForPort repeatedly checks addr until it accepts connections or timeout elapses.
func waitForPort(addr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			return nil
		}
		if _, err = http.Get("http://" + addr); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return &net.OpError{Op: "dial", Net: "tcp", Addr: nil, Err: errTimeout(addr)}
		case <-ticker.C:
		}
	}
}

type errTimeout string

func (e errTimeout) Error() string { return "timeout waiting for " + string(e) }

// waitForMetric polls metric until it reaches want or timeout expires.
func waitForMetric(t *testing.T, metric prometheus.Counter, want float64, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if testutil.ToFloat64(metric) >= want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("metric %v did not reach %v", metric.Desc(), want)
		case <-ticker.C:
		}
	}
}
