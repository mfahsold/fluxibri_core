// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"bytes"
	"errors"
	"image/png"
	"testing"
	"time"

	"github.com/spf13/viper"
)

type stubEncoder struct{}

func (stubEncoder) check(*Store) error                      { return nil }
func (stubEncoder) encodeSegments(*Store, []string) error   { return nil }
func (stubEncoder) decodeSegments(*Store) ([]string, error) { return nil, nil }
func (stubEncoder) decodeFrame(*Store, int) (string, error) { return "", nil }

func newUnitStore() *Store {
	s := &Store{
		loaded:   true,
		keepText: true,
		segments: []string{"alpha bird", "beta world", "gamma"},
		index:    make(map[uint64][]int),
		cache:    make(map[string]cacheEntry),
		cacheTTL: time.Second,
		enc:      stubEncoder{},
	}
	s.index[hashWord("alpha")] = []int{0}
	s.index[hashWord("bird")] = []int{0}
	s.index[hashWord("beta")] = []int{1}
	s.index[hashWord("world")] = []int{1}
	s.index[hashWord("gamma")] = []int{2}
	return s
}

func TestSearchReturnsIndexedSegments(t *testing.T) {
	s := newUnitStore()
	got := s.Search("world", 1)
	if len(got) != 1 || got[0] != "beta world" {
		t.Fatalf("expected beta world, got %v", got)
	}
}

func TestSearchPrefersCachedResults(t *testing.T) {
	s := newUnitStore()
	s.cache["alpha"] = cacheEntry{
		res: []string{"cached"},
		exp: time.Now().Add(10 * time.Second),
	}
	got := s.Search("alpha", 1)
	if len(got) != 1 || got[0] != "cached" {
		t.Fatalf("expected cached result, got %v", got)
	}
}

func TestSearchRebuildsExpiredCache(t *testing.T) {
	s := newUnitStore()
	s.cache["alpha"] = cacheEntry{
		res: []string{"stale"},
		exp: time.Now().Add(-time.Second),
	}
	got := s.Search("alpha", 1)
	if len(got) != 1 || got[0] != "alpha bird" {
		t.Fatalf("expected fresh segment, got %v", got)
	}
	if entry, ok := s.cache["alpha"]; !ok || len(entry.res) == 0 || entry.res[0] != "alpha bird" {
		t.Fatalf("cache not refreshed, entry=%v", entry)
	}
}

func TestCleanupCacheDropsExpiredEntries(t *testing.T) {
	s := newUnitStore()
	s.cache["old"] = cacheEntry{res: []string{"x"}, exp: time.Now().Add(-time.Second)}
	s.cache["fresh"] = cacheEntry{res: []string{"y"}, exp: time.Now().Add(time.Second)}
	s.cleanupCache()
	if _, ok := s.cache["old"]; ok {
		t.Fatalf("expected expired entry to be removed")
	}
	if _, ok := s.cache["fresh"]; !ok {
		t.Fatalf("expected fresh entry to remain")
	}
}

func TestWriteSegmentsConcurrentPreservesOrder(t *testing.T) {
	segs := []string{"alpha", "beta", "gamma"}
	var buf bytes.Buffer
	if err := writeSegments(&buf, segs, 4); err != nil {
		t.Fatalf("writeSegments returned error: %v", err)
	}
	r := bytes.NewReader(buf.Bytes())
	decoded := make([]string, 0, len(segs))
	for range segs {
		img, err := png.Decode(r)
		if err != nil {
			t.Fatalf("unable to decode png: %v", err)
		}
		decoded = append(decoded, decodeImage(img))
	}
	if _, err := png.Decode(r); err == nil {
		t.Fatalf("expected EOF after reading all frames")
	}
	for i, want := range segs {
		if decoded[i] != want {
			t.Fatalf("segment %d mismatch: want %q got %q", i, want, decoded[i])
		}
	}
}

type failingWriter struct {
	maxWrites int
	count     int
}

func (f *failingWriter) Write(p []byte) (int, error) {
	if f.count >= f.maxWrites {
		return 0, errors.New("stream full")
	}
	f.count++
	return len(p), nil
}

func TestWriteSegmentsPropagatesWriterError(t *testing.T) {
	w := &failingWriter{maxWrites: 1}
	segs := []string{"alpha", "beta"}
	if err := writeSegments(w, segs, 2); err == nil {
		t.Fatalf("expected error from writeSegments")
	}
}

func TestPreviewEnabledFlags(t *testing.T) {
	t.Run("preview flag", func(t *testing.T) {
		// Save and restore viper state
		origPreview := viper.GetString("MEMVID_PREVIEW")
		origDisable := viper.GetString("MEMVID_PREVIEW_DISABLE")
		defer func() {
			viper.Set("MEMVID_PREVIEW", origPreview)
			viper.Set("MEMVID_PREVIEW_DISABLE", origDisable)
		}()

		viper.Set("MEMVID_PREVIEW", "1")
		viper.Set("MEMVID_PREVIEW_DISABLE", "")
		if !previewEnabled() {
			t.Fatalf("expected preview to be enabled")
		}
	})
	t.Run("disable overrides", func(t *testing.T) {
		// Save and restore viper state
		origPreview := viper.GetString("MEMVID_PREVIEW")
		origDisable := viper.GetString("MEMVID_PREVIEW_DISABLE")
		defer func() {
			viper.Set("MEMVID_PREVIEW", origPreview)
			viper.Set("MEMVID_PREVIEW_DISABLE", origDisable)
		}()

		viper.Set("MEMVID_PREVIEW", "1")
		viper.Set("MEMVID_PREVIEW_DISABLE", "true")
		if previewEnabled() {
			t.Fatalf("expected preview to be disabled")
		}
	})
	t.Run("path implies preview", func(t *testing.T) {
		// Save and restore viper state
		origPreview := viper.GetString("MEMVID_PREVIEW")
		origPath := viper.GetString("MEMVID_PREVIEW_PATH")
		defer func() {
			viper.Set("MEMVID_PREVIEW", origPreview)
			viper.Set("MEMVID_PREVIEW_PATH", origPath)
		}()

		viper.Set("MEMVID_PREVIEW", "0")
		viper.Set("MEMVID_PREVIEW_PATH", "/tmp/out.mp4")
		if !previewEnabled() {
			t.Fatalf("expected preview path to imply enable")
		}
	})
}

func TestPreviewOutputPath(t *testing.T) {
	t.Run("explicit path", func(t *testing.T) {
		// Save and restore viper state
		origPath := viper.GetString("MEMVID_PREVIEW_PATH")
		defer viper.Set("MEMVID_PREVIEW_PATH", origPath)

		viper.Set("MEMVID_PREVIEW_PATH", "/tmp/custom.mp4")
		if got := previewOutputPath("video.mp4"); got != "/tmp/custom.mp4" {
			t.Fatalf("expected explicit preview path, got %q", got)
		}
	})
	t.Run("default suffix", func(t *testing.T) {
		// Save and restore viper state
		origPath := viper.GetString("MEMVID_PREVIEW_PATH")
		defer viper.Set("MEMVID_PREVIEW_PATH", origPath)

		viper.Set("MEMVID_PREVIEW_PATH", "")
		if got := previewOutputPath("video.mp4"); got != "video.mp4.preview.mp4" {
			t.Fatalf("expected default suffix, got %q", got)
		}
	})
}
