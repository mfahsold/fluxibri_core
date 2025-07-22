package metrics

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestStartExportsMetrics(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	config.Load()
	Start()
	t.Cleanup(cleanup)

	ts := httptest.NewServer(http.DefaultServeMux)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read metrics: %v", err)
	}
	if !bytes.Contains(data, []byte("go_goroutines")) {
		t.Fatalf("expected metrics not found")
	}
}

func TestAddrWithEphemeralPort(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	config.Load()
	Start()
	t.Cleanup(cleanup)

	a := Addr()
	if a == "" || strings.HasSuffix(a, ":0") {
		t.Fatalf("unexpected addr %q", a)
	}
}

func TestStop(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	config.Load()
	Start()
	if srv == nil {
		t.Fatalf("server not started")
	}
	Stop()
	startOnce = sync.Once{}
}

func cleanup() {
	Stop()
	startOnce = sync.Once{}
}
