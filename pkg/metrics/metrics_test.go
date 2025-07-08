package metrics

import (
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestStartExporter(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	t.Setenv("PROM_PORT", strconv.Itoa(port))
	Start()
	defer time.Sleep(20 * time.Millisecond)
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/metrics")
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(body) == 0 {
		t.Fatalf("unexpected response: %d %s", resp.StatusCode, string(body))
	}
}
