package energy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// metricsFetcher polls external energy endpoints (solar inverter, tariff API) and
// exposes cached energy measurements to telemetry signal sources.
type metricsFetcher struct {
	client      *http.Client
	endpoint    string
	priceURL    string
	keplerURL   string
	authToken   string
	basicUser   string
	basicPass   string
	solarKeys   []string
	batteryKeys []string
	availKeys   []string
	priceKeys   []string

	cacheDur   time.Duration
	updateHook func(EnergyStatus)

	mu         sync.Mutex
	lastFetch  time.Time
	lastStatus EnergyStatus
	lastErr    error
}

type metricsFetcherConfig struct {
	Endpoint         string
	PriceURL         string
	KeplerURL        string
	AuthToken        string
	BasicUser        string
	BasicPass        string
	SolarKeys        []string
	BatteryKeys      []string
	BatteryAvailKeys []string
	PriceKeys        []string
	ClientTimeout    time.Duration
	CacheDuration    time.Duration
	UpdateHook       func(EnergyStatus)
}

func newMetricsFetcher(cfg metricsFetcherConfig) (*metricsFetcher, error) {
	if cfg.Endpoint == "" && cfg.PriceURL == "" {
		return nil, errors.New("no energy endpoints configured")
	}

	timeout := cfg.ClientTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	cacheDur := cfg.CacheDuration
	if cacheDur <= 0 {
		cacheDur = 5 * time.Second
	}

	fetcher := &metricsFetcher{
		client: &http.Client{
			Timeout: timeout,
		},
		endpoint:    cfg.Endpoint,
		priceURL:    cfg.PriceURL,
		keplerURL:   cfg.KeplerURL,
		authToken:   strings.TrimSpace(cfg.AuthToken),
		basicUser:   cfg.BasicUser,
		basicPass:   cfg.BasicPass,
		solarKeys:   fallbackKeys(cfg.SolarKeys, []string{"pv_w", "solar_generation_w", "generation_w", "pv_power_w"}),
		batteryKeys: fallbackKeys(cfg.BatteryKeys, []string{"battery_soc", "battery_percent", "soc", "battery_state_percent"}),
		availKeys:   fallbackKeys(cfg.BatteryAvailKeys, []string{"battery_available_mwh", "battery_available_kwh", "battery_energy_mwh", "battery_energy_kwh"}),
		priceKeys:   fallbackKeys(cfg.PriceKeys, []string{"price_eur_kwh", "eur_per_kwh", "electricity_price_eur_kwh"}),
		cacheDur:    cacheDur,
		updateHook:  cfg.UpdateHook,
	}

	return fetcher, nil
}

func fallbackKeys(keys []string, defaults []string) []string {
	out := make([]string, 0, len(keys)+len(defaults))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		out = append(out, defaults...)
	}
	return out
}

func (f *metricsFetcher) withUpdateHook(hook func(EnergyStatus)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateHook = hook
}

func (f *metricsFetcher) Solar(ctx context.Context) (float64, error) {
	status, err := f.ensure(ctx)
	return status.SolarGeneration, err
}

func (f *metricsFetcher) Battery(ctx context.Context) (float64, float64, error) {
	status, err := f.ensure(ctx)
	return status.BatteryPercent, status.BatteryAvailable, err
}

func (f *metricsFetcher) Price(ctx context.Context) (float64, error) {
	status, err := f.ensure(ctx)
	return status.ElectricityPrice, err
}

func (f *metricsFetcher) ClusterPower(ctx context.Context) (float64, error) {
	status, err := f.ensure(ctx)
	return status.ClusterPowerWatts, err
}

func (f *metricsFetcher) ensure(ctx context.Context) (EnergyStatus, error) {
	f.mu.Lock()
	cached := time.Since(f.lastFetch) < f.cacheDur && !f.lastFetch.IsZero()
	status := f.lastStatus
	err := f.lastErr
	f.mu.Unlock()
	if cached {
		return status, err
	}

	status, err = f.fetch(ctx)

	f.mu.Lock()
	f.lastFetch = time.Now()
	if err == nil {
		f.lastStatus = status
	} else {
		// Keep last successful status but still record error
		status = f.lastStatus
	}
	f.lastErr = err
	hook := f.updateHook
	f.mu.Unlock()

	if err == nil && hook != nil {
		hook(status)
	}
	return status, err
}

func (f *metricsFetcher) fetch(ctx context.Context) (EnergyStatus, error) {
	var status EnergyStatus
	var aggregateErr error

	if f.endpoint != "" {
		data, err := f.doRequest(ctx, f.endpoint)
		if err != nil {
			aggregateErr = err
		} else {
			if val, _, ok := f.extractMetric(data, f.solarKeys...); ok {
				status.SolarGeneration = val
			}
			if val, _, ok := f.extractMetric(data, f.batteryKeys...); ok {
				status.BatteryPercent = val
			}
			if val, key, ok := f.extractMetric(data, f.availKeys...); ok {
				lowerKey := strings.ToLower(key)
				switch {
				case strings.HasSuffix(lowerKey, "_kwh"):
					status.BatteryAvailable = val * 1000.0
				case strings.HasSuffix(lowerKey, "_mwh"):
					// Convert MWh (Megawatt-hours) to Wh (Watt-hours)
					status.BatteryAvailable = val * 1000000.0
				default:
					status.BatteryAvailable = val
				}
			}
			// Some inverters expose price together with solar metrics
			if val, _, ok := f.extractMetric(data, f.priceKeys...); ok && val > 0 {
				if val > 20 {
					// Value likely provided in cents
					status.ElectricityPrice = val / 100.0
				} else {
					status.ElectricityPrice = val
				}
			}
		}
	}

	if status.ElectricityPrice <= 0 && f.priceURL != "" {
		if data, err := f.doRequest(ctx, f.priceURL); err == nil {
			if val, _, ok := f.extractMetric(data, f.priceKeys...); ok && val > 0 {
				if val > 20 {
					status.ElectricityPrice = val / 100.0
				} else {
					status.ElectricityPrice = val
				}
			} else if cents, ok := f.extractFloat(data, "price_cents", "cents_per_kwh", "price_cent"); ok && cents > 0 {
				status.ElectricityPrice = cents / 100.0
			}
		} else if aggregateErr == nil {
			aggregateErr = err
		}
	}

	if f.keplerURL != "" {
		// Example query for total cluster power in Watts
		query := "sum(rate(kepler_node_platform_joules_total[1m]))"
		u := fmt.Sprintf("%s/api/v1/query?query=%s", f.keplerURL, strings.ReplaceAll(query, "[", "%5B"))
		u = strings.ReplaceAll(u, "]", "%5D")

		if data, err := f.doRequest(ctx, u); err == nil {
			if val, ok := f.extractPromValue(data); ok {
				status.ClusterPowerWatts = val
			}
		}
	}

	status.Timestamp = time.Now()
	return status, aggregateErr
}

func (f *metricsFetcher) extractPromValue(data map[string]any) (float64, bool) {
	// Parse Prometheus Instant Query response:
	// data.result[0].value[1]
	d, ok := data["data"].(map[string]any)
	if !ok {
		return 0, false
	}
	results, ok := d["result"].([]any)
	if !ok || len(results) == 0 {
		return 0, false
	}
	res, ok := results[0].(map[string]any)
	if !ok {
		return 0, false
	}
	valPair, ok := res["value"].([]any)
	if !ok || len(valPair) < 2 {
		return 0, false
	}
	return toFloat(valPair[1])
}

func (f *metricsFetcher) doRequest(ctx context.Context, url string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if f.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+f.authToken)
	}
	if f.basicUser != "" {
		req.SetBasicAuth(f.basicUser, f.basicPass)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("energy endpoint returned status %d", resp.StatusCode)
	}

	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}

func (f *metricsFetcher) extractMetric(data map[string]any, keys ...string) (float64, string, bool) {
	for _, key := range keys {
		if key == "" {
			continue
		}
		if val, ok := extractFromPath(data, key); ok {
			if f, ok := toFloat(val); ok {
				return f, key, true
			}
		}
	}
	return 0, "", false
}

func (f *metricsFetcher) extractFloat(data map[string]any, keys ...string) (float64, bool) {
	val, _, ok := f.extractMetric(data, keys...)
	return val, ok
}

func extractFromPath(data map[string]any, path string) (any, bool) {
	if data == nil {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var current any = data
	for _, part := range parts {
		switch typed := current.(type) {
		case map[string]any:
			current, _ = typed[part]
		default:
			return nil, false
		}
	}
	if current == nil {
		return nil, false
	}
	return current, true
}

func toFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return 0, false
		}
		// Strip units if present (e.g., "3500 W")
		v = strings.Fields(v)[0]
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	default:
		return 0, false
	}
}
