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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test store")
	s := newUnitStore()
	logger.SectionEnd("Setup test store")

	logger.SectionStart("Test search functionality")
	got := s.Search("world", 1)
	testutil.AssertEqual(t, 1, len(got), "search result count")
	testutil.AssertEqual(t, "beta world", got[0], "search result content")
	logger.Metric("search_results", len(got), "results")
	logger.Success("Indexed segment search working correctly")
	logger.SectionEnd("Test search functionality")
}

func TestSearchPrefersCachedResults(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test store and cache")
	s := newUnitStore()
	s.cache["alpha"] = cacheEntry{
		res: []string{"cached"},
		exp: time.Now().Add(10 * time.Second),
	}
	logger.SectionEnd("Setup test store and cache")

	logger.SectionStart("Test cache preference")
	got := s.Search("alpha", 1)
	testutil.AssertEqual(t, 1, len(got), "cached search result count")
	testutil.AssertEqual(t, "cached", got[0], "cached search result content")
	logger.Metric("cache_hits", 1, "hits")
	logger.Success("Cache preference working correctly")
	logger.SectionEnd("Test cache preference")
}

func TestSearchRebuildsExpiredCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test store with expired cache")
	s := newUnitStore()
	s.cache["alpha"] = cacheEntry{
		res: []string{"stale"},
		exp: time.Now().Add(-time.Second),
	}
	logger.SectionEnd("Setup test store with expired cache")

	logger.SectionStart("Test cache rebuild")
	got := s.Search("alpha", 1)
	testutil.AssertEqual(t, 1, len(got), "fresh search result count")
	testutil.AssertEqual(t, "alpha bird", got[0], "fresh search result content")
	logger.SectionEnd("Test cache rebuild")

	logger.SectionStart("Verify cache refresh")
	if entry, ok := s.cache["alpha"]; !ok || len(entry.res) == 0 || entry.res[0] != "alpha bird" {
		testutil.AssertTrue(t, false, "cache should be refreshed with fresh data")
	}
	logger.Metric("cache_refreshes", 1, "refreshes")
	logger.Success("Expired cache rebuild working correctly")
	logger.SectionEnd("Verify cache refresh")
}

func TestCleanupCacheDropsExpiredEntries(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test store with mixed cache entries")
	s := newUnitStore()
	s.cache["old"] = cacheEntry{res: []string{"x"}, exp: time.Now().Add(-time.Second)}
	s.cache["fresh"] = cacheEntry{res: []string{"y"}, exp: time.Now().Add(time.Second)}
	logger.SectionEnd("Setup test store with mixed cache entries")

	logger.SectionStart("Test cache cleanup")
	s.cleanupCache()
	logger.SectionEnd("Test cache cleanup")

	logger.SectionStart("Verify expired entries removed")
	if _, ok := s.cache["old"]; ok {
		testutil.AssertTrue(t, false, "expired entry should be removed")
	}
	logger.SectionEnd("Verify expired entries removed")

	logger.SectionStart("Verify fresh entries remain")
	if _, ok := s.cache["fresh"]; !ok {
		testutil.AssertTrue(t, false, "fresh entry should remain")
	}
	logger.Metric("expired_entries_cleaned", 1, "entries")
	logger.Success("Cache cleanup working correctly")
	logger.SectionEnd("Verify fresh entries remain")
}

func TestWriteSegmentsConcurrentPreservesOrder(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test data")
	segs := []string{"alpha", "beta", "gamma"}
	var buf bytes.Buffer
	logger.SectionEnd("Setup test data")

	logger.SectionStart("Write segments")
	if err := writeSegments(&buf, segs, 4); err != nil {
		testutil.AssertNoError(t, err, "writeSegments should not return error")
	}
	logger.SectionEnd("Write segments")

	logger.SectionStart("Decode and verify segments")
	r := bytes.NewReader(buf.Bytes())
	decoded := make([]string, 0, len(segs))
	for range segs {
		img, err := png.Decode(r)
		if err != nil {
			testutil.AssertNoError(t, err, "PNG decode should not fail")
		}
		decoded = append(decoded, decodeImage(img))
	}
	logger.SectionEnd("Decode and verify segments")

	logger.SectionStart("Verify EOF after all frames")
	if _, err := png.Decode(r); err == nil {
		testutil.AssertTrue(t, false, "expected EOF after reading all frames")
	}
	logger.SectionEnd("Verify EOF after all frames")

	logger.SectionStart("Verify segment order preservation")
	for i, want := range segs {
		testutil.AssertEqual(t, want, decoded[i], "segment order should be preserved")
	}
	logger.Metric("segments_verified", len(segs), "segments")
	logger.Success("Concurrent segment writing preserves order correctly")
	logger.SectionEnd("Verify segment order preservation")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup failing writer")
	w := &failingWriter{maxWrites: 1}
	segs := []string{"alpha", "beta"}
	logger.SectionEnd("Setup failing writer")

	logger.SectionStart("Test error propagation")
	if err := writeSegments(w, segs, 2); err == nil {
		testutil.AssertTrue(t, false, "writeSegments should propagate writer error")
	}
	logger.Metric("error_propagated", 1, "errors")
	logger.Success("Writer errors properly propagated")
	logger.SectionEnd("Test error propagation")
}

func TestPreviewEnabledFlags(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test preview flag enablement")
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
		testutil.AssertTrue(t, previewEnabled(), "preview should be enabled when flag set")
	})
	logger.SectionEnd("Test preview flag enablement")

	logger.SectionStart("Test disable override")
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
		testutil.AssertTrue(t, !previewEnabled(), "preview should be disabled when override set")
	})
	logger.SectionEnd("Test disable override")

	logger.SectionStart("Test path implies preview")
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
		testutil.AssertTrue(t, previewEnabled(), "preview should be enabled when path set")
	})
	logger.Metric("preview_flag_tests", 3, "tests")
	logger.Success("Preview flag logic working correctly")
	logger.SectionEnd("Test path implies preview")
}

func TestPreviewOutputPath(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test explicit path")
	t.Run("explicit path", func(t *testing.T) {
		// Save and restore viper state
		origPath := viper.GetString("MEMVID_PREVIEW_PATH")
		defer viper.Set("MEMVID_PREVIEW_PATH", origPath)

		viper.Set("MEMVID_PREVIEW_PATH", "/tmp/custom.mp4")
		got := previewOutputPath("video.mp4")
		testutil.AssertEqual(t, "/tmp/custom.mp4", got, "explicit preview path should be used")
	})
	logger.SectionEnd("Test explicit path")

	logger.SectionStart("Test default suffix")
	t.Run("default suffix", func(t *testing.T) {
		// Save and restore viper state
		origPath := viper.GetString("MEMVID_PREVIEW_PATH")
		defer viper.Set("MEMVID_PREVIEW_PATH", origPath)

		viper.Set("MEMVID_PREVIEW_PATH", "")
		got := previewOutputPath("video.mp4")
		testutil.AssertEqual(t, "video.mp4.preview.mp4", got, "default suffix should be applied")
	})
	logger.Metric("output_path_tests", 2, "tests")
	logger.Success("Preview output path logic working correctly")
	logger.SectionEnd("Test default suffix")
}
