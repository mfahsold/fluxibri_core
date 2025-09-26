// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_integration

package memvid

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func init() {
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		if p, err := filepath.Abs(filepath.Join("..", "..", "testbin", "ffmpeg-dummy")); err == nil {
			_ = os.Setenv("FFMPEG_PATH", p)
		}
	}
}

// TestSearchFindsContent ensures that building and loading an MP4 index via
// ffmpeg preserves the text segments so a simple search returns the original
// snippet.
func TestSearchFindsContent(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world"), 0o644)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	s2 := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	res := s2.Search("hello", 1)
	if len(res) != 1 || !strings.Contains(res[0], "hello") {
		t.Fatalf("unexpected result: %v", res)
	}

	// multi-word query should still find the segment from the loaded index
	res = s2.Search("world hello", 1)
	if len(res) != 1 {
		t.Fatalf("multi-word query failed: %v", res)
	}
}

// TestQueryReturnsSnippet verifies that Query wraps Search with a score.
func TestQueryReturnsSnippet(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	res, err := s.Query(context.Background(), "hello")
	if err != nil || len(res) == 0 {
		t.Fatalf("query error %v, %v", res, err)
	}
	if res[0].Score == 0 || !strings.Contains(res[0].Content, "hello") {
		t.Fatalf("unexpected snippet %+v", res[0])
	}
}

// TestLazyLoad decodes segments on demand when MEMVID_KEEP_TEXT=0.
func TestLazyLoad(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_KEEP_TEXT", "0")
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello lazy"), 0o644)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	s2 := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	res := s2.Search("lazy", 1)
	if len(res) != 1 || !strings.Contains(res[0], "lazy") {
		t.Fatalf("unexpected result: %v", res)
	}
}

func TestAddRemoveAndAdapters(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	a := NewFileAdapter(s)
	if err := a.Save("foo", "hello world"); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if err := a.Save("foo", "second"); err != nil {
		t.Fatalf("save2 failed: %v", err)
	}
	res, err := a.Load("foo")
	if err != nil || len(res) != 2 {
		t.Fatalf("load returned %v, %v", res, err)
	}
	sa := NewSpongeAdapter(s)
	if _, err := sa.StoreNode("bar", "alpha"); err != nil {
		t.Fatalf("store node failed: %v", err)
	}
	n, err := sa.GetNeighbors("bar", 1)
	if err != nil || len(n) == 0 {
		t.Fatalf("neighbors failed: %v %v", n, err)
	}
	if err := sa.PurgeSession("bar"); err != nil {
		t.Fatalf("purge failed: %v", err)
	}
	if r := s.Search("bar", 1); len(r) != 0 {
		t.Fatalf("expected purge, got %v", r)
	}
	// verify persistence
	s2 := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	a2 := NewFileAdapter(s2)
	res, err = a2.Load("foo")
	if err != nil || len(res) != 2 {
		t.Fatalf("persisted load failed: %v %v", res, err)
	}
	if err := a2.Delete("foo"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if r := s2.Search("foo", 1); len(r) != 0 {
		t.Fatalf("expected delete, got %v", r)
	}
}

// TestRemoveLastSegment verifies that removing the final segment does not
// produce errors and the output file disappears.
func TestRemoveLastSegment(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("solo"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if err := s.Remove("solo"); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.mp4")); !os.IsNotExist(err) {
		t.Fatalf("expected video removal, got %v", err)
	}
}

func TestConcurrentAccess(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("solo"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				s.Search("solo", 1)
				if _, err := s.Add(fmt.Sprintf("x%dx%d", n, j)); err != nil {
					t.Errorf("add failed: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
}

// TestStatsAndSample verifies the basic inspection helpers.
func TestStatsAndSample(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("inspect me"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	count, size, err := s.Stats()
	if err != nil || count != 1 || size == 0 {
		t.Fatalf("unexpected stats %d %d %v", count, size, err)
	}
	sample := s.Sample(1)
	if len(sample) != 1 || sample[0] == "" {
		t.Fatalf("unexpected sample %v", sample)
	}
}

// TestSearchCacheExpiry ensures expired search results are removed before new ones are computed.
func TestSearchCacheExpiry(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "1s")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("cached"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("cached", 1); len(r) != 1 {
		t.Fatalf("initial search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected cache entry, got %d", len(s.cache))
	}
	time.Sleep(1100 * time.Millisecond)
	if r := s.Search("cached", 1); len(r) != 1 {
		t.Fatalf("second search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("cache not refreshed")
	}
}

// TestCacheCleanupPrunesOldEntries confirms that unrelated queries remove stale cached results.
func TestCacheCleanupPrunesOldEntries(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "1s")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("alpha", 1); len(r) != 1 {
		t.Fatalf("initial search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected single cache entry, got %d", len(s.cache))
	}
	time.Sleep(1100 * time.Millisecond)
	s.Search("beta", 1)
	if len(s.cache) != 1 {
		t.Fatalf("expired entry not pruned: %d", len(s.cache))
	}
}

// TestSearchCaching verifies repeated searches use the cached result before the TTL expires.
func TestSearchCaching(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "100ms")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello cache"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("hello", 1); len(r) != 1 {
		t.Fatalf("search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected cache entry, got %d", len(s.cache))
	}
	exp := s.cache["hello"].exp
	time.Sleep(50 * time.Millisecond)
	if r := s.Search("hello", 1); len(r) != 1 {
		t.Fatalf("second search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("unexpected cache size %d", len(s.cache))
	}
	if !s.cache["hello"].exp.Equal(exp) {
		t.Fatalf("cache entry replaced prematurely")
	}
	time.Sleep(70 * time.Millisecond)
	if r := s.Search("hello", 1); len(r) != 1 {
		t.Fatalf("third search failed: %v", r)
	}
	if s.cache["hello"].exp.Equal(exp) {
		t.Fatalf("cache entry not refreshed")
	}
}

// TestAddClearsCache verifies that adding a segment rebuilds the video and resets the search cache.
func TestAddClearsCache(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "1s")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("one"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("one", 1); len(r) != 1 {
		t.Fatalf("search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected cache entry, got %d", len(s.cache))
	}
	if _, err := s.Add("two"); err != nil {
		t.Fatalf("add failed: %v", err)
	}
	if len(s.cache) != 0 {
		t.Fatalf("cache not cleared after add")
	}
}

// TestRemoveClearsCache verifies that removing segments resets the search cache.
func TestRemoveClearsCache(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "1s")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("alpha", 1); len(r) != 1 {
		t.Fatalf("search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected cache entry, got %d", len(s.cache))
	}
	if err := s.Remove("alpha"); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if len(s.cache) != 0 {
		t.Fatalf("cache not cleared after remove")
	}
}

// TestCacheExpandsForLargerTopK ensures cached search results are recomputed
// when a later query requests more items than were stored.
func TestCacheExpandsForLargerTopK(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.txt"), []byte("alpha beta"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("alpha", 1); len(r) != 1 {
		t.Fatalf("search failed: %v", r)
	}
	if r := s.Search("alpha", 2); len(r) != 2 {
		t.Fatalf("expected 2 results, got %v", r)
	}
}

// TestCacheBackgroundCleanup verifies that expired entries vanish even when no new
// searches are issued.
func TestCacheBackgroundCleanup(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	testhelpers.EnsureTool(t, ff)
	t.Setenv("MEMVID_CACHE_TTL", "50ms")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("prune"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if r := s.Search("prune", 1); len(r) != 1 {
		t.Fatalf("search failed: %v", r)
	}
	if len(s.cache) != 1 {
		t.Fatalf("expected cache entry, got %d", len(s.cache))
	}
	time.Sleep(120 * time.Millisecond)
	if len(s.cache) != 0 {
		t.Fatalf("background cleanup did not prune cache: %d", len(s.cache))
	}
}
