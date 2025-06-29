//go:build !go1.25

package flightrecorder

import "io"

// Start is a no-op on Go versions prior to 1.25.
// FlightRecorder requires Go 1.25.
func Start() {}

// Dump writes a trace snapshot if the flight recorder was started.
func Dump(w io.Writer) {}
