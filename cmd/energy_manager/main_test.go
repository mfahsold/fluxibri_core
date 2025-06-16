package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDetermineMode(t *testing.T) {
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	if out := readHTTP(srv.URL); len(out) != 0 {
		t.Fatalf("expected empty map, got %v", out)
	}
}

func TestReadForecastMalformed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{ not json }"))
	}))
	defer srv.Close()
	if res := readForecast(srv.URL); len(res) != 0 {
		t.Fatalf("expected empty slice, got %v", res)
	}
}

func TestReadForecastFiltersInvalid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, "foo", 1]}`))
	}))
	defer srv.Close()
	res := readForecast(srv.URL)
	if len(res) != 2 || res[0] != 0 || res[1] != 1 {
		t.Fatalf("unexpected result %v", res)
	}
}

func TestGetEnergyStatusForecastPerformance(t *testing.T) {
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 80, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [0, 300, 0]}`))
	}))
	defer forecast.Close()
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "performance" {
		t.Fatalf("mode %s", mode)
	}
}

func TestReadHTTPError(t *testing.T) {
	if out := readHTTP("http://"); len(out) != 0 {
		t.Fatalf("expected empty map on error")
	}
}

func TestToStringUnknown(t *testing.T) {
	if toString(struct{}{}) != "" {
		t.Fatalf("unexpected non-empty string")
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	t.Setenv("ENERGY_ENDPOINT", "http://local/api")
	t.Setenv("ENG_PV_FORECAST_URL", "http://local/forecast")
	t.Setenv("ENG_ECO_THRESH", "15")
	t.Setenv("ENG_PERF_THRESH", "80")
	t.Setenv("ENG_ECO_PV", "25")
	t.Setenv("ENG_PERF_PV", "300")
	cfg := loadConfig()
	if cfg.endpoint != "http://local/api" || cfg.forecast != "http://local/forecast" ||
		cfg.ecoThresh != 15 || cfg.perfThresh != 80 || cfg.ecoPV != 25 || cfg.perfPV != 300 {
		t.Fatalf("config overrides failed: %+v", cfg)
	}
}

func TestGetEnergyStatusPerformance(t *testing.T) {
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 90, "pv_w": 250}`))
	}))
	defer metrics.Close()
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "performance" {
		t.Fatalf("mode %s", mode)
	}
}

func TestGetEnergyStatusForecastBalanced(t *testing.T) {
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"battery_soc": 50, "pv_w": 10}`))
	}))
	defer metrics.Close()
	forecast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pv_w": [50, 40, 20]}`))
	}))
	defer forecast.Close()
	cfg := config{endpoint: metrics.URL, forecast: forecast.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "eco"); mode != "balanced" {
		t.Fatalf("mode %s", mode)
	}
}

func TestReadHTTPRetrySuccess(t *testing.T) {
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
	res := readHTTP(srv.URL)
	if toString(res["ok"]) != "1" {
		t.Fatalf("unexpected result %v", res)
	}
}

func TestGetEnergyStatusRetryFallback(t *testing.T) {
	metrics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer metrics.Close()
	cfg := config{endpoint: metrics.URL, ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if mode := getEnergyStatus(cfg, "balanced"); mode != "balanced" {
		t.Fatalf("fallback failed: %s", mode)
	}
}
