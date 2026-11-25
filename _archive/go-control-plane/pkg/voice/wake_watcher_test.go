// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestWakeWatcherFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Environment")
	dir := t.TempDir()
	path := filepath.Join(dir, "wake.flag")
	t.Setenv(wakeFileEnv, path)
	logger.Metric("temp_dir", dir, "path")
	logger.Metric("wake_file", path, "path")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Initialize Wake Watcher")
	watcherIface, err := NewWakeWatcherFromEnv()
	testutil.AssertNoError(t, err, "create wake watcher from env")
	testutil.AssertNotNil(t, watcherIface, "watcher instance should not be nil")

	watcher, ok := watcherIface.(*wakeFileWatcher)
	testutil.AssertTrue(t, ok, "watcher should be wakeFileWatcher type")
	logger.Success("Wake watcher initialized successfully")
	logger.SectionEnd("Initialize Wake Watcher")

	logger.SectionStart("Start Watcher Goroutine")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- watcher.Run(ctx)
	}()
	logger.Metric("goroutine_started", true, "bool")
	logger.SectionEnd("Start Watcher Goroutine")

	logger.SectionStart("Trigger Wake Event")
	// give the watcher a moment to subscribe before writing
	time.Sleep(20 * time.Millisecond)
	logger.Metric("subscription_delay", 20, "ms")

	// trigger the watcher by writing to the file
	if err := os.WriteFile(path, []byte("wake"), 0o644); err != nil {
		testutil.AssertNoError(t, err, "write wake file")
	}
	logger.Success("Wake file written successfully")
	logger.SectionEnd("Trigger Wake Event")

	logger.SectionStart("Wait for Wake Event")
	select {
	case ts := <-watcher.Events():
		testutil.AssertFalse(t, watcher.LastWake().IsZero(), "last wake should be set")

		info, err := os.Stat(path)
		testutil.AssertNoError(t, err, "stat wake file")

		delta := ts.Sub(info.ModTime())
		if delta < 0 {
			delta = -delta
		}
		testutil.AssertTrue(t, delta <= 25*time.Millisecond, "timestamp should be close to modtime")
		logger.Metric("timestamp_delta", delta, "duration")
		logger.Success("Wake event received and validated")
	case <-time.After(500 * time.Millisecond):
		testutil.AssertTrue(t, false, "should receive wake event within timeout")
	}
	logger.SectionEnd("Wait for Wake Event")

	logger.SectionStart("Shutdown Watcher")
	cancel()
	err = <-done
	testutil.AssertEqual(t, context.Canceled, err, "expected context cancellation")
	logger.Success("Watcher shutdown cleanly")
	logger.SectionEnd("Shutdown Watcher")
}
