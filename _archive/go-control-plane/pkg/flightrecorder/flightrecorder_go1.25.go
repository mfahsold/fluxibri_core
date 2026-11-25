// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build go1.25

package flightrecorder

import (
	"io"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"

	"runtime/trace"
)

var recorder *trace.FlightRecorder

// Start enables the runtime FlightRecorder when ENABLE_FLIGHT_RECORDER is set.
func Start() {
	if cfgpkg.GetEnvDirect("ENABLE_FLIGHT_RECORDER") == "" {
		return
	}
	recorder = trace.NewFlightRecorder(trace.FlightRecorderConfig{
		MinAge:   1 * time.Second,
		MaxBytes: 4 << 20,
	})
	if !recorder.Enabled() {
		recorder.Start()
	}
}

// Dump writes the flight recorder buffer to w when enabled.
func Dump(w io.Writer) {
	if recorder != nil && recorder.Enabled() {
		if _, err := recorder.WriteTo(w); err != nil {
			logging.Logger.Sugar().Errorf("flight recorder: %v", err)
		}
	}
}
