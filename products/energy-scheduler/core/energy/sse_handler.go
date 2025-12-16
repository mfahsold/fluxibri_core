
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/valyala/fasthttp"
)

// SSEHandler handles Server-Sent Events streaming
type SSEHandler struct {
	Telemetry     *Telemetry
	FlushInterval time.Duration
}

// NewSSEHandler creates handler for energy telemetry
func NewSSEHandler(tel *Telemetry) *SSEHandler {
	if tel == nil {
		tel = GlobalTelemetry
	}
	return &SSEHandler{
		Telemetry:     tel,
		FlushInterval: 2 * time.Second,
	}
}

// HandleEnergyStream handles GET /api/v1/energy/stream SSE requests
func (h *SSEHandler) HandleEnergyStream(ctx *fasthttp.RequestCtx) {
	if h.Telemetry == nil {
		ctx.Error("energy telemetry not initialized", fasthttp.StatusServiceUnavailable)
		return
	}

	// Set SSE headers
	ctx.Response.Header.Set("Content-Type", "text/event-stream; charset=utf-8")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.Response.Header.Set("Access-Control-Allow-Origin", "*")
	ctx.Response.Header.Set("X-Accel-Buffering", "no")
	ctx.Response.SetStatusCode(fasthttp.StatusOK)

	// Subscribe to all energy sources
	solar, _ := h.Telemetry.Subscribe("solar")
	battery, _ := h.Telemetry.Subscribe("battery")
	price, _ := h.Telemetry.Subscribe("price")

	defer func() {
		if solar != nil {
			h.Telemetry.Unsubscribe("solar", solar)
		}
		if battery != nil {
			h.Telemetry.Unsubscribe("battery", battery)
		}
		if price != nil {
			h.Telemetry.Unsubscribe("price", price)
		}
	}()

	// Send initial status
	status := h.Telemetry.GetLatestStatus()
	body, _ := json.Marshal(status)
	event := fmt.Sprintf("event: status\ndata: %s\n\n", string(body))
	ctx.Response.BodyWriter().Write([]byte(event))

	// Streaming loop
	ticker := time.NewTicker(h.FlushInterval)
	defer ticker.Stop()

	for {
		select {
		case sig, ok := <-solar:
			if !ok {
				return
			}
			h.sendSignalEvent(ctx, sig)

		case sig, ok := <-battery:
			if !ok {
				return
			}
			h.sendSignalEvent(ctx, sig)

		case sig, ok := <-price:
			if !ok {
				return
			}
			h.sendSignalEvent(ctx, sig)

		case <-ticker.C:
			status := h.Telemetry.GetLatestStatus()
			h.sendStatus(ctx, status)
		}
	}
}

// HandleEnergyStatus handles GET /api/v1/energy/status
func (h *SSEHandler) HandleEnergyStatus(ctx *fasthttp.RequestCtx) {
	if h.Telemetry == nil {
		ctx.Error("energy telemetry not initialized", fasthttp.StatusServiceUnavailable)
		return
	}

	status := h.Telemetry.GetLatestStatus()
	body, _ := json.Marshal(status)
	ctx.Response.Header.SetContentType("application/json")
	ctx.Response.SetBodyRaw(body)
}

func (h *SSEHandler) sendStatus(ctx *fasthttp.RequestCtx, status EnergyStatus) {
	body, _ := json.Marshal(status)
	event := fmt.Sprintf("event: status\ndata: %s\n\n", string(body))
	ctx.Response.BodyWriter().Write([]byte(event))
}

func (h *SSEHandler) sendSignalEvent(ctx *fasthttp.RequestCtx, signal Signal) {
	body, _ := json.Marshal(signal)
	event := fmt.Sprintf("event: signal\ndata: %s\n\n", string(body))
	ctx.Response.BodyWriter().Write([]byte(event))
}
