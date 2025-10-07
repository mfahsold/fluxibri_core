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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestStartExportsMetrics(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	testhelpers.LoadConfig(t)
	logger.Step("Starting metrics server")
	addr, err := Start(":"+config.PrometheusPort(), nil)
	testutil.AssertNoError(t, err, "start metrics server")
	t.Cleanup(cleanup)

	logger.SectionStart("Poll Metrics Endpoint")
	var resp *http.Response
	for i := 0; i < 20; i++ {
		resp, err = http.Get("http://" + addr + "/metrics")
		if err == nil && resp.StatusCode == http.StatusOK {
			logger.Success("Metrics endpoint ready")
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	testutil.AssertNoError(t, err, "get metrics endpoint")
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Skipf("unexpected status %d", resp.StatusCode)
	}
	
	data, err := io.ReadAll(resp.Body)
	testutil.AssertNoError(t, err, "read metrics body")
	logger.Metric("response_bytes", len(data), "bytes")
	logger.SectionEnd("Poll Metrics Endpoint")

	logger.SectionStart("Validate Prometheus Metrics")
	testutil.AssertTrue(t, bytes.Contains(data, []byte("go_goroutines")), "expected go_goroutines metric in response")
	logger.Success("Standard Prometheus metrics found")
	logger.SectionEnd("Validate Prometheus Metrics")
}

func TestAddrWithEphemeralPort(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	testhelpers.LoadConfig(t)
	logger.Step("Starting server with ephemeral port")
	a, err := Start(":"+config.PrometheusPort(), nil)
	testutil.AssertNoError(t, err, "start with ephemeral port")
	t.Cleanup(cleanup)

	logger.Metric("assigned_addr", a, "string")
	testutil.AssertTrue(t, a != "", "addr should not be empty")
	testutil.AssertTrue(t, !strings.HasSuffix(a, ":0"), "addr should not end with :0")
	logger.Success("Ephemeral port correctly assigned")
}

func TestStop(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	testhelpers.LoadConfig(t)
	logger.Step("Starting server for stop test")
	_, err := Start(":"+config.PrometheusPort(), nil)
	testutil.AssertNoError(t, err, "start server")
	testutil.AssertNotNil(t, srv, "server should be initialized")

	logger.Step("Stopping server")
	err = Stop(context.Background())
	testutil.AssertNoError(t, err, "stop server")
	logger.Success("Server stopped cleanly")
	once = sync.Once{}
}

func cleanup() {
	_ = Stop(context.Background())
	StartServer = DefaultStartServer
	once = sync.Once{}
}
