
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"encoding/json"
	"testing"

	"github.com/valyala/fasthttp"
)

func TestParseEnergyHeadersFromRequest(t *testing.T) {
	tests := []struct {
		name            string
		setHeaderFunc   func(*fasthttp.Request)
		expectedSolar   float64
		expectedBattery float64
		expectedPrice   float64
	}{
		{
			name: "with solar header",
			setHeaderFunc: func(req *fasthttp.Request) {
				solarData := map[string]interface{}{"generation_w": 3500.0}
				body, _ := json.Marshal(solarData)
				req.Header.Set("X-Energy-Solar", string(body))
			},
			expectedSolar: 3500.0,
		},
		{
			name: "with battery header",
			setHeaderFunc: func(req *fasthttp.Request) {
				batteryData := map[string]interface{}{
					"percent":       75.0,
					"available_mwh": 7.5,
				}
				body, _ := json.Marshal(batteryData)
				req.Header.Set("X-Energy-Battery", string(body))
			},
			expectedBattery: 75.0,
		},
		{
			name: "with price header",
			setHeaderFunc: func(req *fasthttp.Request) {
				priceData := map[string]interface{}{"eur_kwh": 0.25}
				body, _ := json.Marshal(priceData)
				req.Header.Set("X-Energy-Price", string(body))
			},
			expectedPrice: 0.25,
		},
		{
			name: "with all headers",
			setHeaderFunc: func(req *fasthttp.Request) {
				solarData := map[string]interface{}{"generation_w": 3500.0}
				body, _ := json.Marshal(solarData)
				req.Header.Set("X-Energy-Solar", string(body))

				batteryData := map[string]interface{}{"percent": 75.0}
				body, _ = json.Marshal(batteryData)
				req.Header.Set("X-Energy-Battery", string(body))

				priceData := map[string]interface{}{"eur_kwh": 0.25}
				body, _ = json.Marshal(priceData)
				req.Header.Set("X-Energy-Price", string(body))
			},
			expectedSolar:   3500.0,
			expectedBattery: 75.0,
			expectedPrice:   0.25,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{
				Request: fasthttp.Request{},
			}
			tt.setHeaderFunc(&ctx.Request)

			parser := GlobalHeaderParser
			status := parser.ParseEnergyHeadersFromRequest(ctx)

			if tt.expectedSolar > 0 && status.SolarGeneration != tt.expectedSolar {
				t.Errorf("solar mismatch: expected %f, got %f", tt.expectedSolar, status.SolarGeneration)
			}
			if tt.expectedBattery > 0 && status.BatteryPercent != tt.expectedBattery {
				t.Errorf("battery mismatch: expected %f, got %f", tt.expectedBattery, status.BatteryPercent)
			}
			if tt.expectedPrice > 0 && status.ElectricityPrice != tt.expectedPrice {
				t.Errorf("price mismatch: expected %f, got %f", tt.expectedPrice, status.ElectricityPrice)
			}
		})
	}
}

func TestParseSolarSignalFromHeader(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}

	solarData := map[string]interface{}{
		"generation_w": 3500.0,
		"forecast":     4200.0,
	}
	body, _ := json.Marshal(solarData)
	ctx.Request.Header.Set("X-Energy-Solar", string(body))

	parser := GlobalHeaderParser
	result := parser.ParseSolarSignalFromHeader(ctx)

	if val, ok := result["generation_w"].(float64); !ok || val != 3500.0 {
		t.Error("solar generation_w not parsed correctly")
	}
	if val, ok := result["forecast"].(float64); !ok || val != 4200.0 {
		t.Error("solar forecast not parsed correctly")
	}
}

func TestParseBatterySignalFromHeader(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}

	batteryData := map[string]interface{}{
		"percent":       75.0,
		"available_mwh": 7.5,
	}
	body, _ := json.Marshal(batteryData)
	ctx.Request.Header.Set("X-Energy-Battery", string(body))

	parser := GlobalHeaderParser
	result := parser.ParseBatterySignalFromHeader(ctx)

	if val, ok := result["percent"].(float64); !ok || val != 75.0 {
		t.Error("battery percent not parsed correctly")
	}
}

func TestParsePriceSignalFromHeader(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}

	priceData := map[string]interface{}{
		"eur_kwh":    0.25,
		"percentile": 0.5,
	}
	body, _ := json.Marshal(priceData)
	ctx.Request.Header.Set("X-Energy-Price", string(body))

	parser := GlobalHeaderParser
	result := parser.ParsePriceSignalFromHeader(ctx)

	if val, ok := result["eur_kwh"].(float64); !ok || val != 0.25 {
		t.Error("price eur_kwh not parsed correctly")
	}
}

func TestParseBudgetModeHeader(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}
	ctx.Request.Header.Set("X-Energy-Budget-Mode", "strict")
	ctx.Request.Header.Set("X-Energy-Tier", "micro")

	parser := GlobalHeaderParser
	status := parser.ParseEnergyHeadersFromRequest(ctx)

	if status.CurrentMode != "strict" {
		t.Errorf("expected mode=strict, got %s", status.CurrentMode)
	}
	if status.CurrentTier != "micro" {
		t.Errorf("expected tier=micro, got %s", status.CurrentTier)
	}
}

func TestInvalidJSONInHeaders(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}
	ctx.Request.Header.Set("X-Energy-Solar", "invalid json {]")

	parser := GlobalHeaderParser
	status := parser.ParseEnergyHeadersFromRequest(ctx)

	if status.SolarGeneration != 0 {
		t.Error("invalid JSON should be ignored")
	}
}

func TestEmptyHeaders(t *testing.T) {
	ctx := &fasthttp.RequestCtx{
		Request: fasthttp.Request{},
	}

	parser := GlobalHeaderParser
	status := parser.ParseEnergyHeadersFromRequest(ctx)

	if status.SolarGeneration != 0 || status.BatteryPercent != 0 {
		t.Error("empty headers should result in zero values")
	}
}
