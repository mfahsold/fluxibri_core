// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newTestLogHub resets the global hub and roots logs inside a temp directory.
func newTestLogHub(t *testing.T) *logHub {
	t.Helper()
	tmp := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	hubMu.Lock()
	if globalLogHub != nil && globalLogHub.logFile != nil {
		_ = globalLogHub.logFile.Close()
	}
	globalLogHub = nil
	hubMu.Unlock()

	hub := getLogHub()
	t.Cleanup(func() {
		hubMu.Lock()
		if globalLogHub != nil {
			if globalLogHub.logFile != nil {
				_ = globalLogHub.logFile.Close()
			}
			globalLogHub = nil
		}
		hubMu.Unlock()
	})
	return hub
}

func TestLogHubAppendBroadcastsToSubscribers(t *testing.T) {
	hub := newTestLogHub(t)
	id, ch := hub.subscribe()
	t.Cleanup(func() { hub.unsubscribe(id) })

	hub.append("orchestrator: ready")

	select {
	case got := <-ch:
		if got != "orchestrator: ready" {
			t.Fatalf("unexpected broadcast: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not receive broadcast from log hub")
	}

	snap := hub.snapshot()
	if len(snap) != 1 || snap[0] != "orchestrator: ready" {
		t.Fatalf("unexpected snapshot: %#v", snap)
	}

	matches, err := filepath.Glob(filepath.Join("logs", "stream_logs_*.log"))
	if err != nil {
		t.Fatalf("glob logs: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("expected log hub to materialise a log file")
	}
}

func TestLogHubSnapshotTrimRespectsMaxLines(t *testing.T) {
	hub := newTestLogHub(t)
	hub.maxLines = 3

	for i := 0; i < 5; i++ {
		hub.append(fmt.Sprintf("line-%d", i))
	}

	snap := hub.snapshot()
	want := []string{"line-2", "line-3", "line-4"}
	if len(snap) != len(want) {
		t.Fatalf("snapshot length mismatch: want %d, got %d", len(want), len(snap))
	}
	for i, v := range want {
		if snap[i] != v {
			t.Fatalf("snapshot[%d] mismatch: want %q, got %q", i, v, snap[i])
		}
	}
}
