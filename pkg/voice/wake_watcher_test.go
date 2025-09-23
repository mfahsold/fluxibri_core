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
)

func TestWakeWatcherFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wake.flag")
	t.Setenv(wakeFileEnv, path)

	watcherIface, err := NewWakeWatcherFromEnv()
	if err != nil {
		t.Fatalf("NewWakeWatcherFromEnv: %v", err)
	}
	if watcherIface == nil {
		t.Fatalf("expected watcher instance")
	}
	watcher, ok := watcherIface.(*wakeFileWatcher)
	if !ok {
		t.Fatalf("unexpected watcher type %T", watcherIface)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- watcher.Run(ctx)
	}()

	// give the watcher a moment to subscribe before writing
	time.Sleep(20 * time.Millisecond)
	// trigger the watcher by writing to the file
	if err := os.WriteFile(path, []byte("wake"), 0o644); err != nil {
		t.Fatalf("write wake file: %v", err)
	}

	select {
	case ts := <-watcher.Events():
		if watcher.LastWake().IsZero() {
			t.Fatalf("expected last wake to be set")
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat wake file: %v", err)
		}
		delta := ts.Sub(info.ModTime())
		if delta < 0 {
			delta = -delta
		}
		if delta > 25*time.Millisecond {
			t.Fatalf("expected timestamp close to modtime (delta=%s)", delta)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timeout waiting for wake event")
	}

	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}
