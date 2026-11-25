package energy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetricsFetcherFetch(t *testing.T) {
	var requests int32
	solarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		fmt.Fprint(w, `{
			"pv_w": 1234.5,
			"battery_soc": 78.9,
			"battery_available_kwh": 12.3
		}`)
	}))
	defer solarSrv.Close()

	priceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"price_cents": 25.5}`)
	}))
	defer priceSrv.Close()

	cfg := metricsFetcherConfig{
		Endpoint:         solarSrv.URL,
		PriceURL:         priceSrv.URL,
		CacheDuration:    time.Second,
		ClientTimeout:    time.Second,
		SolarKeys:        []string{"pv_w"},
		BatteryKeys:      []string{"battery_soc"},
		BatteryAvailKeys: []string{"battery_available_kwh"},
		PriceKeys:        []string{"price_eur_kwh"},
	}
	fetcher, err := newMetricsFetcher(cfg)
	if err != nil {
		t.Fatalf("newMetricsFetcher: %v", err)
	}

	ctx := context.Background()

	solar, err := fetcher.Solar(ctx)
	if err != nil {
		t.Fatalf("fetch solar: %v", err)
	}
	if solar != 1234.5 {
		t.Fatalf("solar mismatch: got %f", solar)
	}

	pct, avail, err := fetcher.Battery(ctx)
	if err != nil {
		t.Fatalf("fetch battery: %v", err)
	}
	if pct != 78.9 {
		t.Fatalf("battery percent mismatch: got %f", pct)
	}
	// battery available provided in kWh and converted to Wh
	if avail != 12300 {
		t.Fatalf("battery available mismatch: got %f", avail)
	}

	price, err := fetcher.Price(ctx)
	if err != nil {
		t.Fatalf("fetch price: %v", err)
	}
	if price != 0.255 {
		t.Fatalf("price mismatch: got %f", price)
	}

	// Second call within cache duration should reuse cache
	_, _ = fetcher.Solar(ctx)
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("expected 1 request, got %d", got)
	}
}

func TestMetricsFetcherCustomKeys(t *testing.T) {
	solarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"energy": {"pv": {"ac": {"power_w": 640}}},
			"battery": {"state": {"soc": 55.5}, "available_mwh": 6.4}
		}`)
	}))
	defer solarSrv.Close()

	cfg := metricsFetcherConfig{
		Endpoint:         solarSrv.URL,
		SolarKeys:        []string{"energy.pv.ac.power_w"},
		BatteryKeys:      []string{"battery.state.soc"},
		BatteryAvailKeys: []string{"battery.available_mwh"},
		CacheDuration:    time.Second,
		ClientTimeout:    time.Second,
	}

	fetcher, err := newMetricsFetcher(cfg)
	if err != nil {
		t.Fatalf("newMetricsFetcher: %v", err)
	}

	ctx := context.Background()
	solar, err := fetcher.Solar(ctx)
	if err != nil {
		t.Fatalf("fetch solar: %v", err)
	}
	if solar != 640 {
		t.Fatalf("expected solar 640, got %f", solar)
	}

	pct, avail, err := fetcher.Battery(ctx)
	if err != nil {
		t.Fatalf("fetch battery: %v", err)
	}
	if pct != 55.5 {
		t.Fatalf("expected battery percent 55.5, got %f", pct)
	}
	if avail != 6400000 {
		t.Fatalf("expected battery available 6.4MWh (6,400,000 Wh), got %f", avail)
	}
}

func TestMetricsFetcherAuth(t *testing.T) {
	const token = "secret-token"
	solarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"pv_w": 10, "battery_soc": 90}`)
	}))
	defer solarSrv.Close()

	cfg := metricsFetcherConfig{
		Endpoint:         solarSrv.URL,
		AuthToken:        token,
		CacheDuration:    time.Second,
		ClientTimeout:    time.Second,
		SolarKeys:        []string{"pv_w"},
		BatteryKeys:      []string{"battery_soc"},
		PriceKeys:        []string{"price"},
		BatteryAvailKeys: []string{},
	}
	fetcher, err := newMetricsFetcher(cfg)
	if err != nil {
		t.Fatalf("newMetricsFetcher: %v", err)
	}

	ctx := context.Background()
	if _, err := fetcher.Solar(ctx); err != nil {
		t.Fatalf("fetch solar with auth: %v", err)
	}
}
