// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package energy provides real-time energy signal telemetry and streaming
package energy

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// SignalSource represents a real-time energy signal source
type SignalSource interface {
	GetSignal(ctx context.Context) (Signal, error)
	Name() string
}

// Signal represents a single energy measurement
type Signal struct {
	Source    string            `json:"source"`
	Value     float64           `json:"value"`
	Unit      string            `json:"unit"`
	Timestamp time.Time         `json:"timestamp"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// EnergyStatus represents aggregated current energy state
type EnergyStatus struct {
	SolarGeneration   float64           `json:"solar_generation_w"`
	BatteryPercent    float64           `json:"battery_percent"`
	BatteryLevel      float64           `json:"battery_level"`
	BatteryAvailable  float64           `json:"battery_available_mwh"`
	ElectricityPrice  float64           `json:"electricity_price_eur_kwh"`
	GridPrice         float64           `json:"grid_price_eur_kwh"`
	HardwareStatus    map[string]string `json:"hardware_status"`
	CurrentTier       string            `json:"current_tier"`
	CurrentMode       string            `json:"current_mode"`
	ClusterPowerWatts float64           `json:"cluster_power_w"`
	EnergyBudget      float64           `json:"energy_budget_mws"`
	Timestamp         time.Time         `json:"timestamp"`
}

// Telemetry manages real-time energy signal streaming
type Telemetry struct {
	mu             sync.RWMutex
	sources        map[string]SignalSource
	subscribers    map[string][]chan Signal
	lastStatus     EnergyStatus
	updateInterval time.Duration
	stopChan       chan struct{}
	pollCtx        context.Context
	pollCancel     context.CancelFunc
}

// NewTelemetry creates a new energy telemetry manager
func NewTelemetry(updateInterval time.Duration) *Telemetry {
	ctx, cancel := context.WithCancel(context.Background())
	return &Telemetry{
		sources:        make(map[string]SignalSource),
		subscribers:    make(map[string][]chan Signal),
		updateInterval: updateInterval,
		stopChan:       make(chan struct{}),
		pollCtx:        ctx,
		pollCancel:     cancel,
	}
}

// RegisterSource registers a new energy signal source
func (t *Telemetry) RegisterSource(source SignalSource) error {
	if source == nil {
		return fmt.Errorf("source cannot be nil")
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	name := source.Name()
	if _, exists := t.sources[name]; exists {
		return fmt.Errorf("source %q already registered", name)
	}
	t.sources[name] = source
	t.subscribers[name] = make([]chan Signal, 0)
	logging.Logger.Sugar().Infow("energy source registered", "source", name)
	return nil
}

// Subscribe returns a channel that receives signals from a given source
func (t *Telemetry) Subscribe(source string) (chan Signal, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, exists := t.sources[source]; !exists {
		return nil, fmt.Errorf("source %q not registered", source)
	}

	ch := make(chan Signal, 10)
	t.subscribers[source] = append(t.subscribers[source], ch)
	return ch, nil
}

// Unsubscribe removes a channel from the subscription list
func (t *Telemetry) Unsubscribe(source string, ch chan Signal) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	subscribers, exists := t.subscribers[source]
	if !exists {
		return fmt.Errorf("source %q not found", source)
	}

	for i, sub := range subscribers {
		if sub == ch {
			t.subscribers[source] = append(subscribers[:i], subscribers[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("subscriber not found")
}

// GetLatestStatus returns the most recent aggregated energy status
func (t *Telemetry) GetLatestStatus() EnergyStatus {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.lastStatus
}

// UpdateStatus updates the current energy status (e.g., from orchestrator)
func (t *Telemetry) UpdateStatus(status EnergyStatus) {
	t.mu.Lock()
	defer t.mu.Unlock()

	status.Timestamp = time.Now()
	t.lastStatus = status
}

// Start begins polling energy sources and notifying subscribers
func (t *Telemetry) Start() error {
	t.mu.RLock()
	numSources := len(t.sources)
	t.mu.RUnlock()

	if numSources == 0 {
		return fmt.Errorf("no energy sources registered")
	}

	go t.pollLoop()
	logging.Logger.Sugar().Infow("energy telemetry started", "update_interval_ms", t.updateInterval.Milliseconds())
	return nil
}

// pollLoop polls registered sources and broadcasts signals
func (t *Telemetry) pollLoop() {
	ticker := time.NewTicker(t.updateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-t.stopChan:
			return
		case <-t.pollCtx.Done():
			return
		case <-ticker.C:
			t.pollSources()
		}
	}
}

// pollSources retrieves current signals from all sources
func (t *Telemetry) pollSources() {
	t.mu.RLock()
	sources := make(map[string]SignalSource)
	for name, source := range t.sources {
		sources[name] = source
	}
	subscribers := make(map[string][]chan Signal)
	for name, subs := range t.subscribers {
		subscribers[name] = append([]chan Signal{}, subs...)
	}
	t.mu.RUnlock()

	ctx, cancel := context.WithTimeout(t.pollCtx, t.updateInterval/2)
	defer cancel()

	currentStatus := t.GetLatestStatus()
	updatedStatus := currentStatus
	updated := false

	for name, source := range sources {
		signal, err := source.GetSignal(ctx)
		if err != nil {
			logging.Logger.Sugar().Debugw("energy source poll failed", "source", name, "error", err)
			continue
		}

		switch signal.Source {
		case "solar":
			updatedStatus.SolarGeneration = signal.Value
			updated = true
		case "battery":
			// Support both BatteryPercent and BatteryLevel for different sources
			updatedStatus.BatteryPercent = signal.Value
			updatedStatus.BatteryLevel = signal.Value
			if raw, ok := signal.Metadata["available_mwh"]; ok {
				if val, err := strconv.ParseFloat(raw, 64); err == nil {
					updatedStatus.BatteryAvailable = val
				}
			}
			updated = true
		case "price":
			// Set both price fields for compatibility
			updatedStatus.ElectricityPrice = signal.Value
			updatedStatus.GridPrice = signal.Value
			updated = true
		case "cluster_power":
			updatedStatus.ClusterPowerWatts = signal.Value
			updated = true
		}

		for _, ch := range subscribers[name] {
			select {
			case ch <- signal:
			case <-t.stopChan:
				return
			default:
				logging.Logger.Sugar().Debugw("subscriber buffer full", "source", name)
			}
		}
	}

	if updated {
		t.UpdateStatus(updatedStatus)
	}
}

// Stop gracefully shuts down the telemetry system
func (t *Telemetry) Stop() error {
	close(t.stopChan)
	t.pollCancel()

	t.mu.Lock()
	for _, subs := range t.subscribers {
		for _, ch := range subs {
			close(ch)
		}
	}
	t.subscribers = make(map[string][]chan Signal)
	t.mu.Unlock()

	logging.Logger.Sugar().Info("energy telemetry stopped")
	return nil
}

// SolarSource is a stub implementation
type SolarSource struct {
	getFunc func(ctx context.Context) (float64, error)
}

// NewSolarSource creates a new solar signal source
func NewSolarSource(getFunc func(ctx context.Context) (float64, error)) *SolarSource {
	return &SolarSource{getFunc: getFunc}
}

// Name returns the source identifier
func (s *SolarSource) Name() string { return "solar" }

// GetSignal retrieves current solar generation
func (s *SolarSource) GetSignal(ctx context.Context) (Signal, error) {
	value := 0.0
	if s.getFunc != nil {
		val, err := s.getFunc(ctx)
		if err != nil {
			return Signal{}, err
		}
		value = val
	} else {
		value = 3500.0
	}

	return Signal{
		Source:    "solar",
		Value:     value,
		Unit:      "W",
		Timestamp: time.Now(),
	}, nil
}

// BatterySource is a stub implementation
type BatterySource struct {
	getFunc func(ctx context.Context) (percent float64, available float64, err error)
}

// NewBatterySource creates a new battery signal source
func NewBatterySource(getFunc func(ctx context.Context) (percent float64, available float64, err error)) *BatterySource {
	return &BatterySource{getFunc: getFunc}
}

// Name returns the source identifier
func (b *BatterySource) Name() string { return "battery" }

// GetSignal retrieves current battery status
func (b *BatterySource) GetSignal(ctx context.Context) (Signal, error) {
	percent := 75.0
	available := 7.5

	if b.getFunc != nil {
		p, a, err := b.getFunc(ctx)
		if err != nil {
			return Signal{}, err
		}
		percent = p
		available = a
	}

	return Signal{
		Source:    "battery",
		Value:     percent,
		Unit:      "%",
		Timestamp: time.Now(),
		Metadata: map[string]string{
			"available_mwh": fmt.Sprintf("%.2f", available),
		},
	}, nil
}

// PriceSource is a stub implementation
type PriceSource struct {
	getFunc func(ctx context.Context) (float64, error)
}

// NewPriceSource creates a new price signal source
func NewPriceSource(getFunc func(ctx context.Context) (float64, error)) *PriceSource {
	return &PriceSource{getFunc: getFunc}
}

// Name returns the source identifier
func (p *PriceSource) Name() string { return "price" }

// GetSignal retrieves current electricity price
func (p *PriceSource) GetSignal(ctx context.Context) (Signal, error) {
	value := 0.25

	if p.getFunc != nil {
		val, err := p.getFunc(ctx)
		if err != nil {
			return Signal{}, err
		}
		value = val
	}

	return Signal{
		Source:    "price",
		Value:     value,
		Unit:      "€/kWh",
		Timestamp: time.Now(),
	}, nil
}

// ClusterPowerSource implements SignalSource for cluster power metrics from Kepler
type ClusterPowerSource struct {
	getFunc func(ctx context.Context) (float64, error)
}

// NewClusterPowerSource creates a new cluster power signal source
func NewClusterPowerSource(getFunc func(ctx context.Context) (float64, error)) *ClusterPowerSource {
	return &ClusterPowerSource{getFunc: getFunc}
}

// Name returns the source identifier
func (c *ClusterPowerSource) Name() string { return "cluster_power" }

// GetSignal retrieves current cluster power draw
func (c *ClusterPowerSource) GetSignal(ctx context.Context) (Signal, error) {
	if c.getFunc == nil {
		return Signal{}, fmt.Errorf("no fetcher available")
	}

	val, err := c.getFunc(ctx)
	if err != nil {
		return Signal{}, err
	}

	return Signal{
		Source:    "cluster_power",
		Value:     val,
		Unit:      "W",
		Timestamp: time.Now(),
	}, nil
}

// GlobalTelemetry is the singleton instance
var GlobalTelemetry *Telemetry

// InitGlobalTelemetry initializes the global telemetry instance
func InitGlobalTelemetry() error {
	if GlobalTelemetry != nil {
		return nil
	}

	enabled := viper.GetBool("ENERGY_TELEMETRY_ENABLED")
	if !enabled {
		logging.Logger.Debug("energy telemetry disabled")
		return nil
	}

	interval := viper.GetDuration("ENERGY_TELEMETRY_INTERVAL")
	if interval == 0 {
		interval = 5 * time.Second
	}

	GlobalTelemetry = NewTelemetry(interval)

	cacheDur := viper.GetDuration("ENERGY_TELEMETRY_CACHE")
	if cacheDur == 0 {
		cacheDur = interval
	}

	cfg := metricsFetcherConfig{
		Endpoint:         strings.TrimSpace(viper.GetString("ENERGY_ENDPOINT")),
		PriceURL:         strings.TrimSpace(viper.GetString("ENG_TARIFF_URL")),
		KeplerURL:        strings.TrimSpace(viper.GetString("ENERGY_KEPLER_URL")),
		AuthToken:        strings.TrimSpace(viper.GetString("ENERGY_ENDPOINT_TOKEN")),
		BasicUser:        strings.TrimSpace(viper.GetString("ENERGY_ENDPOINT_USERNAME")),
		BasicPass:        viper.GetString("ENERGY_ENDPOINT_PASSWORD"),
		SolarKeys:        splitKeys(viper.GetString("ENERGY_SOLAR_KEY")),
		BatteryKeys:      splitKeys(viper.GetString("ENERGY_BATTERY_PERCENT_KEY")),
		BatteryAvailKeys: splitKeys(viper.GetString("ENERGY_BATTERY_AVAILABLE_KEY")),
		PriceKeys:        splitKeys(viper.GetString("ENERGY_PRICE_KEY")),
		ClientTimeout:    viper.GetDuration("ENERGY_TELEMETRY_HTTP_TIMEOUT"),
		CacheDuration:    cacheDur,
	}

	fetcher, err := newMetricsFetcher(cfg)
	if err != nil {
		logging.Logger.Sugar().Warnw("energy telemetry running in stub mode", "reason", err)
		GlobalTelemetry.RegisterSource(NewSolarSource(nil))
		GlobalTelemetry.RegisterSource(NewBatterySource(nil))
		GlobalTelemetry.RegisterSource(NewPriceSource(nil))
		GlobalTelemetry.RegisterSource(NewClusterPowerSource(nil))
	} else {
		fetcher.withUpdateHook(func(status EnergyStatus) {
			GlobalTelemetry.UpdateStatus(status)
		})
		GlobalTelemetry.RegisterSource(NewSolarSource(fetcher.Solar))
		GlobalTelemetry.RegisterSource(NewBatterySource(fetcher.Battery))
		GlobalTelemetry.RegisterSource(NewPriceSource(fetcher.Price))
		GlobalTelemetry.RegisterSource(NewClusterPowerSource(fetcher.ClusterPower))
	}

	if err := GlobalTelemetry.Start(); err != nil {
		return fmt.Errorf("failed to start energy telemetry: %w", err)
	}

	return nil
}

func splitKeys(val string) []string {
	if val == "" {
		return nil
	}
	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
