// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// WarpArchive persists snippets in a memvid-backed shard so the Warp-Core
// ingestion pipeline can reuse them across turns. It stores snippet metadata in
// a manifest and materialises plain-text segments under dataDir before
// rebuilding the MP4 index via memvid.
type WarpArchive struct {
	mu           sync.Mutex
	store        *memvid.Store
	manifestPath string
	dataDir      string
	videoPath    string
	entries      []storedEntry
	index        map[string]int
	ttl          time.Duration
	maxDocs      int
	clock        func() time.Time
}

type storedEntry struct {
	ID          string    `json:"id"`
	Query       string    `json:"query"`
	Snippet     string    `json:"snippet"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Provider    string    `json:"provider"`
	Tier        string    `json:"tier"`
	Retrieved   time.Time `json:"retrieved"`
	Score       float32   `json:"score"`
	SiteName    string    `json:"site_name,omitempty"`
	Authors     []string  `json:"authors,omitempty"`
	PublishedAt string    `json:"published_at,omitempty"`
}

type warpManifest struct {
	Version int           `json:"version"`
	Entries []storedEntry `json:"entries"`
}

const (
	manifestVersion  = 1
	contextMarker    = "[context-id:"
	markerClose      = "]"
	payloadSeparator = "\n\n"
)

// NewWarpArchive initialises a memvid-backed archive rooted at basePath. When
// basePath is empty or ffmpeg is unavailable the constructor returns nil.
func NewWarpArchive(basePath string, ttl time.Duration, maxDocs int) (*WarpArchive, error) {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return nil, nil
	}
	dataDir := basePath + "_segments"
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	store := memvid.NewStore(dataDir, basePath)
	a := &WarpArchive{
		store:        store,
		manifestPath: basePath + ".manifest.json",
		dataDir:      dataDir,
		videoPath:    basePath,
		ttl:          ttl,
		maxDocs:      maxDocs,
		clock:        time.Now,
		index:        make(map[string]int),
	}
	if err := a.loadManifest(); err != nil {
		return nil, err
	}
	if len(a.entries) > 0 {
		// Ensure the memvid index exists; rebuild when missing.
		if _, err := os.Stat(basePath); err != nil {
			if rebuildErr := a.persistLocked(); rebuildErr != nil {
				return nil, rebuildErr
			}
		} else if !store.Loaded() {
			_ = store.Load()
		}
	}
	return a, nil
}

// Store writes snippets from the supplied context pack into the archive.
func (a *WarpArchive) Store(_ context.Context, query string, pack webresearch.ContextPack) error {
	if a == nil || a.store == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	now := a.clock().UTC()
	changed := false
	tier := strings.TrimSpace(pack.Notes["tier"])
	provider := strings.TrimSpace(pack.Provider)
	for i, sn := range pack.Snippets {
		snippetText := strings.TrimSpace(sn.Text)
		if snippetText == "" {
			continue
		}
		id := snippetID(sn.SourceURL, snippetText)
		entry := storedEntry{
			ID:        id,
			Query:     query,
			Snippet:   snippetText,
			Title:     strings.TrimSpace(sn.Title),
			URL:       strings.TrimSpace(sn.SourceURL),
			Provider:  provider,
			Tier:      tier,
			Retrieved: now,
			Score:     sn.Score,
		}
		if i < len(pack.Citations) {
			cite := pack.Citations[i]
			entry.SiteName = strings.TrimSpace(cite.SiteName)
			entry.Authors = append([]string(nil), cite.Authors...)
			if cite.PublishedAt != nil {
				entry.PublishedAt = cite.PublishedAt.UTC().Format(time.RFC3339)
			}
			if entry.Title == "" {
				entry.Title = strings.TrimSpace(cite.Title)
			}
			if entry.URL == "" {
				entry.URL = strings.TrimSpace(cite.URL)
			}
		}
		if entry.Title == "" {
			entry.Title = entry.URL
		}
		if a.addOrUpdateEntry(entry) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if a.prune(now) {
		changed = true
	}
	if !changed {
		return nil
	}
	return a.persistLocked()
}

// Search queries the memvid index for matching snippets.
func (a *WarpArchive) Search(_ context.Context, query string, limit int) ([]webresearch.Document, error) {
	if a == nil || a.store == nil {
		return nil, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.entries) == 0 {
		return nil, nil
	}
	if !a.store.Loaded() {
		if err := a.store.Load(); err != nil {
			return nil, err
		}
	}
	if limit <= 0 {
		limit = 6
	}
	raw := a.store.Search(query, limit*2)
	if len(raw) == 0 {
		return nil, nil
	}
	docs := make([]webresearch.Document, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, segment := range raw {
		id, _ := extractID(segment)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		entry, ok := a.lookup(id)
		if !ok {
			continue
		}
		seen[id] = struct{}{}
		doc := webresearch.Document{
			URL:       entry.URL,
			Canonical: entry.URL,
			Title:     entry.Title,
			Excerpt:   entry.Snippet,
			Content:   entry.Snippet,
			SiteName:  entry.SiteName,
			Meta: map[string]string{
				"provider":  entry.Provider,
				"tier":      entry.Tier,
				"retrieved": entry.Retrieved.Format(time.RFC3339),
				"cache":     "warp",
			},
		}
		if entry.PublishedAt != "" {
			if ts, err := time.Parse(time.RFC3339, entry.PublishedAt); err == nil {
				doc.PublishedAt = &ts
			}
		}
		docs = append(docs, doc)
		if len(docs) == limit {
			break
		}
	}
	return docs, nil
}

func (a *WarpArchive) addOrUpdateEntry(entry storedEntry) bool {
	if existingIdx, ok := a.index[entry.ID]; ok {
		current := a.entries[existingIdx]
		// Refresh metadata without losing historical fields unless re-supplied.
		current.Retrieved = entry.Retrieved
		current.Query = entry.Query
		if entry.Snippet != "" {
			current.Snippet = entry.Snippet
		}
		if entry.Title != "" {
			current.Title = entry.Title
		}
		if entry.URL != "" {
			current.URL = entry.URL
		}
		if entry.Provider != "" {
			current.Provider = entry.Provider
		}
		if entry.Tier != "" {
			current.Tier = entry.Tier
		}
		if entry.SiteName != "" {
			current.SiteName = entry.SiteName
		}
		if len(entry.Authors) > 0 {
			current.Authors = append([]string(nil), entry.Authors...)
		}
		if entry.PublishedAt != "" {
			current.PublishedAt = entry.PublishedAt
		}
		current.Score = entry.Score
		a.entries[existingIdx] = current
		return true
	}
	a.entries = append(a.entries, entry)
	a.index[entry.ID] = len(a.entries) - 1
	return true
}

func (a *WarpArchive) prune(now time.Time) bool {
	changed := false
	if a.ttl > 0 {
		cutoff := now.Add(-a.ttl)
		filtered := a.entries[:0]
		for _, e := range a.entries {
			if e.Retrieved.Before(cutoff) {
				delete(a.index, e.ID)
				changed = true
				continue
			}
			filtered = append(filtered, e)
		}
		a.entries = filtered
	}
	if a.maxDocs > 0 && len(a.entries) > a.maxDocs {
		sort.SliceStable(a.entries, func(i, j int) bool {
			return a.entries[i].Retrieved.After(a.entries[j].Retrieved)
		})
		trimmed := a.entries[:a.maxDocs]
		for _, e := range a.entries[a.maxDocs:] {
			delete(a.index, e.ID)
		}
		a.entries = append([]storedEntry(nil), trimmed...)
		changed = true
	}
	// rebuild index positions after pruning/sorting
	if changed {
		for idx, e := range a.entries {
			a.index[e.ID] = idx
		}
	}
	return changed
}

func (a *WarpArchive) persistLocked() error {
	if err := os.MkdirAll(a.dataDir, 0o755); err != nil {
		return fmt.Errorf("failed to create archive data directory %q: %w", a.dataDir, err)
	}
	// Clean previous files.
	if err := cleanupSegments(a.dataDir); err != nil {
		return fmt.Errorf("failed to clean archive segments in %q: %w", a.dataDir, err)
	}
	if len(a.entries) == 0 {
		_ = os.Remove(a.videoPath)
		return a.saveManifest()
	}
	sort.SliceStable(a.entries, func(i, j int) bool {
		return a.entries[i].Retrieved.After(a.entries[j].Retrieved)
	})
	for idx, entry := range a.entries {
		filename := fmt.Sprintf("%06d_%s.txt", idx, entry.ID)
		payload := buildPayload(entry.Snippet, entry.ID)
		if err := os.WriteFile(filepath.Join(a.dataDir, filename), []byte(payload), 0o644); err != nil {
			return fmt.Errorf("failed to write archive segment %q: %w", filename, err)
		}
	}
	// Rebuild memvid store from current segments.
	if err := a.store.Build(); err != nil {
		return fmt.Errorf("failed to rebuild memvid store: %w", err)
	}
	return a.saveManifest()
}

func (a *WarpArchive) saveManifest() error {
	manifest := warpManifest{Version: manifestVersion, Entries: a.entries}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal warp archive manifest: %w", err)
	}
	return os.WriteFile(a.manifestPath, data, 0o644)
}

func (a *WarpArchive) loadManifest() error {
	data, err := os.ReadFile(a.manifestPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read warp archive manifest %q: %w", a.manifestPath, err)
	}
	var manifest warpManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("failed to unmarshal warp archive manifest: %w", err)
	}
	if manifest.Version != manifestVersion {
		return fmt.Errorf("warparchive: manifest version %d unsupported", manifest.Version)
	}
	a.entries = make([]storedEntry, len(manifest.Entries))
	copy(a.entries, manifest.Entries)
	a.index = make(map[string]int, len(a.entries))
	for idx, entry := range a.entries {
		a.index[entry.ID] = idx
	}
	return nil
}

func (a *WarpArchive) lookup(id string) (storedEntry, bool) {
	idx, ok := a.index[id]
	if !ok || idx >= len(a.entries) {
		return storedEntry{}, false
	}
	return a.entries[idx], true
}

func cleanupSegments(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read archive directory %q: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			return fmt.Errorf("failed to remove archive segment %q: %w", entry.Name(), err)
		}
	}
	return nil
}

func buildPayload(snippet, id string) string {
	marker := contextMarker + id + markerClose
	if strings.Contains(snippet, marker) {
		return snippet
	}
	return snippet + payloadSeparator + marker
}

func extractID(segment string) (string, string) {
	idx := strings.LastIndex(segment, contextMarker)
	if idx == -1 {
		return "", strings.TrimSpace(segment)
	}
	start := idx + len(contextMarker)
	end := strings.Index(segment[start:], markerClose)
	if end == -1 {
		return "", strings.TrimSpace(segment)
	}
	id := segment[start : start+end]
	text := strings.TrimSpace(segment[:idx])
	if text == "" {
		text = strings.TrimSpace(segment)
	}
	return strings.TrimSpace(id), text
}

func snippetID(url, snippet string) string {
	h := sha1.New()
	_, _ = h.Write([]byte(strings.TrimSpace(url)))
	_, _ = h.Write([]byte("\n"))
	_, _ = h.Write([]byte(strings.TrimSpace(snippet)))
	return hex.EncodeToString(h.Sum(nil))
}

var _ webresearch.Archive = (*WarpArchive)(nil)
