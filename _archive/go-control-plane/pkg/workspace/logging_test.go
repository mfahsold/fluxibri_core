// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workspace

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSlugify(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Test Slugify Basic")
	got := Slugify("Hello World!! 2025")
	testutil.AssertEqual(t, "hello_world_2025", got, "slugify result")
	logger.Success("Basic slugification works")
	logger.SectionEnd("Test Slugify Basic")

	logger.SectionStart("Test Slugify Empty")
	testutil.AssertEqual(t, "op", Slugify(""), "empty slug fallback")
	logger.Success("Empty string fallback works")
	logger.SectionEnd("Test Slugify Empty")
}

func TestOperationLogLifecycle(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Environment")
	t.Setenv("FLUXIBRI_LOG_DIR", t.TempDir())
	ts := time.Now()
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Open Operation Log")
	f, path, err := OpenOperationLog("cli", "Test Log", ts)
	testutil.AssertNoError(t, err, "open operation log")
	defer func() { _ = f.Close() }()
	testutil.AssertTrue(t, strings.Contains(path, "cli_test_log_") || strings.Contains(strings.ToLower(path), "test_log"), "path should contain expected components")
	logger.Metric("log_path", path, "path")
	logger.Success("Operation log opened successfully")
	logger.SectionEnd("Open Operation Log")

	logger.SectionStart("Create Operation Logger")
	l, err := NewOperationLoggerWithTime("cli", "Test Log", ts)
	if err != nil {
		// acceptable: still must return a logger
		testutil.AssertNotNil(t, l, "logger should be returned even on error")
	}
	defer func() { _ = l.Close() }()
	testutil.AssertTrue(t, l.Path() != "", "logger path should not be empty")
	testutil.AssertFalse(t, l.StartedAt().IsZero(), "started timestamp should not be zero")
	logger.Success("Operation logger created successfully")
	logger.SectionEnd("Create Operation Logger")

	logger.SectionStart("Test Mirrored Writes")
	// Verify mirrored writes
	var buf bytes.Buffer
	l.stdout = io.MultiWriter(&buf)
	l.Printf("ok %d", 1)
	testutil.AssertTrue(t, strings.Contains(buf.String(), "ok 1"), "Printf output should be mirrored")
	logger.Success("Mirrored writes working correctly")
	logger.SectionEnd("Test Mirrored Writes")
}
