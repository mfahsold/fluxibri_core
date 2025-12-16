
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"context"
	"testing"
	"time"
)

func TestTelemetrySourceRegistration(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)

	tests := []struct {
		name      string
		source    SignalSource
		shouldErr bool
	}{
		{
			name:      "register solar source",
			source:    NewSolarSource(nil),
			shouldErr: false,
		},
		{
			name:      "register battery source",
			source:    NewBatterySource(nil),
			shouldErr: false,
		},
		{
			name:      "register nil source",
			source:    nil,
			shouldErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tel.RegisterSource(tt.source)
			if (err != nil) != tt.shouldErr {
				t.Errorf("expected err=%v, got %v", tt.shouldErr, err)
			}

			if !tt.shouldErr && tt.source != nil {
				// Try to register duplicate
				err := tel.RegisterSource(tt.source)
				if err == nil {
					t.Error("expected duplicate registration to fail")
				}
			}
		})
	}
}

func TestSolarSignalGeneration(t *testing.T) {
	source := NewSolarSource(nil)

	sig, err := source.GetSignal(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sig.Source != "solar" {
		t.Errorf("expected source=solar, got %s", sig.Source)
	}
	if sig.Unit != "W" {
		t.Errorf("expected unit=W, got %s", sig.Unit)
	}
	if sig.Value == 0 {
		t.Error("expected non-zero value")
	}
}

func TestBatterySignalGeneration(t *testing.T) {
	source := NewBatterySource(nil)

	sig, err := source.GetSignal(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sig.Source != "battery" {
		t.Errorf("expected source=battery, got %s", sig.Source)
	}
	if sig.Unit != "%" {
		t.Errorf("expected unit=%%, got %s", sig.Unit)
	}
	if sig.Value < 0 || sig.Value > 100 {
		t.Errorf("expected battery percent 0-100, got %f", sig.Value)
	}

	if mwh, ok := sig.Metadata["available_mwh"]; !ok {
		t.Error("expected available_mwh in metadata")
	} else if mwh == "" {
		t.Error("expected non-empty available_mwh")
	}
}

func TestPriceSignalGeneration(t *testing.T) {
	source := NewPriceSource(nil)

	sig, err := source.GetSignal(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sig.Source != "price" {
		t.Errorf("expected source=price, got %s", sig.Source)
	}
	if sig.Unit != "€/kWh" {
		t.Errorf("expected unit=€/kWh, got %s", sig.Unit)
	}
}

func TestCustomSignalFunction(t *testing.T) {
	customSolarFunc := func(ctx context.Context) (float64, error) {
		return 5000.0, nil
	}

	source := NewSolarSource(customSolarFunc)
	sig, err := source.GetSignal(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sig.Value != 5000.0 {
		t.Errorf("expected value=5000, got %f", sig.Value)
	}
}

func TestSubscribeAndUnsubscribe(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)
	tel.RegisterSource(NewSolarSource(nil))

	// Subscribe
	ch, err := tel.Subscribe("solar")
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}

	// Unsubscribe
	err = tel.Unsubscribe("solar", ch)
	if err != nil {
		t.Fatalf("unsubscribe failed: %v", err)
	}

	// Subscribe to non-existent source should fail
	_, err = tel.Subscribe("nonexistent")
	if err == nil {
		t.Error("subscribe to nonexistent source should fail")
	}
}

func TestEnergyStatus(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)

	status := EnergyStatus{
		SolarGeneration:  3500.0,
		BatteryPercent:   75.0,
		BatteryAvailable: 7.5,
		ElectricityPrice: 0.25,
		CurrentTier:      "small",
		CurrentMode:      "balanced",
		EnergyBudget:     2500.0,
	}

	tel.UpdateStatus(status)
	retrieved := tel.GetLatestStatus()

	if retrieved.SolarGeneration != status.SolarGeneration {
		t.Error("solar generation mismatch")
	}
	if retrieved.BatteryPercent != status.BatteryPercent {
		t.Error("battery percent mismatch")
	}
	if retrieved.CurrentTier != status.CurrentTier {
		t.Error("current tier mismatch")
	}
	if retrieved.Timestamp.IsZero() {
		t.Error("timestamp should be set")
	}
}

func TestTelemetryPolling(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)
	tel.RegisterSource(NewSolarSource(nil))

	ch, _ := tel.Subscribe("solar")
	defer tel.Unsubscribe("solar", ch)

	err := tel.Start()
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer tel.Stop()

	// Wait for first signal
	select {
	case sig := <-ch:
		if sig.Source != "solar" {
			t.Errorf("unexpected source: %s", sig.Source)
		}
	case <-time.After(1 * time.Second):
		t.Error("timeout waiting for signal")
	}
}

func TestSSEHandler(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)
	tel.RegisterSource(NewSolarSource(nil))
	tel.RegisterSource(NewBatterySource(nil))
	tel.RegisterSource(NewPriceSource(nil))

	handler := NewSSEHandler(tel)
	if handler == nil {
		t.Error("handler creation failed")
	}

	status := EnergyStatus{
		SolarGeneration: 3500.0,
		BatteryPercent:  75.0,
		CurrentTier:     "small",
	}
	tel.UpdateStatus(status)

	retrieved := tel.GetLatestStatus()
	if retrieved.SolarGeneration != 3500.0 {
		t.Error("status not properly updated")
	}
}

func TestTelemetryStop(t *testing.T) {
	tel := NewTelemetry(100 * time.Millisecond)
	tel.RegisterSource(NewSolarSource(nil))

	err := tel.Start()
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}

	// Give it time to poll once
	time.Sleep(150 * time.Millisecond)

	err = tel.Stop()
	if err != nil {
		t.Fatalf("stop failed: %v", err)
	}

	// Verify polling stopped
	time.Sleep(300 * time.Millisecond)
	// No assertion here - just checking no panic occurs
}
