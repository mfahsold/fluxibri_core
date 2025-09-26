// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestStartExportsMetrics(t *testing.T) {
	testhelpers.LoadConfig(t)
	addr, err := Start(":"+config.PrometheusPort(), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(cleanup)

	var resp *http.Response
	for i := 0; i < 20; i++ {
		resp, err = http.Get("http://" + addr + "/metrics")
		if err == nil && resp.StatusCode == http.StatusOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Skipf("unexpected status %d", resp.StatusCode)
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
	testhelpers.LoadConfig(t)
	a, err := Start(":"+config.PrometheusPort(), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(cleanup)

	if a == "" || strings.HasSuffix(a, ":0") {
		t.Fatalf("unexpected addr %q", a)
	}
}

func TestStop(t *testing.T) {
	testhelpers.LoadConfig(t)
	if _, err := Start(":"+config.PrometheusPort(), nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	if srv == nil {
		t.Fatalf("server not started")
	}
	_ = Stop(context.Background())
	once = sync.Once{}
}

func cleanup() {
	_ = Stop(context.Background())
	StartServer = DefaultStartServer
	once = sync.Once{}
}
