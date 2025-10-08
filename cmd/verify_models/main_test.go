// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestCachedHash(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	dir := t.TempDir()
	path := filepath.Join(dir, "m.gguf")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		testutil.AssertNoError(t, err, "write")
	}
	sum1, err := cachedHash(path)
	if err != nil {
		testutil.AssertNoError(t, err, "first")
	}
	info1, err := os.Stat(path + ".sha256")
	if err != nil {
		testutil.AssertNoError(t, err, "stat")
	}
	sum2, err := cachedHash(path)
	if err != nil {
		testutil.AssertNoError(t, err, "second")
	}
	info2, err := os.Stat(path + ".sha256")
	if err != nil {
		testutil.AssertNoError(t, err, "stat2")
	}
	testutil.AssertEqual(t, sum1, sum2, "sum mismatch")
	testutil.AssertEqual(t, info1.ModTime(), info2.ModTime(), "hash recomputed")
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("bye"), 0o644); err != nil {
		testutil.AssertNoError(t, err, "write2")
	}
	sum3, err := cachedHash(path)
	if err != nil {
		testutil.AssertNoError(t, err, "third")
	}
	testutil.AssertTrue(t, sum3 != sum2, "hash not updated")
}
