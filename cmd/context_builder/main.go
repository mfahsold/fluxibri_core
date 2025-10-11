// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	json "github.com/goccy/go-json"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

var (
	redisFlag = flag.Bool("redis", false, "index snippets in Redis")
	warpFlag  = flag.Bool("warp", false, "build Warp-Core index alongside the JSON snapshot")
)

// config collects runtime options from environment variables.
// docsDir points to the folder containing plain-text snippets.
// indexPath specifies where the serialized index is stored.
type config struct {
	docsDir    string
	indexPath  string
	redis      bool
	buildWarp  bool
	warpPath   string
	warpMemvid bool
	warpWarm   bool
}

// loadConfig reads the context builder settings from the environment.
// CTX_DOC_DIR allows switching the document source to a mounted
// directory or external volume. CTX_PERSIST_PATH controls where the
// serialized index is stored. Local defaults keep the service runnable
// without configuration.
func loadConfig() config {
	dir := cfgpkg.CTXDocDir()
	path := cfgpkg.CTXPersistPath()
	redis := viper.GetString("CTX_INDEX_REDIS") == "1"
	wpath := cfgpkg.WarpMetadataPath()
	buildWarp := viper.GetString("CTX_BUILD_WARP") == "1"
	memvid := viper.GetString("WARP_DISABLE_MEMVID") != "1"
	warm := viper.GetString("WARP_WARM_CACHE") == "1"
	return config{
		docsDir:    dir,
		indexPath:  path,
		redis:      redis,
		buildWarp:  buildWarp,
		warpPath:   wpath,
		warpMemvid: memvid,
		warpWarm:   warm,
	}
}

// Index stores pre-chunked document snippets that the worker can
// quickly search through without re-reading the files.
type Index struct {
	Docs     []string `json:"docs"`
	Metadata []string `json:"metadata"` // Human-readable source names for each chunk
}

// manifestEntry tracks a processed source file for incremental updates.
type manifestEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModUnix int64  `json:"mod_unix"`
	Hash    string `json:"hash"`
}

// manifest is stored in CTX_DOC_DIR/.index_manifest.json
type manifest struct {
	Files map[string]manifestEntry `json:"files"`
}

func manifestPath(docsDir string) string {
	return filepath.Join(docsDir, ".index_manifest.json")
}

func loadManifest(docsDir string) (*manifest, error) {
	p := manifestPath(docsDir)
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &manifest{Files: make(map[string]manifestEntry)}, nil
		}
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		// Corrupt manifest — start fresh
		return &manifest{Files: make(map[string]manifestEntry)}, nil
	}
	if m.Files == nil {
		m.Files = make(map[string]manifestEntry)
	}
	return &m, nil
}

func saveManifest(docsDir string, m *manifest) error {
	if m == nil {
		return nil
	}
	p := manifestPath(docsDir)
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func fileHash(p string) (string, int64, int64, error) {
	st, err := os.Stat(p)
	if err != nil {
		return "", 0, 0, err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), st.Size(), st.ModTime().Unix(), nil
}

// scanNewDocFiles returns a list of absolute file paths for new files (not in manifest).
// If a known file has changed, it returns changed=true so callers can fall back to full rebuild.
// Entries present in the ignore map are skipped (used for generated artefacts like the
// persisted index or Warp metadata when they live under the docs directory).
func scanNewDocFiles(docsDir string, m *manifest, ignore map[string]struct{}) (paths []string, changed bool, err error) {
	err = filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		// Skip binary and non-text assets like in buildIndex
		ext := strings.ToLower(filepath.Ext(p))
		switch ext {
		case ".mp4", ".avi", ".mov", ".jpg", ".jpeg", ".png", ".gif":
			return nil
		}
		if filepath.Base(p) == "document_titles.json" || filepath.Base(p) == ".index_manifest.json" {
			return nil
		}
		rel, _ := filepath.Rel(docsDir, p)
		relSlash := filepath.ToSlash(rel)
		if ignore != nil {
			for skip := range ignore {
				if relSlash == skip || strings.HasPrefix(relSlash, skip+"/") {
					return nil
				}
			}
		}
		// Compute hash and compare with manifest entry
		h, sz, mod, err := fileHash(p)
		if err != nil {
			return nil
		}
		prev, ok := m.Files[rel]
		if !ok {
			paths = append(paths, p)
			return nil
		}
		if prev.Hash != h || prev.Size != sz || prev.ModUnix != mod {
			// Existing file changed — mark for full rebuild
			changed = true
		}
		return nil
	})
	return
}

// loadTitleMapping reads an optional document_titles.json file from the docs directory.
// Returns a map of filename -> custom title. If the file doesn't exist, returns empty map.
func loadTitleMapping(docsDir string) map[string]string {
	mappingPath := filepath.Join(docsDir, "document_titles.json")
	data, err := os.ReadFile(mappingPath)
	if err != nil {
		return make(map[string]string) // File doesn't exist or can't be read
	}

	var mapping map[string]string
	if err := json.Unmarshal(data, &mapping); err != nil {
		return make(map[string]string)
	}

	// Filter out comment keys
	filtered := make(map[string]string)
	for k, v := range mapping {
		if !strings.HasPrefix(k, "_") {
			filtered[k] = v
		}
	}
	return filtered
}

// buildIndex walks the document directory and splits each file into
// 512 byte chunks. The simple approach keeps memory usage low and
// avoids external dependencies.
func buildIndex(cfg config) (*Index, error) {
	var docs []string
	var metadata []string

	// Load optional custom title mapping
	titleMap := loadTitleMapping(cfg.docsDir)

	err := filepath.WalkDir(cfg.docsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}

		// Skip binary files (videos, images, etc.)
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".mp4" || ext == ".avi" || ext == ".mov" || ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif" {
			return nil
		}

		// Extract filename early for filtering and metadata
		filename := filepath.Base(p)

		// Skip the document_titles.json mapping file itself
		if filename == "document_titles.json" {
			return nil
		}

		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}

		// Extract metadata: check custom title first, then humanize filename
		var humanName string

		if customTitle, exists := titleMap[filename]; exists {
			// Use custom title from mapping file
			humanName = customTitle
		} else {
			// Fallback: humanize filename
			nameWithoutExt := strings.TrimSuffix(filename, filepath.Ext(filename))

			// Remove date prefix (YYYY-MM-DD_ format)
			datePattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_`)
			cleanName := datePattern.ReplaceAllString(nameWithoutExt, "")

			// Replace underscores with spaces and apply title case
			humanName = strings.ReplaceAll(cleanName, "_", " ")
			humanName = strings.Title(strings.ToLower(humanName))
		}

		text := string(data)
		for len(text) > 512 {
			docs = append(docs, strings.TrimSpace(text[:512]))
			metadata = append(metadata, humanName)
			text = text[512:]
		}
		if strings.TrimSpace(text) != "" {
			docs = append(docs, strings.TrimSpace(text))
			metadata = append(metadata, humanName)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &Index{Docs: docs, Metadata: metadata}, nil
}

// buildIndexIncremental appends chunks for newly discovered files to an existing index.
// If any previously indexed file changed, it returns (nil, true, nil) to signal the caller
// to perform a full rebuild instead.
func buildIndexIncremental(cfg config, existing *Index) (*Index, bool, bool, error) {
	if existing == nil {
		existing = &Index{}
	}
	m, err := loadManifest(cfg.docsDir)
	if err != nil {
		return nil, false, false, err
	}
	ignore := make(map[string]struct{})
	addIgnorePath := func(p string) {
		if p == "" {
			return
		}
		if rel, err := filepath.Rel(cfg.docsDir, p); err == nil && !strings.HasPrefix(rel, "..") {
			ignore[filepath.ToSlash(rel)] = struct{}{}
		}
	}
	addIgnorePath(cfg.indexPath)
	if cfg.warpPath != "" {
		opts := warpstore.DefaultBuildOptions(cfg.warpPath)
		addIgnorePath(opts.MetaPath)
		addIgnorePath(opts.MetaPath + ".bak")
		addIgnorePath(opts.MetaPath + ".latent.json")
		addIgnorePath(opts.VideoPath)
		addIgnorePath(opts.VideoPath + ".sha256")
		addIgnorePath(opts.VideoPath + ".bak")
		addIgnorePath(opts.IndexPath)
		addIgnorePath(opts.IndexPath + ".sha256")
		addIgnorePath(opts.SegmentDir)
	}
	newPaths, changed, err := scanNewDocFiles(cfg.docsDir, m, ignore)
	if err != nil {
		return nil, false, false, err
	}
	if changed {
		return nil, true, false, nil
	}
	if len(newPaths) == 0 {
		return existing, false, false, nil
	}
	titleMap := loadTitleMapping(cfg.docsDir)
	docs := existing.Docs
	metadata := existing.Metadata
	for _, p := range newPaths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		filename := filepath.Base(p)
		var humanName string
		if customTitle, ok := titleMap[filename]; ok {
			humanName = customTitle
		} else {
			nameWithoutExt := strings.TrimSuffix(filename, filepath.Ext(filename))
			datePattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_`)
			cleanName := datePattern.ReplaceAllString(nameWithoutExt, "")
			humanName = strings.ReplaceAll(cleanName, "_", " ")
			humanName = strings.Title(strings.ToLower(humanName))
		}
		text := string(data)
		for len(text) > 512 {
			docs = append(docs, strings.TrimSpace(text[:512]))
			metadata = append(metadata, humanName)
			text = text[512:]
		}
		if strings.TrimSpace(text) != "" {
			docs = append(docs, strings.TrimSpace(text))
			metadata = append(metadata, humanName)
		}
		// Update manifest entry for this file
		h, sz, mod, _ := fileHash(p)
		rel, _ := filepath.Rel(cfg.docsDir, p)
		m.Files[rel] = manifestEntry{Name: rel, Size: sz, ModUnix: mod, Hash: h}
	}
	updated := &Index{Docs: docs, Metadata: metadata}
	if err := saveManifest(cfg.docsDir, m); err != nil {
		return nil, false, false, err
	}
	return updated, false, true, nil
}

func (idx *Index) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (idx *Index) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, idx)
}

// Search performs a naive substring match over all stored segments.
// It returns at most k snippets that contain the lowercase query.
func (idx *Index) Search(q string, k int) []string {
	q = strings.ToLower(q)
	var res []string
	for _, d := range idx.Docs {
		if strings.Contains(strings.ToLower(d), q) {
			res = append(res, d)
			if len(res) >= k {
				break
			}
		}
	}
	return res
}

func pushToRedis(idx *Index) error {
	ctx := context.Background()
	host := viper.GetString("REDIS_RS_HOST")
	if host == "" {
		host = viper.GetString("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := viper.GetString("REDIS_RS_PORT")
	if port == "" {
		port = viper.GetString("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	index := viper.GetString("RS_INDEX_NAME")
	if index == "" {
		index = "emb_idx"
	}
	addr := host + ":" + port
	rdb := redis.NewClient(&redis.Options{
		Addr:        addr,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    cfgpkg.RedisPoolSize(),
		PoolTimeout: cfgpkg.RedisPoolTimeout(),
	})
	if err := redisutil.EnsureIndex(ctx, rdb, index); err != nil {
		return fmt.Errorf("ensure index: %w", err)
	}
	for i, d := range idx.Docs {
		id := fmt.Sprintf("doc:%d", i)
		res := rdb.Do(ctx, "FT.ADD", index, id, 1.0, "FIELDS", "text", d)
		if err := res.Err(); err != nil {
			return fmt.Errorf("add snippet %d: %w", i, err)
		}
	}
	return nil
}

func buildWarpStore(cfg config, idx *Index) error {
	if idx == nil || len(idx.Docs) == 0 {
		return fmt.Errorf("warp build: empty index")
	}
	logger := logging.Logger.Sugar()
	logger.Infof("warp build enabled – embedding %d segments", len(idx.Docs))
	// Prefer gRPC embedder when configured; fallback to HTTP service
	embSel, errSel := embedding.SelectEmbedder()
	embeds := make([][]float32, len(idx.Docs))
	var dim int
	for i, doc := range idx.Docs {
		var f32 []float32
		if errSel == nil && embSel != nil && embSel.Embed != nil {
			vec64, err := embSel.Embed(doc)
			if err != nil {
				return fmt.Errorf("warp embed segment %d: %w", i, err)
			}
			f32 = make([]float32, len(vec64))
			for j, v := range vec64 {
				f32[j] = float32(v)
			}
		} else {
			// fallback to HTTP env embedder (legacy path)
			httpEmb := embedding.NewFromEnv()
			vec, err := httpEmb.Encode(doc)
			if err != nil {
				return fmt.Errorf("warp embed segment %d: %w", i, err)
			}
			f32 = vec
		}
		if len(f32) == 0 {
			return fmt.Errorf("warp embed segment %d returned empty vector", i)
		}
		if dim == 0 {
			dim = len(f32)
		} else if len(f32) != dim {
			return fmt.Errorf("warp embed segment %d dimension mismatch: have %d want %d", i, len(f32), dim)
		}
		embeds[i] = f32
	}
	opts := warpstore.DefaultBuildOptions(cfg.warpPath)
	opts.EnableMemvid = cfg.warpMemvid
	opts.WarmCache = cfg.warpWarm
	opts.DocMetadata = idx.Metadata
	start := time.Now()
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		cleanupWarpArtifacts(cfg.warpPath)
		return fmt.Errorf("warp build: %w", err)
	}
	if err := store.Save(); err != nil {
		cleanupWarpArtifacts(cfg.warpPath)
		return fmt.Errorf("warp save: %w", err)
	}
	elapsed := time.Since(start).Round(10 * time.Millisecond)
	logger.Infof("warp index written to %s (%d embeddings, %s)", opts.MetaPath, len(embeds), elapsed)
	if store.MemvidEnabled() {
		logger.Infof("warp memvid artefacts ready at %s", opts.VideoPath)
	} else if err := store.MemvidError(); err != nil {
		logger.Warnf("warp memvid disabled, residuals kept in-memory: %v", err)
	}
	snapshotPath := opts.MetaPath + ".latent.json"
	if err := writeLatentSnapshot(snapshotPath, embeds, elapsed); err != nil {
		logger.Warnf("latent snapshot write failed: %v", err)
	} else {
		logger.Infof("latent panel snapshot written to %s", snapshotPath)
	}
	return nil
}

func cleanupWarpArtifacts(basePath string) {
	if basePath == "" {
		return
	}
	opts := warpstore.DefaultBuildOptions(basePath)
	_ = os.Remove(opts.MetaPath)
	if opts.VideoPath != "" {
		_ = os.Remove(opts.VideoPath)
	}
	if opts.SegmentDir != "" {
		_ = os.RemoveAll(opts.SegmentDir)
	}
	if opts.IndexPath != "" {
		_ = os.Remove(opts.IndexPath)
		_ = os.Remove(opts.IndexPath + ".sha256")
	}
}

func writeLatentSnapshot(path string, embeddings [][]float32, duration time.Duration) error {
	if len(embeddings) == 0 {
		return nil
	}
	dim := len(embeddings[0])
	panel := latent.NewLatentPanel("context_builder", len(embeddings), dim)
	for i, vec := range embeddings {
		if len(vec) != dim {
			return fmt.Errorf("embedding %d dimension mismatch: got %d want %d", i, len(vec), dim)
		}
		meta := latent.PanelMeta{Source: "warp_segment", Score: 1.0, Turn: 0, ChunkID: fmt.Sprintf("segment_%d", i)}
		if err := panel.Add(vec, meta); err != nil {
			return fmt.Errorf("add latent vector %d: %w", i, err)
		}
	}
	provider := detectGPUProvider()
	energy := estimateEnergy(provider, duration)
	snapshot, err := panel.Snapshot(latent.PanelSnapshotOptions{
		Provider:     provider,
		EnergyMilliJ: energy,
	})
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func detectGPUProvider() string {
	if _, err := os.Stat("/sys/class/kgsl/kgsl-3d0"); err == nil {
		return "adreno"
	}
	if _, err := exec.LookPath("nvidia-smi"); err == nil {
		return "nvidia"
	}
	if _, err := exec.LookPath("rocm-smi"); err == nil {
		return "amd"
	}
	if _, err := exec.LookPath("amd-smi"); err == nil {
		return "amd"
	}
	return "cpu"
}

func estimateEnergy(provider string, duration time.Duration) float64 {
	switch provider {
	case "nvidia":
		if power, err := queryNvidiaPower(); err == nil && duration > 0 {
			return power * duration.Seconds() * 1000.0
		}
	}
	return 0
}

func queryNvidiaPower() (float64, error) {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return 0, err
	}
	cmd := exec.Command("nvidia-smi", "--query-gpu=power.draw", "--format=csv,noheader,nounits")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return 0, err
	}
	output := strings.TrimSpace(buf.String())
	if output == "" {
		return 0, fmt.Errorf("empty nvidia-smi power output")
	}
	fields := strings.Fields(output)
	if len(fields) == 0 {
		return 0, fmt.Errorf("unexpected nvidia-smi power output: %q", output)
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("parse power '%s': %w", fields[0], err)
	}
	return value, nil
}

func embedServiceUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	// Unwrap nested url/op/syscall errors produced by http.Client.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return true
		}
		return embedServiceUnavailable(urlErr.Err)
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		if opErr.Timeout() {
			return true
		}
		if sysErr, ok := opErr.Err.(*os.SyscallError); ok {
			switch sysErr.Err {
			case syscall.ECONNREFUSED, syscall.EHOSTUNREACH, syscall.ENETUNREACH, syscall.ETIMEDOUT:
				return true
			}
		}
		return embedServiceUnavailable(opErr.Err)
	}
	var sysErr *os.SyscallError
	if errors.As(err, &sysErr) {
		switch sysErr.Err {
		case syscall.ECONNREFUSED, syscall.EHOSTUNREACH, syscall.ENETUNREACH, syscall.ETIMEDOUT:
			return true
		}
	}
	return false
}

// main builds the index once and then blocks so the container stays alive.
// Another service can mount the generated file and reload it on demand.
func RunE() error {
	cfgpkg.Load()
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	if lock := strings.TrimSpace(viper.GetString("CTX_INGEST_LOCK")); lock != "" {
		defer func() { _ = os.Remove(lock) }()
	}

	flag.Parse()

	cfg := loadConfig()
	if *redisFlag {
		cfg.redis = true
	}
	if *warpFlag {
		cfg.buildWarp = true
	}
	// Optional incremental mode: append only new documents when CTX_INCREMENTAL=1
	var idx *Index
	var err error
	skipIngest := false
	if viper.GetString("CTX_INCREMENTAL") == "1" {
		// Try loading existing index
		existing := &Index{}
		existingLoaded := false
		if _, statErr := os.Stat(cfg.indexPath); statErr == nil {
			if loadErr := existing.Load(cfg.indexPath); loadErr == nil {
				existingLoaded = true
			} else {
				existing = nil
			}
		} else {
			existing = nil
		}
		if updated, changed, appended, incErr := buildIndexIncremental(cfg, existing); incErr == nil {
			switch {
			case changed:
				idx, err = buildIndex(cfg)
				if err != nil {
					return fmt.Errorf("build index (full): %w", err)
				}
			case appended:
				idx = updated
			default:
				idx = updated
				if existingLoaded {
					skipIngest = true
				}
			}
		} else if incErr != nil {
			idx, err = buildIndex(cfg)
			if err != nil {
				return fmt.Errorf("build index (fallback full): %w", err)
			}
		}
	}
	if idx == nil {
		idx, err = buildIndex(cfg)
		if err != nil {
			return fmt.Errorf("build index: %w", err)
		}
	}
	if skipIngest {
		logging.Logger.Sugar().Info("Context unchanged; skipping ingest")
		return nil
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		return fmt.Errorf("save index: %w", err)
	}
	logging.Logger.Sugar().Infof("Context index built with %d docs", len(idx.Docs))

	if cfg.buildWarp {
		if err := buildWarpStore(cfg, idx); err != nil {
			logger := logging.Logger.Sugar()
			if embedServiceUnavailable(err) {
				logger.Infof("warp build skipped (embedding service unavailable): %v", err)
			} else {
				logger.Warnf("warp build skipped: %v", err)
			}
		}
	}

	if cfg.redis {
		if err := pushToRedis(idx); err != nil {
			return err
		}
	}
	if viper.GetString("CTX_ONESHOT") != "1" {
		for {
			time.Sleep(time.Hour)
		}
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
