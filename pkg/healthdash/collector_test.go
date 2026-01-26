// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package healthdash

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	promtestutil "github.com/prometheus/client_golang/prometheus/testutil"
)

type testHealthServer struct {
	healthpb.UnimplementedHealthServer
}

func (testHealthServer) Check(context.Context, *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func TestCollector(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup gRPC Health Server")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "should create TCP listener")
	s := grpc.NewServer()
	healthpb.RegisterHealthServer(s, testHealthServer{})
	go s.Serve(lis)
	defer s.Stop()
	logger.Metric("grpc_addr", lis.Addr().String(), "address")
	logger.SectionEnd("Setup gRPC Health Server")

	logger.SectionStart("Create and Start Health Collector")
	c := New(map[string]string{"srv": lis.Addr().String()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Start(ctx, 10*time.Millisecond)
	logger.SectionEnd("Create and Start Health Collector")

	logger.SectionStart("Wait for Health Polling")
	// Give the collector enough time to poll even on a busy test runner.
	time.Sleep(50 * time.Millisecond)
	logger.SectionEnd("Wait for Health Polling")

	logger.SectionStart("Test HTTP Health Dashboard")
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, req)
	testutil.AssertEqual(t, w.Code, http.StatusOK, "HTTP response should be OK")
	testutil.AssertTrue(t, strings.Contains(w.Body.String(), "srv"), "response should contain service name")
	logger.SectionEnd("Test HTTP Health Dashboard")

	logger.SectionStart("Verify Prometheus Metrics")
	if m := promtestutil.ToFloat64(statusGauge.WithLabelValues("srv")); m != 1 {
		testutil.AssertEqual(t, m, 1.0, "health status metric should be 1 for serving service")
	}
	logger.Metric("health_metric", 1.0, "status")
	logger.Success("Health collector working correctly with gRPC and Prometheus metrics")
	logger.SectionEnd("Verify Prometheus Metrics")
}
