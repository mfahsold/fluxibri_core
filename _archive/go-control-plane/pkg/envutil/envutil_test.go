// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package envutil

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestGet(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Environment Variable Set")
	t.Setenv("FOO", "bar")
	result := Get("FOO", "")
	testutil.AssertEqual(t, result, "bar", "should return set environment variable value")
	logger.SectionEnd("Test Environment Variable Set")

	logger.SectionStart("Test Default Value")
	result = Get("MISSING", "def")
	testutil.AssertEqual(t, result, "def", "should return default when env var not set")
	logger.Success("Environment variable retrieval working correctly")
	logger.SectionEnd("Test Default Value")
}

func TestInt(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Valid Integer")
	t.Setenv("NUM", "42")
	result := Int("NUM", 1)
	testutil.AssertEqual(t, result, 42, "should parse valid integer from env var")
	logger.SectionEnd("Test Valid Integer")

	logger.SectionStart("Test Default for Missing Variable")
	result = Int("MISSING_INT", 7)
	testutil.AssertEqual(t, result, 7, "should return default when env var not set")
	logger.SectionEnd("Test Default for Missing Variable")

	logger.SectionStart("Test Default for Invalid Integer")
	t.Setenv("BAD_INT", "oops")
	result = Int("BAD_INT", 5)
	testutil.AssertEqual(t, result, 5, "should return default for invalid integer")
	logger.Success("Integer environment variable parsing working correctly")
	logger.SectionEnd("Test Default for Invalid Integer")
}
