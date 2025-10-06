// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	json "github.com/goccy/go-json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

// Minimal duplication from context_builder for incremental doc discovery
type manifestEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModUnix int64  `json:"mod_unix"`
	Hash    string `json:"hash"`
}

type manifest struct {
	Files map[string]manifestEntry `json:"files"`
}

func manifestPath(docsDir string) string { return filepath.Join(docsDir, ".index_manifest.json") }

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
	if err := json.Unmarshal(b, &m); err != nil || m.Files == nil {
		return &manifest{Files: make(map[string]manifestEntry)}, nil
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

func scanNewDocFiles(docsDir string, m *manifest) (paths []string, changed bool, err error) {
	err = filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		switch ext {
		case ".mp4", ".avi", ".mov", ".jpg", ".jpeg", ".png", ".gif":
			return nil
		}
		base := filepath.Base(p)
		if base == "document_titles.json" || base == ".index_manifest.json" {
			return nil
		}
		h, sz, mod, err := fileHash(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(docsDir, p)
		prev, ok := m.Files[rel]
		if !ok {
			paths = append(paths, p)
			return nil
		}
		if prev.Hash != h || prev.Size != sz || prev.ModUnix != mod {
			changed = true
		}
		return nil
	})
	return
}

func chunkFileHumanName(filename string, titleMap map[string]string) string {
	if custom, ok := titleMap[filename]; ok {
		return custom
	}
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	datePattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_`)
	clean := datePattern.ReplaceAllString(name, "")
	return strings.Title(strings.ToLower(strings.ReplaceAll(clean, "_", " ")))
}

func loadTitleMapping(docsDir string) map[string]string {
	mappingPath := filepath.Join(docsDir, "document_titles.json")
	data, err := os.ReadFile(mappingPath)
	if err != nil {
		return map[string]string{}
	}
	var mapping map[string]string
	if err := json.Unmarshal(data, &mapping); err != nil {
		return map[string]string{}
	}
	filtered := make(map[string]string)
	for k, v := range mapping {
		if !strings.HasPrefix(k, "_") {
			filtered[k] = v
		}
	}
	return filtered
}

func embedNewChunks(docsDir string, paths []string) (embeds [][]float32, names []string, err error) {
	// Select embedder
	embSel, errSel := embedding.SelectEmbedder()
	var httpEmb *embedding.Service
	if errSel != nil || embSel == nil || embSel.Embed == nil {
		httpEmb = embedding.NewFromEnv()
	}
	titleMap := loadTitleMapping(docsDir)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		filename := filepath.Base(p)
		human := chunkFileHumanName(filename, titleMap)
		text := string(data)
		for len(text) > 512 {
			chunk := strings.TrimSpace(text[:512])
			if chunk != "" {
				var vec []float32
				if embSel != nil && embSel.Embed != nil {
					v64, err := embSel.Embed(chunk)
					if err != nil {
						return nil, nil, fmt.Errorf("embed: %w", err)
					}
					vec = make([]float32, len(v64))
					for i, v := range v64 {
						vec[i] = float32(v)
					}
				} else {
					v, err := httpEmb.Encode(chunk)
					if err != nil {
						return nil, nil, fmt.Errorf("embed: %w", err)
					}
					vec = v
				}
				embeds = append(embeds, vec)
				names = append(names, human)
			}
			text = text[512:]
		}
		rest := strings.TrimSpace(text)
		if rest != "" {
			var vec []float32
			if embSel != nil && embSel.Embed != nil {
				v64, err := embSel.Embed(rest)
				if err != nil {
					return nil, nil, fmt.Errorf("embed: %w", err)
				}
				vec = make([]float32, len(v64))
				for i, v := range v64 {
					vec[i] = float32(v)
				}
			} else {
				v, err := httpEmb.Encode(rest)
				if err != nil {
					return nil, nil, fmt.Errorf("embed: %w", err)
				}
				vec = v
			}
			embeds = append(embeds, vec)
			names = append(names, human)
		}
	}
	return embeds, names, nil
}

func run() error {
	if err := cfgpkg.LoadAll(); err != nil {
		return err
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return err
	}
	defer logging.Shutdown()

	var docsDir string
	var rebuild bool
	var dryRun bool
	flag.StringVar(&docsDir, "docs", cfgpkg.CTXDocDir(), "documents directory (CTX_DOC_DIR)")
	flag.BoolVar(&rebuild, "rebuild-warp", false, "rebuild Warp store with new vectors (heavier)")
	flag.BoolVar(&dryRun, "dry-run", false, "scan and show summary, do not write")
	flag.Parse()
	if !rebuild && cfgpkg.GetBoolWithFallback("WARP_INGEST_REBUILD", false) {
		rebuild = true
	}

	metaPath := cfgpkg.WarpMetadataPath()
	if metaPath == "" {
		return fmt.Errorf("WARP_STORE_PATH/WARP_PATH not resolved")
	}
	store, err := warpstore.Load(metaPath)
	if err != nil {
		return fmt.Errorf("load warp store: %w", err)
	}

	m, err := loadManifest(docsDir)
	if err != nil {
		return err
	}
	paths, changed, err := scanNewDocFiles(docsDir, m)
	if err != nil {
		return err
	}
	if len(paths) == 0 && !changed {
		fmt.Println("No new documents found. Nothing to ingest.")
		return nil
	}
	if changed {
		return fmt.Errorf("detected modified documents; run a full context rebuild before warp ingestion")
	}
	embedsNew, namesNew, err := embedNewChunks(docsDir, paths)
	if err != nil {
		return err
	}
	if len(embedsNew) == 0 {
		fmt.Println("No new chunks produced. Nothing to ingest.")
		return nil
	}

	// Validate dims with existing
	baseVec := store.Decode(0)
	if len(baseVec) == 0 {
		return fmt.Errorf("existing store decode returned empty vector")
	}
	dims := len(baseVec)
	for i, v := range embedsNew {
		if len(v) != dims {
			return fmt.Errorf("dimension mismatch for new chunk %d: got %d want %d", i, len(v), dims)
		}
	}

	fmt.Printf("Found %d new docs → %d new chunks; rebuild=%v\n", len(paths), len(embedsNew), rebuild)
	if dryRun || !rebuild {
		fmt.Println("Dry run or rebuild disabled. Exiting without writing.")
		return nil
	}

	// Rebuild store with decoded existing + new vectors
	// Index size is not exported; infer by decoding sequentially
	// We cannot access unexported fields; use a loop until Decode returns nil
	var embedsExisting [][]float32
	for id := 0; ; id++ {
		vec := store.Decode(id)
		if vec == nil || len(vec) == 0 {
			break
		}
		embedsExisting = append(embedsExisting, vec)
	}
	allEmbeds := make([][]float32, 0, len(embedsExisting)+len(embedsNew))
	allEmbeds = append(allEmbeds, embedsExisting...)
	allEmbeds = append(allEmbeds, embedsNew...)

	// Build metadata: existing + new
	var meta []string
	for id := range embedsExisting {
		meta = append(meta, store.GetMetadata(id))
	}
	meta = append(meta, namesNew...)

	opts := warpstore.DefaultBuildOptions(metaPath)
	opts.DocMetadata = meta
	// Respect env toggles for PQ/IVF/memvid via DefaultBuildOptions
	rebuilt, err := warpstore.BuildWithOptions(opts, allEmbeds)
	if err != nil {
		return fmt.Errorf("warp rebuild: %w", err)
	}
	if err := rebuilt.Save(); err != nil {
		return fmt.Errorf("warp save: %w", err)
	}

	// Mark files as processed in manifest
	for _, p := range paths {
		h, sz, mod, _ := fileHash(p)
		rel, _ := filepath.Rel(docsDir, p)
		m.Files[rel] = manifestEntry{Name: rel, Size: sz, ModUnix: mod, Hash: h}
	}
	_ = saveManifest(docsDir, m)

	fmt.Printf("Warp store rebuilt: +%d chunks (total %d) → %s\n", len(embedsNew), len(allEmbeds), metaPath)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
