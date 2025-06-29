//go:build go1.25

package flightrecorder

import (
	"io"
	"log"
	"os"
	"time"

	"runtime/trace"
)

var recorder *trace.FlightRecorder

// Start enables the runtime FlightRecorder when ENABLE_FLIGHT_RECORDER is set.
func Start() {
	if os.Getenv("ENABLE_FLIGHT_RECORDER") == "" {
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
		if err := recorder.WriteTo(w); err != nil {
			log.Printf("flight recorder: %v", err)
		}
	}
}
