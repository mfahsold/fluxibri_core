package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

type config struct {
	endpoint   string
	forecast   string
	ecoThresh  int
	perfThresh int
	ecoPV      int
	perfPV     int
}

func loadConfig() config {
	c := config{
		endpoint:   os.Getenv("ENERGY_ENDPOINT"),
		forecast:   os.Getenv("ENG_PV_FORECAST_URL"),
		ecoThresh:  20,
		perfThresh: 70,
		ecoPV:      30,
		perfPV:     200,
	}
	if v := os.Getenv("ENG_ECO_THRESH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.ecoThresh = n
		}
	}
	if v := os.Getenv("ENG_PERF_THRESH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.perfThresh = n
		}
	}
	if v := os.Getenv("ENG_ECO_PV"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.ecoPV = n
		}
	}
	if v := os.Getenv("ENG_PERF_PV"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.perfPV = n
		}
	}
	return c
}

func readHTTP(url string) map[string]any {
	backoff := 100 * time.Millisecond
	for retries := 0; retries < 3; retries++ {
		resp, err := http.Get(url) // nolint:gosec
		if err == nil && resp.StatusCode == http.StatusOK {
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			if err == nil {
				var out map[string]any
				if json.Unmarshal(data, &out) == nil {
					return out
				}
			}
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(backoff)
		backoff *= 2
	}
	return map[string]any{}
}

func readForecast(url string) []float64 {
	if url == "" {
		return nil
	}
	data := readHTTP(url)
	if v, ok := data["pv_w"]; ok {
		if arr, ok := v.([]any); ok {
			out := make([]float64, 0, len(arr))
			for _, x := range arr {
				if f, err := strconv.ParseFloat(toString(x), 64); err == nil {
					out = append(out, f)
				}
			}
			return out
		}
	}
	if v, ok := data["forecast"]; ok {
		if arr, ok := v.([]any); ok {
			out := make([]float64, 0, len(arr))
			for _, x := range arr {
				if f, err := strconv.ParseFloat(toString(x), 64); err == nil {
					out = append(out, f)
				}
			}
			return out
		}
	}
	return nil
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	default:
		return ""
	}
}

// readMetrics fetches energy data from a local HTTP endpoint. The metrics
// usually come from Home Assistant or a similar service outside the
// Fluxibri stack. A tiny wrapper keeps this dependency isolated so we can
// swap in a gRPC or Redis-based client later without touching the energy
// logic.
func readMetrics(c config) map[string]any {
	if c.endpoint == "" {
		return map[string]any{}
	}
	return readHTTP(c.endpoint)
}

func determineMode(cfg config, pv float64, soc float64) string {
	if soc < float64(cfg.ecoThresh) || pv < float64(cfg.ecoPV) {
		return "eco"
	}
	if soc > float64(cfg.perfThresh) && pv > float64(cfg.perfPV) {
		return "performance"
	}
	return "balanced"
}

func getEnergyStatus(cfg config, prev string) string {
	data := readMetrics(cfg)
	if len(data) == 0 {
		return prev
	}
	pv, _ := strconv.ParseFloat(toString(data["pv_w"]), 64)
	soc, _ := strconv.ParseFloat(toString(data["battery_soc"]), 64)
	status := determineMode(cfg, pv, soc)
	forecast := readForecast(cfg.forecast)
	if len(forecast) > 0 {
		maxpv := forecast[0]
		for _, v := range forecast {
			if v > maxpv {
				maxpv = v
			}
		}
		fmode := determineMode(cfg, maxpv, soc)
		ranks := map[string]int{"eco": 0, "balanced": 1, "performance": 2}
		if ranks[fmode] > ranks[status] {
			status = fmode
		}
	}
	return status
}

func main() {
	cfg := loadConfig()
	status := "eco"
	for {
		status = getEnergyStatus(cfg, status)
		log.Printf("Energy mode: %s", status)
		time.Sleep(30 * time.Second)
	}
}
