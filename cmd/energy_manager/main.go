// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	json "github.com/goccy/go-json"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/spf13/viper"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
)

type config struct {
	endpoint    string
	forecast    string
	tariff      string
	tariffCache time.Duration
	fetcherAddr string
	ecoThresh   int
	perfThresh  int
	ecoPV       int
	perfPV      int
	ecoPrice    float64
	perfPrice   float64
}

func loadConfig() config {
	c := config{
		endpoint:    viper.GetString("ENERGY_ENDPOINT"),
		forecast:    viper.GetString("ENG_PV_FORECAST_URL"),
		tariff:      viper.GetString("ENG_TARIFF_URL"),
		tariffCache: 10 * time.Minute,
		ecoThresh:   20,
		perfThresh:  70,
		ecoPV:       30,
		perfPV:      200,
		ecoPrice:    -1,
		perfPrice:   -1,
	}
	if v := viper.GetString("ENG_ECO_THRESH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.ecoThresh = n
		}
	}
	if v := viper.GetString("ENG_PERF_THRESH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.perfThresh = n
		}
	}
	if v := viper.GetString("ENG_ECO_PV"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.ecoPV = n
		}
	}
	if v := viper.GetString("ENG_PERF_PV"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.perfPV = n
		}
	}
	if v := viper.GetString("ENG_ECO_PRICE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			c.ecoPrice = f
		}
	}
	if v := viper.GetString("ENG_PERF_PRICE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			c.perfPrice = f
		}
	}
	if v := viper.GetString("ENG_TARIFF_CACHE_MIN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.tariffCache = time.Duration(n) * time.Minute
		}
	}
	host := viper.GetString("ORCHESTRATOR_HOST")
	if host == "" {
		host = "localhost"
	}
	port := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if port == "" {
		port = "9000"
	}
	c.fetcherAddr = host + ":" + port
	return c
}

func readHTTP(url string) map[string]any {
	if fetcher == nil {
		return map[string]any{}
	}
	backoff := 100 * time.Millisecond
	var err error
	for retries := 0; retries < 3; retries++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		var resp *pb.APICallResponse
		resp, err = fetcher.Fetch(ctx, &pb.APICallRequest{Url: url})
		cancel()
		if err == nil && resp.GetStatus() == http.StatusOK {
			data := resp.GetBody()
			var out map[string]any
			if err = json.Unmarshal(data, &out); err == nil {
				return out
			}
		}
		logging.Logger.Sugar().Warnf("readHTTP failed: %v", err)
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

type priceEntry struct {
	value float64
	ts    time.Time
}

var priceCache = struct {
	// m uses Go's built-in map with the Swiss Table implementation for fast
	// reads and writes even under frequent updates.
	m  map[string]priceEntry
	mu sync.Mutex
}{m: make(map[string]priceEntry)}

var (
	fetcher      pb.APIFetcherClient
	orchestrator pb.LLMServiceClient
	fetcherConn  *grpc.ClientConn
)

var (
	overrideMu   sync.Mutex
	overrideMode string
	currentMode  atomic.Value
)

func connectFetcher(addr string) error {
	keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keep),
	)
	if err != nil {
		return err
	}
	fetcherConn = conn
	fetcher = pb.NewAPIFetcherClient(conn)
	orchestrator = pb.NewLLMServiceClient(conn)
	return nil
}

func readPrice(url string, cacheDur time.Duration) float64 {
	if url == "" {
		return -1
	}
	priceCache.mu.Lock()
	ent, ok := priceCache.m[url]
	if ok && time.Since(ent.ts) < cacheDur {
		val := ent.value
		priceCache.mu.Unlock()
		return val
	}
	priceCache.mu.Unlock()
	data := readHTTP(url)
	for _, k := range []string{"price", "price_cents", "cents_per_kwh", "euro_per_kwh"} {
		if v, ok := data[k]; ok {
			if f, err := strconv.ParseFloat(toString(v), 64); err == nil {
				priceCache.mu.Lock()
				priceCache.m[url] = priceEntry{value: f, ts: time.Now()}
				priceCache.mu.Unlock()
				return f
			}
		}
	}
	return -1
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

type overrideService struct {
	pb.UnimplementedLLMServiceServer
}

func (overrideService) SetEnergyMode(ctx context.Context, req *pb.SetEnergyModeRequest) (*pb.SetEnergyModeReply, error) {
	mode := req.GetMode()
	if mode == "" {
		return nil, status.Error(codes.InvalidArgument, "mode required")
	}
	profile := energy.ParseProfile(mode)
	overrideMu.Lock()
	overrideMode = profile.String()
	overrideMu.Unlock()
	currentMode.Store(profile)
	energy.SetCurrent(profile)
	if orchestrator != nil {
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = orchestrator.SetEnergyMode(c, &pb.SetEnergyModeRequest{Mode: profile.String()})
		cancel()
	}
	return &pb.SetEnergyModeReply{Ok: true}, nil
}

func startRPCServer(port string) (*grpc.Server, net.Listener, error) {
	addr := "127.0.0.1:" + port
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	s := grpc.NewServer(grpc.KeepaliveParams(keepalive.ServerParameters{
		Time:    cfgpkg.GRPCKeepaliveTime(),
		Timeout: cfgpkg.GRPCKeepaliveTimeout(),
	}))
	pb.RegisterLLMServiceServer(s, overrideService{})

	// Register gRPC health check
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	go func() { _ = s.Serve(lis) }()
	return s, lis, nil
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
		return energy.ParseProfile(prev).String()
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
	price := readPrice(cfg.tariff, cfg.tariffCache)
	if price >= 0 {
		if cfg.ecoPrice >= 0 && price > cfg.ecoPrice {
			status = "eco"
		} else if cfg.perfPrice >= 0 && price <= cfg.perfPrice {
			status = "performance"
		}
	}
	overrideMu.Lock()
	om := overrideMode
	overrideMu.Unlock()
	if om != "" {
		status = om
	}
	return energy.ParseProfile(status).String()
}

func processCycle(cfg config, status string) string {
	newStatus := getEnergyStatus(cfg, status)
	if newStatus != status && orchestrator != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, err := orchestrator.SetEnergyMode(ctx, &pb.SetEnergyModeRequest{Mode: newStatus})
		cancel()
		if err != nil {
			logging.Logger.Sugar().Errorf("set energy mode: %v", err)
		}
	}
	profile := energy.ParseProfile(newStatus)
	currentMode.Store(profile)
	energy.SetCurrent(profile)
	return profile.String()
}

func RunE(ctx context.Context) error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	cfg := loadConfig()
	if err := connectFetcher(cfg.fetcherAddr); err != nil {
		return fmt.Errorf("connect fetcher: %w", err)
	}
	defer fetcherConn.Close()
	port := viper.GetString("ENERGY_MANAGER_GRPC_PORT")
	if port == "" {
		port = "9101"
	}
	srv, lis, err := startRPCServer(port)
	if err != nil {
		return fmt.Errorf("grpc listen: %w", err)
	}
	defer lis.Close()
	defer srv.Stop()
	status := "eco"
	profile := energy.ParseProfile(status)
	currentMode.Store(profile)
	energy.SetCurrent(profile)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			status = processCycle(cfg, status)
			logging.Logger.Sugar().Infof("Energy mode: %s", status)
		}
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := RunE(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
