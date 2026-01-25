// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	wakeFileEnv = "VOICE_WAKE_FILE"
)

// WakeWatcher exposes wake-word events emitted by external detectors.
type WakeWatcher interface {
	Kind() string
	Source() string
	LastWake() time.Time
	Events() <-chan time.Time
	Run(ctx context.Context) error
}

// NewWakeWatcherFromEnv instantiates a wake watcher based on environment variables.
// When VOICE_WAKE_FILE is set, the watcher subscribes to filesystem events on the
// given file (creating the directory and file if necessary).
func NewWakeWatcherFromEnv() (WakeWatcher, error) {
	path := strings.TrimSpace(os.Getenv(wakeFileEnv))
	if path == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("voice: wake watcher mkdir %q: %w", filepath.Dir(path), err)
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
			return nil, fmt.Errorf("voice: wake watcher create %q: %w", path, err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("voice: wake watcher stat %q: %w", path, err)
	}
	w := &wakeFileWatcher{
		path:   path,
		events: make(chan time.Time, 8),
	}
	if info, err := os.Stat(path); err == nil {
		w.last.Store(info.ModTime().UnixMilli())
	}
	return w, nil
}

type wakeFileWatcher struct {
	path   string
	last   atomic.Int64
	events chan time.Time
}

func (w *wakeFileWatcher) Kind() string { return "file" }

func (w *wakeFileWatcher) Source() string { return w.path }

func (w *wakeFileWatcher) LastWake() time.Time {
	ms := w.last.Load()
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func (w *wakeFileWatcher) Events() <-chan time.Time { return w.events }

func (w *wakeFileWatcher) Run(ctx context.Context) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()

	dir := filepath.Dir(w.path)
	if err := watcher.Add(dir); err != nil {
		return fmt.Errorf("voice: wake watcher add %q: %w", dir, err)
	}

	emit := func(ts time.Time) {
		w.last.Store(ts.UnixMilli())
		select {
		case w.events <- ts:
		default:
		}
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case evt, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if evt.Name == w.path && evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Chmod|fsnotify.Rename) != 0 {
				ts := time.Now()
				if info, err := os.Stat(w.path); err == nil {
					ts = info.ModTime()
				}
				emit(ts)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			return fmt.Errorf("voice: wake watcher: %w", err)
		}
	}
}
