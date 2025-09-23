// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package flightrecorder

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func supportsFlightRecorder() bool {
	v := runtime.Version()
	if !strings.HasPrefix(v, "go1.") {
		return false
	}
	v = strings.TrimPrefix(v, "go1.")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) == 0 {
		return false
	}
	minor, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	return minor >= 25
}

func TestDump(t *testing.T) {
	t.Setenv("ENABLE_FLIGHT_RECORDER", "1")
	Start()

	// Trigger some activity
	for i := 0; i < 1000; i++ {
		_ = i * i
	}

	var buf bytes.Buffer
	Dump(&buf)

	if buf.Len() == 0 {
		if !supportsFlightRecorder() {
			t.Skipf("Go %s lacks FlightRecorder", runtime.Version())
		}
		t.Fatalf("expected trace data on Go 1.25+")
	}
}
