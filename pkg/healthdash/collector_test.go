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

	"github.com/prometheus/client_golang/prometheus/testutil"
)

type testHealthServer struct {
	healthpb.UnimplementedHealthServer
}

func (testHealthServer) Check(context.Context, *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func TestCollector(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	healthpb.RegisterHealthServer(s, testHealthServer{})
	go s.Serve(lis)
	defer s.Stop()

	c := New(map[string]string{"srv": lis.Addr().String()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Start(ctx, 10*time.Millisecond)
	// Give the collector enough time to poll even on a busy test runner.
	time.Sleep(50 * time.Millisecond)

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "srv") {
		t.Fatalf("output missing: %s", w.Body.String())
	}

	if m := testutil.ToFloat64(statusGauge.WithLabelValues("srv")); m != 1 {
		t.Fatalf("metric %v", m)
	}
}
