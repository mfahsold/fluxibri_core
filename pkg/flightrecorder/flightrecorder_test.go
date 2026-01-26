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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Check Go Version Support")
	supported := supportsFlightRecorder()
	logger.Metric("go_version_supported", supported, "bool")
	logger.SectionEnd("Check Go Version Support")

	logger.SectionStart("Setup Flight Recorder")
	t.Setenv("ENABLE_FLIGHT_RECORDER", "1")
	Start()
	logger.SectionEnd("Setup Flight Recorder")

	logger.SectionStart("Generate Some Activity")
	// Trigger some activity
	for i := 0; i < 1000; i++ {
		_ = i * i
	}
	logger.Metric("activity_iterations", 1000, "count")
	logger.SectionEnd("Generate Some Activity")

	logger.SectionStart("Dump Flight Recorder Data")
	var buf bytes.Buffer
	Dump(&buf)
	dataLen := buf.Len()
	logger.Metric("dump_data_bytes", dataLen, "bytes")
	logger.SectionEnd("Dump Flight Recorder Data")

	logger.SectionStart("Validate Dump Results")
	if !supported {
		t.Skipf("Go %s lacks FlightRecorder", runtime.Version())
	}
	testutil.AssertTrue(t, dataLen > 0, "expected trace data on Go 1.25+")
	logger.Success("Flight recorder dump contains data")
	logger.SectionEnd("Validate Dump Results")
}
