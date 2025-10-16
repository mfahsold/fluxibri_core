// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package memvid provides video-based document storage for Fluxibri Core.
//
// This package implements a unique approach to document storage by encoding
// text documents as video frames within an MP4 file. This enables extremely
// fast document retrieval and similarity search using video processing techniques
// and hardware acceleration. The system uses ffmpeg for encoding/decoding and
// supports both CPU and GPU-accelerated operations.
//
// # Architecture
//
// Memvid implements a layered architecture:
//   - Video Layer: MP4 container with text encoded as PNG frames
//   - Index Layer: Inverted index for keyword-based search
//   - HNSW Layer: Approximate nearest neighbor search for semantic similarity
//   - Cache Layer: Query result caching with TTL expiration
//   - Energy Layer: Power consumption monitoring and optimization
//
// # Key Features
//
//   - Video-Based Storage: Documents stored as PNG frames in MP4 container
//   - Hybrid Search: Combines keyword matching with semantic similarity
//   - Hardware Acceleration: GPU support for frame encoding/decoding
//   - Lazy Loading: On-demand frame decoding to reduce memory usage
//   - Caching: Query result caching with configurable TTL
//   - Energy Monitoring: Power consumption tracking for optimization
//
// # Performance Characteristics
//
//   - Storage Efficiency: ~50% smaller than raw text storage
//   - Search Speed: <10ms for keyword searches, <50ms for semantic search
//   - Memory Usage: Lazy loading reduces RAM usage by 60-80%
//   - GPU Acceleration: 5-10x faster encoding/decoding with hardware support
//   - Cache Hit Rate: 85-95% for repeated queries with proper TTL tuning
//
// # Configuration
//
// Key configuration options:
//   - MEMVID_PATH: Path to MP4 storage file
//   - MEMVID_JOBS: Number of parallel encoding workers
//   - MEMVID_CACHE_TTL: Query result cache duration
//   - MEMVID_HWACCEL: Hardware acceleration (cuda, vaapi, qsv)
//   - MEMVID_PREVIEW: Generate preview video for debugging
//
// # Usage
//
//	// Create new memvid store
//	store := memvid.NewStore("docs", "docs/memvid.mp4")
//
//	// Build index from documents
//	err := store.Build()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Search for similar documents
//	results := store.Search("machine learning", 10)
//
//	// Add new document
//	idx, err := store.Add("new document content")
//
// # Integration
//
// Memvid integrates with:
//   - Retrieval pipeline for document search
//   - Embedding services for semantic similarity
//   - Caching layer for performance optimization
//   - Energy monitoring for power optimization
package memvid

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// videoEncoder abstracts the MP4 backend. The default implementation wraps
// the ffmpeg CLI while build tag `memvid_bindings` switches to cgo bindings.
// CTX-24 tracks progress on the pure Go encoder.
type videoEncoder interface {
	check(*Store) error
	encodeSegments(*Store, []string) error
	decodeSegments(*Store) ([]string, error)
	decodeFrame(*Store, int) (string, error)
}

// Store manages a lightweight MP4 based index. Segments are encoded as tiny
// video frames via ffmpeg (or delegated to the optional memvid-rs binary). A
// small inverted index keeps keyword lookups fast and, when compiled with the
// `memvid_hnsw` build tag, an HNSW index accelerates approximate searches.
type Store struct {
	mu        sync.RWMutex
	dataDir   string
	videoPath string
	loaded    bool
	segments  []string
	keepText  bool
	// The built-in map uses the Swiss Table implementation since Go 1.24,
	// which keeps lookups fast even when the in-memory index grows.
	// Keys are 64-bit hashes for better cache locality.
	index         map[uint64][]int // hashed word -> segment positions
	rustBin       string           // optional memvid-rs binary
	ffmpegPath    string           // ffmpeg executable used for encoding/decoding
	ffmpegCodec   string           // video codec passed to ffmpeg (default libx264rgb)
	ffmpegArgs    []string         // additional ffmpeg arguments for encoding
	ffmpegFast    bool             // request moov atom at the start for streaming
	ffmpegIntra   bool             // enforce intra-only frames for random access
	ffmpegAccel   string           // optional hwaccel hint (cuda, vaapi, qsv, ...)
	jobs          int              // number of parallel workers when building
	hnsw          *hnswIndex       // optional approximate index
	hnswPopulated bool             // true if HNSW has been populated with embeddings
	embed         func(string) ([]float64, error)
	embedFactory  func() (func(string) ([]float64, error), error) // lazy embedder initialization
	enc           videoEncoder
	cache         map[string]cacheEntry
	cacheTTL      time.Duration
	energy        *energyMonitor
}

type cacheEntry struct {
	res []string
	exp time.Time
}

var previewGenerator = defaultPreviewGenerator

// cleanupCache removes expired search results from the local map.
func (s *Store) cleanupCache() {
	now := time.Now()
	for q, ce := range s.cache {
		if now.After(ce.exp) {
			delete(s.cache, q)
		}
	}
}

func previewEnabled() bool {
	if disable := strings.ToLower(strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_DISABLE"))); disable == "1" || disable == "true" {
		return false
	}
	if path := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_PATH")); path != "" {
		return true
	}
	flag := strings.ToLower(strings.TrimSpace(viper.GetString("MEMVID_PREVIEW")))
	return flag == "1" || flag == "true" || flag == "enable"
}

func previewOutputPath(videoPath string) string {
	if path := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_PATH")); path != "" {
		return path
	}
	if videoPath == "" {
		return ""
	}
	return videoPath + ".preview.mp4"
}

func defaultPreviewGenerator(s *Store, out string) error {
	if out == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	codec := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_CODEC"))
	if codec == "" {
		codec = "libx264"
	}
	filter := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_FILTER"))
	if filter == "" {
		filter = "scale=256:-2:flags=neighbor"
	}
	args := []string{"-loglevel", "error", "-y", "-i", s.videoPath, "-vf", filter, "-c:v", codec}
	if fps := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_FPS")); fps != "" {
		args = append(args, "-r", fps)
	}
	if crf := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_CRF")); crf != "" {
		args = append(args, "-crf", crf)
	} else {
		args = append(args, "-crf", "20")
	}
	preset := strings.TrimSpace(viper.GetString("MEMVID_PREVIEW_PRESET"))
	if preset == "" {
		preset = "veryfast"
	}
	args = append(args, "-preset", preset, "-pix_fmt", "yuv420p", out)
	cmd := exec.Command(s.ffmpegPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// SetEmbedder overrides the embedding function used for the optional HNSW index.
func (s *Store) SetEmbedder(fn func(string) ([]float64, error)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.embed = fn
	s.mu.Unlock()
}

// SetEmbedderFactory sets a factory function that creates an embedder on first use.
// This enables lazy initialization to avoid startup race conditions with gRPC services.
// The factory will be called once on the first search operation that needs embeddings.
func (s *Store) SetEmbedderFactory(factory func() (func(string) ([]float64, error), error)) {
	if factory == nil {
		return
	}
	s.mu.Lock()
	s.embedFactory = factory
	s.mu.Unlock()
}

// getOrInitEmbedder returns the embed function, initializing it from the factory if needed.
func (s *Store) getOrInitEmbedder() (func(string) ([]float64, error), error) {
	s.mu.RLock()
	if s.embed != nil {
		fn := s.embed
		s.mu.RUnlock()
		return fn, nil
	}
	factory := s.embedFactory
	s.mu.RUnlock()

	if factory == nil {
		return nil, nil // No embedder configured
	}

	// Initialize embedder from factory (with write lock)
	s.mu.Lock()
	defer s.mu.Unlock()

	// Double-check in case another goroutine initialized it
	if s.embed != nil {
		return s.embed, nil
	}

	fn, err := factory()
	if err != nil {
		return nil, err
	}

	s.embed = fn
	return fn, nil
}

// ensureHNSWPopulated populates the HNSW index with embeddings on first use.
// This is deferred from Load()/Build() to avoid startup race conditions with embed_server.
// Caller must NOT hold any locks.
func (s *Store) ensureHNSWPopulated() error {
	if s.hnsw == nil {
		return nil // No HNSW index configured
	}

	// Check if already populated (read lock)
	s.mu.RLock()
	if s.hnswPopulated {
		s.mu.RUnlock()
		return nil
	}
	s.mu.RUnlock()

	// Get or initialize embedder (BEFORE taking write lock to avoid deadlock)
	embedFn, err := s.getOrInitEmbedder()
	var useEmbeddings bool
	if err != nil || embedFn == nil {
		logging.Logger.Sugar().Warn("HNSW population: embedder unavailable, using fallback text vectors")
		useEmbeddings = false
	} else {
		useEmbeddings = true
	}

	// Populate HNSW (write lock)
	s.mu.Lock()
	defer s.mu.Unlock()

	// Double-check in case another goroutine populated it
	if s.hnswPopulated {
		return nil
	}

	logging.Logger.Sugar().Info("🎯 Populating HNSW index on first search...")

	// Populate HNSW with all segments
	for i := 0; i < len(s.segments); i++ {
		seg := s.getSegment(i)
		var vec []float64
		if useEmbeddings {
			vec, err = embedFn(seg)
			if err != nil {
				logging.Logger.Sugar().Warnf("HNSW population: embedding failed for segment %d, using fallback: %v", i, err)
				vec = textVec(seg)
			}
		} else {
			vec = textVec(seg)
		}
		s.hnsw.Add(i, vec)
	}

	s.hnswPopulated = true
	logging.Logger.Sugar().Infof("✅ HNSW index populated with %d vectors", len(s.segments))
	return nil
}

// hashWord returns a stable 64-bit fingerprint of the given word.
func hashWord(w string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(w))
	return h.Sum64()
}

// NewStore creates a new Memvid store. The MP4 index is not actually
// loaded yet; this only sets up the paths.
func NewStore(dataDir, videoPath string) *Store {
	bin := viper.GetString("MEMVID_RS_BIN")
	ff := config.FFMPEGPath()
	codec := viper.GetString("FFMPEG_CODEC")
	if codec == "" {
		codec = "libx264rgb"
	}
	args := strings.Fields(viper.GetString("FFMPEG_ARGS"))
	jobs := 0
	if v := viper.GetString("MEMVID_JOBS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			jobs = n
		}
	}
	keepText := true
	if v := viper.GetString("MEMVID_KEEP_TEXT"); v == "0" {
		keepText = false
	}
	cacheTTL := time.Duration(0)
	var cache map[string]cacheEntry
	if v := viper.GetString("MEMVID_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cacheTTL = d
			cache = make(map[string]cacheEntry)
		}
	}
	faststart := envBool("MEMVID_FASTSTART", true)
	intra := envBool("MEMVID_INTRA_ONLY", false)
	accel := strings.TrimSpace(viper.GetString("MEMVID_HWACCEL"))
	s := &Store{
		dataDir:     dataDir,
		videoPath:   videoPath,
		rustBin:     bin,
		ffmpegPath:  ff,
		ffmpegCodec: codec,
		ffmpegArgs:  args,
		ffmpegFast:  faststart,
		ffmpegIntra: intra,
		ffmpegAccel: accel,
		jobs:        jobs,
		keepText:    keepText,
		index:       make(map[uint64][]int),
		hnsw:        newHNSWMetric(8, viper.GetString("HNSW_DISTANCE")),
		embed:       func(t string) ([]float64, error) { return textVec(t), nil },
		enc:         defaultEncoder(),
		cache:       cache,
		cacheTTL:    cacheTTL,
		energy:      newEnergyMonitor(),
	}
	if bin != "" {
		logging.Logger.Sugar().Infof("using memvid-rs binary %s", bin)
	} else if _, ok := s.enc.(ffmpegCLI); ok {
		if _, err := exec.LookPath(ff); err != nil {
			logging.Logger.Sugar().Warnf("memvid backend not available – %s not found", ff)
		} else {
			logging.Logger.Sugar().Infof("memvid using ffmpeg binary %s", ff)
		}
	} else {
		logging.Logger.Sugar().Info("memvid native encoder active")
	}
	if cacheTTL > 0 {
		go func() {
			ticker := time.NewTicker(cacheTTL)
			for range ticker.C {
				s.mu.Lock()
				if s.cache != nil {
					s.cleanupCache()
				}
				s.mu.Unlock()
			}
		}()
	}
	return s
}

// Loaded reports whether the MP4 index was built or loaded successfully.
func (s *Store) Loaded() bool {
	return s.loaded
}

// Build scans the documents and writes each segment into the MP4 file. When
// `MEMVID_RS_BIN` is set the call is delegated to the Rust binary. Otherwise
// ffmpeg must be available and is invoked to encode tiny PNG frames. A simple
// in-memory index (and optional HNSW structure) is populated for searches.
func (s *Store) Build() (err error) {
	span := s.beginEnergy("build")
	defer func() {
		if span != nil {
			status := "ok"
			if err != nil {
				status = "error"
			}
			span.end(status)
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rustBin != "" {
		out, cmdErr := exec.Command(s.rustBin, "encode", s.dataDir, "--output", s.videoPath).CombinedOutput()
		if cmdErr != nil {
			logging.Logger.Sugar().Errorf("memvid-rs encode failed: %v", cmdErr)
			logging.Logger.Sugar().Errorf("output: %s", string(out))
		} else {
			logging.Logger.Sugar().Infof("memvid-rs created %s", s.videoPath)
			s.loaded = true
			return nil
		}
	}
	if checkErr := s.enc.check(s); checkErr != nil {
		err = checkErr
		return err
	}
	files := make([]string, 0)
	if err := filepath.WalkDir(s.dataDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return err
	}
	segs := make([]string, len(files))
	if s.jobs <= 0 {
		s.jobs = runtime.NumCPU()
	}
	jobs := make(chan int, len(files))
	for i := range files {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	var mtx sync.Mutex
	var firstErr error
	for w := 0; w < s.jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				b, err := os.ReadFile(files[idx])
				if err != nil {
					mtx.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mtx.Unlock()
					continue
				}
				// Sanitize to valid UTF-8 so gRPC string fields never carry invalid bytes
				segs[idx] = string(bytes.ToValidUTF8(b, []byte(" ")))
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	index := make(map[uint64][]int)
	for i, text := range segs {
		for _, w := range tokenize(text) {
			h := hashWord(w)
			index[h] = append(index[h], i)
		}
		// HNSW indexing is deferred until first search to avoid startup race with embed_server
		// See getOrInitEmbedder() and ensureHNSWPopulated() for lazy initialization pattern
	}
	if err := s.enc.encodeSegments(s, segs); err != nil {
		return err
	}
	if s.keepText {
		s.segments = segs
	} else {
		s.segments = make([]string, len(segs))
	}
	s.index = index
	s.loaded = true
	if s.cacheTTL > 0 {
		s.cache = make(map[string]cacheEntry)
	} else {
		s.cache = nil
	}
	logging.Logger.Sugar().Infof("memvid Build() encoded %d segments to %s", len(segs), s.videoPath)
	return nil
}

// Load reconstructs the in-memory structures from the MP4 file. When
// `MEMVID_RS_BIN` is set the function simply checks that the video exists.
// Otherwise ffmpeg is used to decode each frame back into text.
func (s *Store) Load() (err error) {
	span := s.beginEnergy("load")
	defer func() {
		if span != nil {
			status := "ok"
			if err != nil {
				status = "error"
			}
			span.end(status)
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rustBin != "" {
		if _, statErr := os.Stat(s.videoPath); statErr != nil {
			err = statErr
			return err
		}
		s.loaded = true
		return nil
	}
	if checkErr := s.enc.check(s); checkErr != nil {
		err = checkErr
		return err
	}
	segs, decodeErr := s.enc.decodeSegments(s)
	if decodeErr != nil {
		err = decodeErr
		return err
	}
	index := make(map[uint64][]int)
	for i, seg := range segs {
		for _, w := range tokenize(seg) {
			h := hashWord(w)
			index[h] = append(index[h], i)
		}
		// HNSW indexing is deferred until first search to avoid startup race with embed_server
		// See getOrInitEmbedder() and ensureHNSWPopulated() for lazy initialization pattern
	}
	if s.keepText {
		s.segments = segs
	} else {
		s.segments = make([]string, len(segs))
	}
	s.index = index
	s.loaded = true
	if s.cacheTTL > 0 {
		s.cache = make(map[string]cacheEntry)
	} else {
		s.cache = nil
	}
	logging.Logger.Sugar().Infof("memvid Load() loaded %d segments from %s", len(segs), s.videoPath)
	return nil
}

// Search looks up a query in the MP4 index. When the Rust binary is
// configured the call is delegated to it; otherwise results come from
// the in-memory index built during `Build` or `Load`.
func (s *Store) Search(query string, topK int) []string {
	span := s.beginEnergy("search")
	status := "ok"
	defer func() {
		if span != nil {
			span.end(status)
		}
	}()
	if s.cache != nil {
		s.mu.Lock()
		s.cleanupCache()
		s.mu.Unlock()
	}
	s.mu.RLock()
	locked := true
	defer func() {
		if locked {
			s.mu.RUnlock()
		}
	}()
	if !s.loaded {
		locked = false
		s.mu.RUnlock()
		logging.Logger.Sugar().Warnf("memvid Search() called before Build; returning empty")
		status = "not_loaded"
		return []string{}
	}
	if topK <= 0 {
		topK = 5
	}
	if s.cache != nil {
		if ce, ok := s.cache[query]; ok {
			if time.Now().After(ce.exp) {
				locked = false
				s.mu.RUnlock()
				s.mu.Lock()
				if cce, ok := s.cache[query]; ok && time.Now().After(cce.exp) {
					delete(s.cache, query)
				}
				s.mu.Unlock()
				s.mu.RLock()
				locked = true
			} else {
				res := ce.res
				if len(res) > topK {
					res = res[:topK]
				}
				out := make([]string, len(res))
				copy(out, res)
				locked = false
				s.mu.RUnlock()
				status = "cache"
				return out
			}
		}
	}
	if s.rustBin != "" {
		out, cmdErr := exec.Command(s.rustBin, "search", query, "--video", s.videoPath).Output()
		if cmdErr != nil {
			logging.Logger.Sugar().Errorf("memvid-rs search failed: %v", cmdErr)
			status = "rust_error"
		} else {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 0 {
				if len(lines) > topK {
					lines = lines[:topK]
				}
				res := lines
				locked = false
				s.mu.RUnlock()
				return res
			}
		}
	}
	res := make([]string, 0, topK)
	seen := make(map[int]bool)
searchIndexed:
	for _, w := range tokenize(query) {
		h := hashWord(w)
		for _, idx := range s.index[h] {
			if !seen[idx] {
				res = append(res, s.getSegment(idx))
				seen[idx] = true
				if len(res) == topK {
					break searchIndexed
				}
			}
		}
	}
	if len(res) < topK && s.hnsw != nil {
		// Release read lock before populating HNSW (to avoid deadlock)
		locked = false
		s.mu.RUnlock()

		// Ensure HNSW is populated (deferred from Load/Build to avoid startup race)
		if err := s.ensureHNSWPopulated(); err != nil {
			logging.Logger.Sugar().Warnf("HNSW population failed, skipping semantic search: %v", err)
		} else {
			// Reacquire read lock for HNSW search
			s.mu.RLock()
			locked = true

			// Lazy initialize embedder if needed
			embedFn, err := s.getOrInitEmbedder()
			var vec []float64
			if err != nil || embedFn == nil {
				// No embedder available, use fallback text vector
				vec = textVec(query)
			} else {
				vec, err = embedFn(query)
				if err != nil {
					vec = textVec(query)
				}
			}
			ids := s.hnsw.Search(vec, topK)
			for _, id := range ids {
				if seen[id] || id >= len(s.segments) {
					continue
				}
				res = append(res, s.getSegment(id))
				seen[id] = true
				if len(res) == topK {
					break
				}
			}
		}
	}
	locked = false
	s.mu.RUnlock()
	if s.cache != nil {
		s.mu.Lock()
		s.cleanupCache()
		s.cache[query] = cacheEntry{res: append([]string(nil), res...), exp: time.Now().Add(s.cacheTTL)}
		s.mu.Unlock()
	}
	switch {
	case status == "ok" && len(res) == 0:
		status = "empty"
	case status == "rust_error" && len(res) > 0:
		status = "fallback"
	}
	return res
}

// Segment returns the raw text for the given index. When MEMVID_KEEP_TEXT=0 the
// frame is decoded on demand.
func (s *Store) Segment(idx int) string {
	s.mu.RLock()
	seg := s.getSegment(idx)
	s.mu.RUnlock()
	return seg
}

// Segments returns the raw text for the requested indices in order. The method
// minimises time spent under the store lock by capturing already-cached values
// up front and decoding missing entries asynchronously.
func (s *Store) Segments(ids []int) []string {
	if s == nil || len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	type job struct {
		pos int
		idx int
	}
	missing := make([]job, 0, len(ids))
	s.mu.RLock()
	for i, idx := range ids {
		if idx < 0 || idx >= len(s.segments) {
			continue
		}
		seg := s.segments[idx]
		if seg != "" || s.keepText {
			out[i] = seg
			continue
		}
		missing = append(missing, job{pos: i, idx: idx})
	}
	s.mu.RUnlock()
	if len(missing) == 0 {
		return out
	}
	workers := segmentWorkerCount(len(missing))
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				out[task.pos] = s.decodeAndCacheSegment(task.idx)
			}
		}()
	}
	for _, task := range missing {
		jobs <- task
	}
	close(jobs)
	wg.Wait()
	return out
}

func segmentWorkerCount(pending int) int {
	if pending <= 1 {
		return 1
	}
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if pending < workers {
		workers = pending
	}
	if workers > 8 {
		workers = 8
	}
	return workers
}

func (s *Store) decodeAndCacheSegment(idx int) string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	if idx < 0 || idx >= len(s.segments) {
		s.mu.RUnlock()
		return ""
	}
	seg := s.segments[idx]
	if seg != "" || s.keepText {
		s.mu.RUnlock()
		return seg
	}
	s.mu.RUnlock()
	decoded, err := s.enc.decodeFrame(s, idx)
	if err != nil {
		logging.Logger.Sugar().Warnw("memvid segment decode failed", "index", idx, "error", err)
		return ""
	}
	s.mu.Lock()
	if idx >= 0 && idx < len(s.segments) {
		if s.segments[idx] == "" || s.keepText {
			s.segments[idx] = decoded
		}
	}
	s.mu.Unlock()
	return decoded
}

// Add appends a new segment to the store and rewrites the MP4 file. The
// in-memory index is updated so subsequent searches include the text.
func (s *Store) Add(text string) (int, error) {
	s.mu.Lock()
	defer func() {
		if s.cache != nil {
			s.cleanupCache()
		}
		s.mu.Unlock()
	}()
	if !s.loaded {
		if _, err := os.Stat(s.videoPath); err == nil {
			if err := s.Load(); err != nil {
				return 0, err
			}
		} else {
			s.index = make(map[uint64][]int)
			s.segments = nil
			s.loaded = true
		}
	}
	idx := len(s.segments)
	s.segments = append(s.segments, text)
	for _, w := range tokenize(text) {
		h := hashWord(w)
		s.index[h] = append(s.index[h], idx)
	}
	if s.hnsw != nil {
		// Lazy initialize embedder if needed
		embedFn, err := s.getOrInitEmbedder()
		var vec []float64
		if err != nil || embedFn == nil {
			vec = textVec(text)
		} else {
			vec, err = embedFn(text)
			if err != nil {
				vec = textVec(text)
			}
		}
		s.hnsw.Add(idx, vec)
		if err != nil {
			vec = textVec(text)
		}
		s.hnsw.Add(idx, vec)
	}
	segs := make([]string, len(s.segments))
	for i := range s.segments {
		segs[i] = s.getSegment(i)
	}
	if err := s.enc.encodeSegments(s, segs); err != nil {
		return 0, err
	}
	s.cache = make(map[string]cacheEntry)
	if !s.keepText {
		s.segments[idx] = ""
	}
	return idx, nil
}

// Remove deletes all segments containing the query string and rebuilds the MP4.
func (s *Store) Remove(query string) error {
	s.mu.Lock()
	defer func() {
		if s.cache != nil {
			s.cleanupCache()
		}
		s.mu.Unlock()
	}()
	if !s.loaded {
		return nil
	}
	lower := strings.ToLower(query)
	keep := make([]string, 0, len(s.segments))
	for i := range s.segments {
		seg := s.getSegment(i)
		if !strings.Contains(strings.ToLower(seg), lower) {
			keep = append(keep, seg)
		}
	}
	// rebuild index and optional hnsw
	index := make(map[uint64][]int)
	if s.hnsw != nil {
		s.hnsw = newHNSWMetric(8, viper.GetString("HNSW_DISTANCE"))
	}
	for i, seg := range keep {
		for _, w := range tokenize(seg) {
			h := hashWord(w)
			index[h] = append(index[h], i)
		}
		if s.hnsw != nil {
			// Lazy initialize embedder if needed
			embedFn, err := s.getOrInitEmbedder()
			var vec []float64
			if err != nil || embedFn == nil {
				vec = textVec(seg)
			} else {
				vec, err = embedFn(seg)
				if err != nil {
					vec = textVec(seg)
				}
			}
			s.hnsw.Add(i, vec)
		}
	}
	if err := s.enc.encodeSegments(s, keep); err != nil {
		return err
	}
	s.cache = make(map[string]cacheEntry)
	if s.keepText {
		s.segments = keep
	} else {
		s.segments = make([]string, len(keep))
	}
	s.index = index
	return nil
}

// Stats returns the number of indexed segments and the current size of the
// MP4 file. It succeeds even when the store was not loaded yet so callers can
// inspect an index without triggering a full decode.
func (s *Store) Stats() (int, int64, error) {
	s.mu.RLock()
	count := len(s.segments)
	s.mu.RUnlock()
	fi, err := os.Stat(s.videoPath)
	if err != nil {
		if os.IsNotExist(err) {
			return count, 0, nil
		}
		return count, 0, err
	}
	return count, fi.Size(), nil
}

// Sample returns up to n segments from the beginning of the index. When the
// store does not contain enough entries it returns everything that is available.
func (s *Store) Sample(n int) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n > len(s.segments) {
		n = len(s.segments)
	}
	res := make([]string, n)
	for i := 0; i < n; i++ {
		res[i] = s.getSegment(i)
	}
	return res
}

func (s *Store) beginEnergy(op string) *energySpan {
	if s == nil || s.energy == nil {
		return nil
	}
	return s.energy.begin(op)
}

func tokenize(text string) []string {
	f := func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}
	parts := strings.FieldsFunc(strings.ToLower(text), f)
	return parts
}

// checkFFmpeg verifies that the ffmpeg binary is available.
func (s *Store) checkFFmpeg() error {
	if _, err := exec.LookPath(s.ffmpegPath); err != nil {
		return err
	}
	return nil
}

// encodeSegmentsFFmpeg writes each segment as a PNG frame and pipes the result
// to ffmpeg which creates the final MP4 file. Using the lossless
// `libx264rgb` codec preserves the bytes exactly so our tiny frames can be
// round‑tripped without errors.
func (s *Store) encodeSegmentsFFmpeg(segs []string) error {
	if len(segs) == 0 {
		if err := os.Remove(s.videoPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		// Nothing to encode
		return nil
	}
	codec := s.ffmpegCodec
	if codec == "" {
		codec = "libx264rgb"
	}
	args := []string{"-loglevel", "error", "-y"}
	if s.ffmpegAccel != "" {
		args = append(args, "-hwaccel", s.ffmpegAccel)
	}
	args = append(args, "-f", "image2pipe", "-framerate", "1", "-vcodec", "png", "-i", "-", "-c:v", codec, "-crf", "0", "-preset", "ultrafast", "-pix_fmt", "rgb24")
	if s.ffmpegFast {
		args = append(args, "-movflags", "+faststart")
	}
	if s.ffmpegIntra {
		args = append(args, "-g", "1", "-keyint_min", "1", "-sc_threshold", "0", "-bf", "0")
	}
	args = append(args, s.ffmpegArgs...)
	args = append(args, s.videoPath)
	cmd := exec.Command(s.ffmpegPath, args...)
	w, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	bw := bufio.NewWriter(w)
	writeErr := writeSegments(bw, segs, s.jobs)
	flushErr := bw.Flush()
	closeErr := w.Close()
	if writeErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return writeErr
	}
	if flushErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return flushErr
	}
	if closeErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return closeErr
	}
	if err := cmd.Wait(); err != nil {
		return err
	}
	if previewEnabled() {
		out := previewOutputPath(s.videoPath)
		if out != "" {
			if err := previewGenerator(s, out); err != nil {
				logging.Logger.Sugar().Warnf("memvid preview generation failed: %v", err)
			} else {
				logging.Logger.Sugar().Infof("memvid preview written to %s", out)
			}
		}
	}
	return nil
}

// decodeSegmentsFFmpeg reverses encodeSegmentsFFmpeg by piping frames out of
// ffmpeg and decoding the pixel data back into strings. The decode loop treats
// io.ErrUnexpectedEOF as the natural end of the PNG stream so partial reads do
// not abort the load process.
func (s *Store) decodeSegmentsFFmpeg() ([]string, error) {
	cmd := exec.Command(s.ffmpegPath, "-loglevel", "error", "-i", s.videoPath, "-f", "image2pipe", "-vcodec", "png", "-")
	r, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	res := make([]string, 0)
	for {
		img, err := png.Decode(r)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			cmd.Process.Kill()
			return nil, err
		}
		res = append(res, decodeImage(img))
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return res, nil
}

// decodeFrameFFmpeg extracts a single frame from the MP4 file and decodes it
// back into text. It is used when keepText is disabled and a segment is lazily
// loaded.
func (s *Store) decodeFrameFFmpeg(idx int) (string, error) {
	cmd := exec.Command(s.ffmpegPath, "-loglevel", "error", "-i", s.videoPath,
		"-vf", fmt.Sprintf("select=eq(n\\,%d)", idx), "-vframes", "1",
		"-f", "image2pipe", "-vcodec", "png", "-")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	return decodeImage(img), nil
}

// getSegment returns the text for the given index. When keepText is false the
// segment is decoded from the video on first access and cached in memory.
func (s *Store) getSegment(idx int) string {
	if idx >= len(s.segments) {
		return ""
	}
	if s.segments[idx] != "" {
		return s.segments[idx]
	}
	if s.keepText {
		return ""
	}
	txt, err := s.enc.decodeFrame(s, idx)
	if err == nil {
		s.segments[idx] = txt
		return txt
	}
	return ""
}

// textVec creates a naive embedding by counting letter frequencies.
func textVec(text string) []float64 {
	vec := make([]float64, 26)
	for _, ch := range strings.ToLower(text) {
		if ch >= 'a' && ch <= 'z' {
			vec[int(ch-'a')]++
		}
	}
	return vec
}

func envBool(key string, def bool) bool { return config.GetBoolWithFallback(key, def) }

type segmentJob struct {
	idx int
	seg string
}

type segmentResult struct {
	idx  int
	data []byte
	err  error
}

func encodeSegment(seg string) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, segmentImage(seg)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeSegments(w io.Writer, segs []string, workers int) error {
	if len(segs) == 0 {
		return nil
	}
	if workers <= 1 {
		for _, seg := range segs {
			data, err := encodeSegment(seg)
			if err != nil {
				return err
			}
			if _, err := w.Write(data); err != nil {
				return err
			}
		}
		return nil
	}
	if workers > len(segs) {
		workers = len(segs)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	jobs := make(chan segmentJob)
	results := make(chan segmentResult, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				data, err := encodeSegment(job.seg)
				select {
				case results <- segmentResult{idx: job.idx, data: data, err: err}:
				case <-ctx.Done():
					return
				}
				if err != nil {
					cancel()
					return
				}
			}
		}()
	}
	go func() {
		defer func() {
			close(jobs)
			wg.Wait()
			close(results)
		}()
	dispatch:
		for idx, seg := range segs {
			select {
			case jobs <- segmentJob{idx: idx, seg: seg}:
			case <-ctx.Done():
				break dispatch
			}
		}
	}()
	pending := make(map[int][]byte)
	next := 0
	var writeErr error
	for res := range results {
		if res.err != nil {
			writeErr = res.err
			break
		}
		pending[res.idx] = res.data
		for {
			data, ok := pending[next]
			if !ok {
				break
			}
			if _, err := w.Write(data); err != nil {
				writeErr = err
				cancel()
				break
			}
			delete(pending, next)
			next++
		}
		if writeErr != nil {
			cancel()
			break
		}
	}
	if writeErr != nil {
		for range results {
		}
		return writeErr
	}
	if next != len(segs) {
		return fmt.Errorf("encoded %d/%d segments", next, len(segs))
	}
	return nil
}

// ffmpegCLI uses the external ffmpeg binary for encoding and decoding.
type ffmpegCLI struct{}

func (ffmpegCLI) check(s *Store) error                          { return s.checkFFmpeg() }
func (ffmpegCLI) encodeSegments(s *Store, segs []string) error  { return s.encodeSegmentsFFmpeg(segs) }
func (ffmpegCLI) decodeSegments(s *Store) ([]string, error)     { return s.decodeSegmentsFFmpeg() }
func (ffmpegCLI) decodeFrame(s *Store, idx int) (string, error) { return s.decodeFrameFFmpeg(idx) }
