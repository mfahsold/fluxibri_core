// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type forwardFetcher struct {
	pb.UnimplementedAPIFetcherServer
	counts map[string]int
}

func (f *forwardFetcher) Fetch(ctx context.Context, req *pb.APICallRequest) (*pb.APICallResponse, error) {
	f.counts[req.GetUrl()]++
	resp, err := http.Get(req.GetUrl())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return &pb.APICallResponse{Status: int32(resp.StatusCode), Body: data}, nil
}

func startFetcherServer(t *testing.T) (string, *forwardFetcher, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen on TCP")
	ff := &forwardFetcher{counts: make(map[string]int)}
	s := grpc.NewServer()
	pb.RegisterAPIFetcherServer(s, ff)
	go s.Serve(lis)
	cleanup := func() {
		s.Stop()
		lis.Close()
	}
	return lis.Addr().String(), ff, cleanup
}

func withFetcher(t *testing.T) (*forwardFetcher, func()) {
	addr, ff, cleanServer := startFetcherServer(t)
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial gRPC server")
	fetcher = pb.NewAPIFetcherClient(conn)
	cleanup := func() {
		conn.Close()
		cleanServer()
		fetcher = nil
	}
	return ff, cleanup
}

func TestDetermineMode(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Config")
	cfg := config{ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	logger.SectionEnd("Setup Config")

	logger.SectionStart("Test Eco Mode")
	testutil.AssertEqual(t, "eco", determineMode(cfg, 10, 10), "eco mode determination")
	logger.SectionEnd("Test Eco Mode")

	logger.SectionStart("Test Performance Mode")
	testutil.AssertEqual(t, "performance", determineMode(cfg, 250, 80), "performance mode determination")
	logger.SectionEnd("Test Performance Mode")

	logger.SectionStart("Test Balanced Mode")
	testutil.AssertEqual(t, "balanced", determineMode(cfg, 100, 50), "balanced mode determination")
	logger.Success("All mode determinations correct")
	logger.SectionEnd("Test Balanced Mode")
}

func TestToString(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Int Conversion")
	testutil.AssertEqual(t, "42", toString(42), "int conversion")
	logger.SectionEnd("Test Int Conversion")

	logger.SectionStart("Test Int64 Conversion")
	testutil.AssertEqual(t, "7", toString(int64(7)), "int64 conversion")
	logger.SectionEnd("Test Int64 Conversion")

	logger.SectionStart("Test String Conversion")
	testutil.AssertEqual(t, "a", toString("a"), "string conversion")
	logger.SectionEnd("Test String Conversion")

	logger.SectionStart("Test Float Conversion")
	testutil.AssertEqual(t, "3.5", toString(3.5), "float conversion")
	logger.Success("All type conversions work correctly")
	logger.SectionEnd("Test Float Conversion")
}

func TestReadHTTPStatusNotOK(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test HTTP Read")
	out := readHTTP(srv.URL)
	testutil.AssertEqual(t, 0, len(out), "expected empty map on 404")
	testutil.AssertEqual(t, 3, ff.counts[srv.URL], "expected 3 fetch attempts")
	logger.Success("HTTP error handling works correctly")
	logger.SectionEnd("Test HTTP Read")
}

func TestReadForecastMalformed(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{ not json }"))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test Malformed Forecast Read")
	res := readForecast(srv.URL)
	testutil.AssertEqual(t, 0, len(res), "expected empty slice on malformed JSON")
	testutil.AssertEqual(t, 3, ff.counts[srv.URL], "expected 3 retry attempts")
	logger.Success("Malformed forecast handling works correctly")
	logger.SectionEnd("Test Malformed Forecast Read")
}

func TestReadForecastFiltersInvalid(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, "foo", 1]}`))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test Forecast Filtering")
	res := readForecast(srv.URL)
	testutil.AssertEqual(t, 2, len(res), "expected 2 valid values")
	testutil.AssertEqual(t, 0, res[0], "first value")
	testutil.AssertEqual(t, 1, res[1], "second value")
	testutil.AssertEqual(t, 1, ff.counts[srv.URL], "expected 1 fetch attempt")
	logger.Success("Forecast filtering works correctly")
	logger.SectionEnd("Test Forecast Filtering")
}

func TestReadPrice(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 18.5}`))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test Price Reading")
	price := readPrice(srv.URL, time.Hour)
	testutil.AssertEqual(t, 18.5, price, "price value")
	testutil.AssertEqual(t, 1, ff.counts[srv.URL], "expected 1 fetch attempt")
	logger.Success("Price reading works correctly")
	logger.SectionEnd("Test Price Reading")
}

func TestReadPriceCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		_, _ = w.Write([]byte(`{"price": 22}`))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test First Price Read")
	price1 := readPrice(srv.URL, time.Hour)
	testutil.AssertEqual(t, 22, price1, "first price value")
	logger.SectionEnd("Test First Price Read")

	logger.SectionStart("Test Cached Price Read")
	price2 := readPrice(srv.URL, time.Hour)
	testutil.AssertEqual(t, 22, price2, "cached price value")
	testutil.AssertEqual(t, 1, ff.counts[srv.URL], "expected only 1 fetch attempt")
	logger.Success("Price caching works correctly")
	logger.SectionEnd("Test Cached Price Read")
}

func TestReadPriceCacheExpire(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		_, _ = w.Write([]byte(`{"price": 11}`))
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test First Price Read")
	price1 := readPrice(srv.URL, time.Millisecond)
	testutil.AssertEqual(t, 11, price1, "first price value")
	logger.SectionEnd("Test First Price Read")

	logger.SectionStart("Wait for Cache Expiry")
	time.Sleep(2 * time.Millisecond)
	logger.SectionEnd("Wait for Cache Expiry")

	logger.SectionStart("Test Expired Cache Read")
	price2 := readPrice(srv.URL, time.Millisecond)
	testutil.AssertEqual(t, 11, price2, "expired cache price value")
	testutil.AssertEqual(t, 2, ff.counts[srv.URL], "expected 2 fetch attempts")
	logger.Success("Price cache expiry works correctly")
	logger.SectionEnd("Test Expired Cache Read")
}

func TestGetEnergyStatusPriceEco(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Servers")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 90, "pv_w": 250}`))
	}))
	defer metrics.Close()
	tariff := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 55}`))
	}))
	defer tariff.Close()
	logger.SectionEnd("Setup Test Servers")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Get Status")
	cfg := config{endpoint: metrics.URL, tariff: tariff.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200, ecoPrice: 50, perfPrice: 20}
	mode := getEnergyStatus(cfg, "performance")
	testutil.AssertEqual(t, "eco", mode, "price-based eco mode")
	testutil.AssertEqual(t, 1, ff.counts[tariff.URL], "tariff fetch count")
	testutil.AssertEqual(t, 1, ff.counts[metrics.URL], "metrics fetch count")
	logger.Success("Price-based eco mode detection works correctly")
	logger.SectionEnd("Setup Config and Get Status")
}

func TestGetEnergyStatusPricePerformance(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Servers")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 50, "pv_w": 50}`))
	}))
	defer metrics.Close()
	tariff := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 10}`))
	}))
	defer tariff.Close()
	logger.SectionEnd("Setup Test Servers")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Get Status")
	cfg := config{endpoint: metrics.URL, tariff: tariff.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200, ecoPrice: 50, perfPrice: 15}
	mode := getEnergyStatus(cfg, "balanced")
	testutil.AssertEqual(t, "performance", mode, "price-based performance mode")
	testutil.AssertEqual(t, 1, ff.counts[tariff.URL], "tariff fetch count")
	testutil.AssertEqual(t, 1, ff.counts[metrics.URL], "metrics fetch count")
	logger.Success("Price-based performance mode detection works correctly")
	logger.SectionEnd("Setup Config and Get Status")
}

func TestGetEnergyStatusForecastPerformance(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Servers")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 80, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, 300, 0]}`))
	}))
	defer forecast.Close()
	logger.SectionEnd("Setup Test Servers")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Get Status")
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	mode := getEnergyStatus(cfg, "balanced")
	testutil.AssertEqual(t, "performance", mode, "forecast-based performance mode")
	testutil.AssertEqual(t, 1, ff.counts[forecast.URL], "forecast fetch count")
	testutil.AssertEqual(t, 1, ff.counts[metrics.URL], "metrics fetch count")
	logger.Success("Forecast-based performance mode detection works correctly")
	logger.SectionEnd("Setup Config and Get Status")
}

func TestReadHTTPError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test HTTP Error Handling")
	out := readHTTP("http://")
	testutil.AssertEqual(t, 0, len(out), "expected empty map on error")
	logger.Success("HTTP error handling works correctly")
	logger.SectionEnd("Test HTTP Error Handling")
}

func TestToStringUnknown(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Unknown Type Conversion")
	result := toString(struct{}{})
	testutil.AssertEqual(t, "", result, "expected non-empty string for unknown type")
	logger.Success("Unknown type conversion works correctly")
	logger.SectionEnd("Test Unknown Type Conversion")
}

func TestLoadConfigOverrides(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment Variables")
	t.Setenv("ENERGY_ENDPOINT", "http://local/api")
	t.Setenv("ENG_PV_FORECAST_URL", "http://local/forecast")
	t.Setenv("ENG_TARIFF_URL", "http://local/tariff")
	t.Setenv("ENG_ECO_THRESH", "15")
	t.Setenv("ENG_PERF_THRESH", "80")
	t.Setenv("ENG_ECO_PV", "25")
	t.Setenv("ENG_PERF_PV", "300")
	t.Setenv("ENG_ECO_PRICE", "45")
	t.Setenv("ENG_PERF_PRICE", "15")
	t.Setenv("ENG_TARIFF_CACHE_MIN", "5")
	logger.SectionEnd("Setup Environment Variables")

	logger.SectionStart("Load and Validate Config")
	cfg := loadConfig()
	testutil.AssertEqual(t, "http://local/api", cfg.endpoint, "endpoint override")
	testutil.AssertEqual(t, "http://local/forecast", cfg.forecast, "forecast override")
	testutil.AssertEqual(t, "http://local/tariff", cfg.tariff, "tariff override")
	testutil.AssertEqual(t, 15, cfg.ecoThresh, "eco threshold override")
	testutil.AssertEqual(t, 80, cfg.perfThresh, "performance threshold override")
	testutil.AssertEqual(t, 25, cfg.ecoPV, "eco PV override")
	testutil.AssertEqual(t, 300, cfg.perfPV, "performance PV override")
	testutil.AssertEqual(t, 45, cfg.ecoPrice, "eco price override")
	testutil.AssertEqual(t, 15, cfg.perfPrice, "performance price override")
	testutil.AssertEqual(t, 5*time.Minute, cfg.tariffCache, "tariff cache override")
	logger.Success("Configuration overrides work correctly")
	logger.SectionEnd("Load and Validate Config")
}

func TestGetEnergyStatusPerformance(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 90, "pv_w": 250}`))
	}))
	defer metrics.Close()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Get Status")
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	mode := getEnergyStatus(cfg, "balanced")
	testutil.AssertEqual(t, "performance", mode, "energy status mode")
	testutil.AssertEqual(t, 1, ff.counts[metrics.URL], "fetch count")
	logger.Success("Performance mode detection works correctly")
	logger.SectionEnd("Setup Config and Get Status")
}

func TestGetEnergyStatusForecastBalanced(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Servers")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 50, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [50, 40, 20]}`))
	}))
	defer forecast.Close()
	logger.SectionEnd("Setup Test Servers")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Get Status")
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	mode := getEnergyStatus(cfg, "eco")
	testutil.AssertEqual(t, "balanced", mode, "energy status mode")
	testutil.AssertEqual(t, 1, ff.counts[forecast.URL], "forecast fetch count")
	testutil.AssertEqual(t, 1, ff.counts[metrics.URL], "metrics fetch count")
	logger.Success("Forecast-based balanced mode detection works correctly")
	logger.SectionEnd("Setup Config and Get Status")
}

func TestReadHTTPRetrySuccess(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server with Retry Logic")
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count < 2 {
			w.WriteHeader(http.StatusInternalServerError)
		} else {
			_, _ = w.Write([]byte(`{"ok": 1}`))
		}
		count++
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server with Retry Logic")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Test HTTP Read with Retry")
	res := readHTTP(srv.URL)
	testutil.AssertEqual(t, "1", toString(res["ok"]), "successful retry result")
	testutil.AssertEqual(t, 3, ff.counts[srv.URL], "expected 3 fetch attempts")
	logger.Success("HTTP retry mechanism works correctly")
	logger.SectionEnd("Test HTTP Read with Retry")
}

func TestReadHTTPLogsRetry(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server with Retry Logic")
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count == 0 {
			w.WriteHeader(http.StatusInternalServerError)
		} else {
			_, _ = w.Write([]byte(`{"ok": 1}`))
		}
		count++
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Test Server with Retry Logic")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Logging")
	testutil.AssertNoError(t, logging.Init("debug"), "init logging")
	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "timestamp"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel)
	logging.Logger = zap.New(core)
	logger.SectionEnd("Setup Logging")

	logger.SectionStart("Test HTTP Read with Retry")
	res := readHTTP(srv.URL)
	testutil.AssertEqual(t, "1", toString(res["ok"]), "successful retry result")
	testutil.AssertTrue(t, strings.Contains(buf.String(), "readHTTP failed"), "expected log entry")
	testutil.AssertEqual(t, 2, ff.counts[srv.URL], "expected 2 fetch attempts")
	logger.Success("HTTP retry with logging works correctly")
	logger.SectionEnd("Test HTTP Read with Retry")
}

func TestGetEnergyStatusRetryFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Failing Test Server")
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer metrics.Close()
	logger.SectionEnd("Setup Failing Test Server")

	logger.SectionStart("Setup Fetcher")
	ff, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Config and Test Fallback")
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	mode := getEnergyStatus(cfg, "balanced")
	testutil.AssertEqual(t, "balanced", mode, "fallback mode")
	testutil.AssertEqual(t, 3, ff.counts[metrics.URL], "expected 3 retry attempts")
	logger.Success("Retry fallback mechanism works correctly")
	logger.SectionEnd("Setup Config and Test Fallback")
}

type modeRecorder struct {
	pb.UnimplementedLLMServiceServer
	mode string
}

type dynamicMetrics struct {
	mu  sync.Mutex
	res string
}

func (d *dynamicMetrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, _ = w.Write([]byte(d.res))
}

func (d *dynamicMetrics) set(res string) {
	d.mu.Lock()
	d.res = res
	d.mu.Unlock()
}

func (m *modeRecorder) SetEnergyMode(ctx context.Context, req *pb.SetEnergyModeRequest) (*pb.SetEnergyModeReply, error) {
	m.mode = req.GetMode()
	return &pb.SetEnergyModeReply{Ok: true}, nil
}

func TestProcessCycleModeChange(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Dynamic Metrics Server")
	dm := &dynamicMetrics{res: `{"battery_soc": 30, "pv_w": 40}`}
	metricsSrv := httptest.NewServer(dm)
	defer metricsSrv.Close()
	logger.SectionEnd("Setup Dynamic Metrics Server")

	logger.SectionStart("Setup Fetcher")
	_, cleanup := withFetcher(t)
	defer cleanup()
	logger.SectionEnd("Setup Fetcher")

	logger.SectionStart("Setup Orchestrator Server")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen orchestrator")
	rec := &modeRecorder{}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, rec)
	go s.Serve(lis)
	defer func() {
		s.Stop()
		lis.Close()
	}()
	logger.SectionEnd("Setup Orchestrator Server")

	logger.SectionStart("Setup Orchestrator Client")
	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator")
	orchestrator = pb.NewLLMServiceClient(conn)
	defer func() {
		orchestrator = nil
		conn.Close()
	}()
	logger.SectionEnd("Setup Orchestrator Client")

	logger.SectionStart("Test First Mode Change")
	cfg := config{endpoint: metricsSrv.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	status := "eco"
	status = processCycle(cfg, status)
	testutil.AssertEqual(t, "balanced", rec.mode, "first mode change")
	testutil.AssertEqual(t, "balanced", status, "first status change")
	logger.SectionEnd("Test First Mode Change")

	logger.SectionStart("Test Second Mode Change")
	dm.set(`{"battery_soc": 90, "pv_w": 250}`)
	status = processCycle(cfg, status)
	testutil.AssertEqual(t, "performance", rec.mode, "second mode change")
	testutil.AssertEqual(t, "performance", status, "second status change")
	logger.Success("Mode change cycle works correctly")
	logger.SectionEnd("Test Second Mode Change")
}

func TestSetEnergyModeRPC(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Orchestrator Server")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen orchestrator")
	rec := &modeRecorder{}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, rec)
	go s.Serve(lis)
	defer func() {
		s.Stop()
		lis.Close()
	}()
	logger.SectionEnd("Setup Orchestrator Server")

	logger.SectionStart("Setup Orchestrator Client")
	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator")
	orchestrator = pb.NewLLMServiceClient(conn)
	defer func() {
		orchestrator = nil
		conn.Close()
	}()
	logger.SectionEnd("Setup Orchestrator Client")

	logger.SectionStart("Start Energy Manager RPC Server")
	srv, l, err := startRPCServer("0")
	testutil.AssertNoError(t, err, "startRPCServer")
	defer func() {
		srv.Stop()
		l.Close()
	}()
	logger.SectionEnd("Start Energy Manager RPC Server")

	logger.SectionStart("Setup Energy Manager Client")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cconn, err := grpc.DialContext(ctx, l.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock())
	testutil.AssertNoError(t, err, "dial energy manager")
	defer cconn.Close()
	client := pb.NewLLMServiceClient(cconn)
	logger.SectionEnd("Setup Energy Manager Client")

	logger.SectionStart("Test RPC Call")
	_, err = client.SetEnergyMode(context.Background(), &pb.SetEnergyModeRequest{Mode: "performance"})
	testutil.AssertNoError(t, err, "RPC call")
	testutil.AssertEqual(t, "performance", rec.mode, "orchestrator mode")
	logger.SectionEnd("Test RPC Call")

	logger.SectionStart("Validate Override Mode")
	overrideMu.Lock()
	om := overrideMode
	overrideMu.Unlock()
	testutil.AssertEqual(t, "performance", om, "override mode")
	testutil.AssertEqual(t, "performance", currentMode.Load().(energy.Profile).String(), "current mode")
	logger.Success("RPC energy mode setting works correctly")
	logger.SectionEnd("Validate Override Mode")
}
