// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestExporterReadsFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test data")
	data := `{"cpu":1,"mem":2,"swap":3,"net_up":4,"net_down":5,"temp":"6","battery":"7"}`
	f, err := os.CreateTemp(t.TempDir(), "metrics.json")
	testutil.AssertNoError(t, err, "create temp file")
	if _, err := f.WriteString(data); err != nil {
		testutil.AssertNoError(t, err, "write test data")
	}
	f.Close()
	logger.Metric("test_data_size", len(data), "bytes")
	logger.SectionEnd("Setup test data")

	logger.SectionStart("Start exporter server")
	addr, err := run("0", f.Name())
	testutil.AssertNoError(t, err, "start exporter server")
	logger.Success("Exporter server started")
	logger.SectionEnd("Start exporter server")

	logger.SectionStart("Fetch metrics")
	resp, err := http.Get("http://" + addr + "/metrics")
	testutil.AssertNoError(t, err, "fetch metrics endpoint")
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	out := string(b)
	logger.Metric("response_size", len(out), "bytes")
	logger.SectionEnd("Fetch metrics")

	logger.SectionStart("Validate metrics output")
	testutil.AssertTrue(t, strings.Contains(out, "fluxi_cpu_percent 1"), "cpu metric present")
	testutil.AssertTrue(t, strings.Contains(out, "fluxi_temp_celsius 6"), "temperature metric present")
	logger.Success("All metrics validated successfully")
	logger.SectionEnd("Validate metrics output")
}
