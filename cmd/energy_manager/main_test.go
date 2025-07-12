package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/logging"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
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
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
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
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	fetcher = pb.NewAPIFetcherClient(conn)
	cleanup := func() {
		conn.Close()
		cleanServer()
		fetcher = nil
	}
	return ff, cleanup
}

func TestDetermineMode(t *testing.T) {
	logging.TestLogger(t)
	cfg := config{ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if determineMode(cfg, 10, 10) != "eco" {
		t.Fatalf("expected eco")
	}
	if determineMode(cfg, 250, 80) != "performance" {
		t.Fatalf("expected performance")
	}
	if determineMode(cfg, 100, 50) != "balanced" {
		t.Fatalf("expected balanced")
	}
}

func TestToString(t *testing.T) {
	logging.TestLogger(t)
	if toString(42) != "42" {
		t.Fatalf("int")
	}
	if toString(int64(7)) != "7" {
		t.Fatalf("int64")
	}
	if toString("a") != "a" {
		t.Fatalf("string")
	}
	if toString(3.5) != "3.5" {
		t.Fatalf("float")
	}
}

func TestReadHTTPStatusNotOK(t *testing.T) {
	logging.TestLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	if out := readHTTP(srv.URL); len(out) != 0 {
		t.Fatalf("expected empty map, got %v", out)
	}
	if ff.counts[srv.URL] != 3 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestReadForecastMalformed(t *testing.T) {
	logging.TestLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{ not json }"))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	if res := readForecast(srv.URL); len(res) != 0 {
		t.Fatalf("expected empty slice, got %v", res)
	}
	if ff.counts[srv.URL] != 3 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestReadForecastFiltersInvalid(t *testing.T) {
	logging.TestLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, "foo", 1]}`))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	res := readForecast(srv.URL)
	if len(res) != 2 || res[0] != 0 || res[1] != 1 {
		t.Fatalf("unexpected result %v", res)
	}
	if ff.counts[srv.URL] != 1 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestReadPrice(t *testing.T) {
	logging.TestLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 18.5}`))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	if p := readPrice(srv.URL, time.Hour); p != 18.5 {
		t.Fatalf("price %v", p)
	}
	if ff.counts[srv.URL] != 1 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestReadPriceCache(t *testing.T) {
	logging.TestLogger(t)
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		_, _ = w.Write([]byte(`{"price": 22}`))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	if p := readPrice(srv.URL, time.Hour); p != 22 {
		t.Fatalf("price %v", p)
	}
	if p := readPrice(srv.URL, time.Hour); p != 22 {
		t.Fatalf("price %v", p)
	}
	if ff.counts[srv.URL] != 1 {
		t.Fatalf("expected one fetch, got %d", ff.counts[srv.URL])
	}
}

func TestReadPriceCacheExpire(t *testing.T) {
	logging.TestLogger(t)
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		_, _ = w.Write([]byte(`{"price": 11}`))
	}))
	defer srv.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	if p := readPrice(srv.URL, time.Millisecond); p != 11 {
		t.Fatalf("price %v", p)
	}
	time.Sleep(2 * time.Millisecond)
	if p := readPrice(srv.URL, time.Millisecond); p != 11 {
		t.Fatalf("price %v", p)
	}
	if ff.counts[srv.URL] != 2 {
		t.Fatalf("expected two fetches, got %d", ff.counts[srv.URL])
	}
}

func TestGetEnergyStatusPriceEco(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 90, "pv_w": 250}`))
	}))
	defer metrics.Close()
	tariff := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 55}`))
	}))
	defer tariff.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, tariff: tariff.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200, ecoPrice: 50, perfPrice: 20}
	if mode := getEnergyStatus(cfg, "performance"); mode != "eco" {
		t.Fatalf("price eco %s", mode)
	}
	if ff.counts[tariff.URL] != 1 || ff.counts[metrics.URL] != 1 {
		t.Fatalf("unexpected counts %+v", ff.counts)
	}
}

func TestGetEnergyStatusPricePerformance(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 50, "pv_w": 50}`))
	}))
	defer metrics.Close()
	tariff := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"price": 10}`))
	}))
	defer tariff.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, tariff: tariff.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200, ecoPrice: 50, perfPrice: 15}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "performance" {
		t.Fatalf("price perf %s", mode)
	}
	if ff.counts[tariff.URL] != 1 || ff.counts[metrics.URL] != 1 {
		t.Fatalf("unexpected counts %+v", ff.counts)
	}
}

func TestGetEnergyStatusForecastPerformance(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 80, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, 300, 0]}`))
	}))
	defer forecast.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "performance" {
		t.Fatalf("mode %s", mode)
	}
	if ff.counts[forecast.URL] != 1 || ff.counts[metrics.URL] != 1 {
		t.Fatalf("unexpected counts %+v", ff.counts)
	}
}

func TestReadHTTPError(t *testing.T) {
	logging.TestLogger(t)
	if out := readHTTP("http://"); len(out) != 0 {
		t.Fatalf("expected empty map on error")
	}
}

func TestToStringUnknown(t *testing.T) {
	logging.TestLogger(t)
	if toString(struct{}{}) != "" {
		t.Fatalf("unexpected non-empty string")
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	logging.TestLogger(t)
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
	cfg := loadConfig()
	if cfg.endpoint != "http://local/api" || cfg.forecast != "http://local/forecast" || cfg.tariff != "http://local/tariff" ||
		cfg.ecoThresh != 15 || cfg.perfThresh != 80 || cfg.ecoPV != 25 || cfg.perfPV != 300 || cfg.ecoPrice != 45 || cfg.perfPrice != 15 ||
		cfg.tariffCache != 5*time.Minute {
		t.Fatalf("config overrides failed: %+v", cfg)
	}
}

func TestGetEnergyStatusPerformance(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 90, "pv_w": 250}`))
	}))
	defer metrics.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "performance" {
		t.Fatalf("mode %s", mode)
	}
	if ff.counts[metrics.URL] != 1 {
		t.Fatalf("unexpected count %d", ff.counts[metrics.URL])
	}
}

func TestGetEnergyStatusForecastBalanced(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 50, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [50, 40, 20]}`))
	}))
	defer forecast.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "eco"); mode != "balanced" {
		t.Fatalf("mode %s", mode)
	}
	if ff.counts[forecast.URL] != 1 || ff.counts[metrics.URL] != 1 {
		t.Fatalf("unexpected counts %+v", ff.counts)
	}
}

func TestReadHTTPRetrySuccess(t *testing.T) {
	logging.TestLogger(t)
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
	ff, cleanup := withFetcher(t)
	defer cleanup()
	res := readHTTP(srv.URL)
	if toString(res["ok"]) != "1" {
		t.Fatalf("unexpected result %v", res)
	}
	if ff.counts[srv.URL] != 3 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestReadHTTPLogsRetry(t *testing.T) {
	logging.TestLogger(t)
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
	ff, cleanup := withFetcher(t)
	defer cleanup()
	var buf bytes.Buffer
	oldOut := log.Writer()
	oldFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() { log.SetOutput(oldOut); log.SetFlags(oldFlags) }()

	res := readHTTP(srv.URL)
	if toString(res["ok"]) != "1" {
		t.Fatalf("unexpected result %v", res)
	}
	if !strings.Contains(buf.String(), "readHTTP failed") {
		t.Fatalf("expected log entry, got %q", buf.String())
	}
	if ff.counts[srv.URL] != 2 {
		t.Fatalf("unexpected fetch count %d", ff.counts[srv.URL])
	}
}

func TestGetEnergyStatusRetryFallback(t *testing.T) {
	logging.TestLogger(t)
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer metrics.Close()
	ff, cleanup := withFetcher(t)
	defer cleanup()
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "balanced" {
		t.Fatalf("fallback failed: %s", mode)
	}
	if ff.counts[metrics.URL] != 3 {
		t.Fatalf("unexpected count %d", ff.counts[metrics.URL])
	}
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
	logging.TestLogger(t)
	dm := &dynamicMetrics{res: `{"battery_soc": 30, "pv_w": 40}`}
	metricsSrv := httptest.NewServer(dm)
	defer metricsSrv.Close()

	_, cleanup := withFetcher(t)
	defer cleanup()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen orchestrator: %v", err)
	}
	rec := &modeRecorder{}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, rec)
	go s.Serve(lis)
	defer func() {
		s.Stop()
		lis.Close()
	}()

	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial orchestrator: %v", err)
	}
	orchestrator = pb.NewLLMServiceClient(conn)
	defer func() {
		orchestrator = nil
		conn.Close()
	}()

	cfg := config{endpoint: metricsSrv.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	status := "eco"
	status = processCycle(cfg, status)
	if rec.mode != "balanced" || status != "balanced" {
		t.Fatalf("first mode %s status %s", rec.mode, status)
	}

	dm.set(`{"battery_soc": 90, "pv_w": 250}`)
	status = processCycle(cfg, status)
	if rec.mode != "performance" || status != "performance" {
		t.Fatalf("second mode %s status %s", rec.mode, status)
	}
}

func TestSetEnergyModeRPC(t *testing.T) {
	logging.TestLogger(t)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen orchestrator: %v", err)
	}
	rec := &modeRecorder{}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, rec)
	go s.Serve(lis)
	defer func() {
		s.Stop()
		lis.Close()
	}()

	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial orchestrator: %v", err)
	}
	orchestrator = pb.NewLLMServiceClient(conn)
	defer func() {
		orchestrator = nil
		conn.Close()
	}()

	srv, l, err := startRPCServer("0")
	if err != nil {
		t.Fatalf("startRPCServer: %v", err)
	}
	defer func() {
		srv.Stop()
		l.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cconn, err := grpc.DialContext(ctx, l.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock())
	if err != nil {
		t.Fatalf("dial energy manager: %v", err)
	}
	defer cconn.Close()
	client := pb.NewLLMServiceClient(cconn)

	if _, err := client.SetEnergyMode(context.Background(), &pb.SetEnergyModeRequest{Mode: "performance"}); err != nil {
		t.Fatalf("rpc call: %v", err)
	}

	if rec.mode != "performance" {
		t.Fatalf("orchestrator mode %s", rec.mode)
	}
	overrideMu.Lock()
	om := overrideMode
	overrideMu.Unlock()
	if om != "performance" {
		t.Fatalf("override %s", om)
	}
	if cur, _ := currentMode.Load().(string); cur != "performance" {
		t.Fatalf("current %s", cur)
	}
}
