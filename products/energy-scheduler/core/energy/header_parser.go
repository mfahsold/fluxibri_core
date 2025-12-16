
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"encoding/json"
	"strconv"

	"github.com/valyala/fasthttp"
)

// HTTPHeaderParser parses energy signals from HTTP headers
type HTTPHeaderParser struct{}

// ParseEnergyHeadersFromRequest extracts energy signals from HTTP request headers
// Supports headers: X-Energy-Solar, X-Energy-Battery, X-Energy-Price, X-Energy-Hardware
func (p *HTTPHeaderParser) ParseEnergyHeadersFromRequest(ctx *fasthttp.RequestCtx) EnergyStatus {
	status := EnergyStatus{
		HardwareStatus: make(map[string]string),
	}

	// Parse X-Energy-Solar header
	if solarStr := string(ctx.Request.Header.Peek("X-Energy-Solar")); solarStr != "" {
		var solarData map[string]interface{}
		if err := json.Unmarshal([]byte(solarStr), &solarData); err == nil {
			if gen, ok := solarData["generation_w"].(float64); ok {
				status.SolarGeneration = gen
			}
		}
	}

	// Parse X-Energy-Battery header
	if batteryStr := string(ctx.Request.Header.Peek("X-Energy-Battery")); batteryStr != "" {
		var batteryData map[string]interface{}
		if err := json.Unmarshal([]byte(batteryStr), &batteryData); err == nil {
			if percent, ok := batteryData["percent"].(float64); ok {
				status.BatteryPercent = percent
			}
			if available, ok := batteryData["available_mwh"].(float64); ok {
				status.BatteryAvailable = available
			}
		}
	}

	// Parse X-Energy-Price header
	if priceStr := string(ctx.Request.Header.Peek("X-Energy-Price")); priceStr != "" {
		var priceData map[string]interface{}
		if err := json.Unmarshal([]byte(priceStr), &priceData); err == nil {
			if price, ok := priceData["eur_kwh"].(float64); ok {
				status.ElectricityPrice = price
			}
		}
	}

	// Parse X-Energy-Hardware header
	if hwStr := string(ctx.Request.Header.Peek("X-Energy-Hardware")); hwStr != "" {
		var hwData map[string]interface{}
		if err := json.Unmarshal([]byte(hwStr), &hwData); err == nil {
			for key, val := range hwData {
				if str, ok := val.(string); ok {
					status.HardwareStatus[key] = str
				}
			}
		}
	}

	// Parse X-Energy-Budget-Mode header
	if budgetMode := string(ctx.Request.Header.Peek("X-Energy-Budget-Mode")); budgetMode != "" {
		status.CurrentMode = budgetMode
	}

	// Parse X-Energy-Tier header
	if tier := string(ctx.Request.Header.Peek("X-Energy-Tier")); tier != "" {
		status.CurrentTier = tier
	}

	// Parse X-Energy-Budget header
	if budgetStr := string(ctx.Request.Header.Peek("X-Energy-Budget")); budgetStr != "" {
		if budget, err := strconv.ParseFloat(budgetStr, 64); err == nil {
			status.EnergyBudget = budget
		}
	}

	return status
}

// ParseSolarSignalFromHeader parses solar-specific data
func (p *HTTPHeaderParser) ParseSolarSignalFromHeader(ctx *fasthttp.RequestCtx) map[string]interface{} {
	result := make(map[string]interface{})

	if solarStr := string(ctx.Request.Header.Peek("X-Energy-Solar")); solarStr != "" {
		json.Unmarshal([]byte(solarStr), &result)
	}

	return result
}

// ParseBatterySignalFromHeader parses battery-specific data
func (p *HTTPHeaderParser) ParseBatterySignalFromHeader(ctx *fasthttp.RequestCtx) map[string]interface{} {
	result := make(map[string]interface{})

	if batteryStr := string(ctx.Request.Header.Peek("X-Energy-Battery")); batteryStr != "" {
		json.Unmarshal([]byte(batteryStr), &result)
	}

	return result
}

// ParsePriceSignalFromHeader parses price-specific data
func (p *HTTPHeaderParser) ParsePriceSignalFromHeader(ctx *fasthttp.RequestCtx) map[string]interface{} {
	result := make(map[string]interface{})

	if priceStr := string(ctx.Request.Header.Peek("X-Energy-Price")); priceStr != "" {
		json.Unmarshal([]byte(priceStr), &result)
	}

	return result
}

// GlobalHeaderParser is the singleton parser
var GlobalHeaderParser = &HTTPHeaderParser{}
