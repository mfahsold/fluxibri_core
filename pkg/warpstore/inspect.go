// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
)

// Stats summarises the key layout details of a Warp-Core store without loading
// the full index into memory. It is safe to call in dashboards and health probes
// where a lightweight inspection is preferred over full retrieval readiness.
type Stats struct {
	MetaPath       string
	VideoPath      string
	SegmentDir     string
	IndexPath      string
	DocumentCount  int
	YIndexMode     string
	YIndexNList    int
	YIndexNProbe   int
	YIndexMaxErr   int
	YIndexWindow   int
	YIndexAdaptive bool
	UsesMemvid     bool
	CandidateBoost int
	ResidualCodec  string
}

// Inspect reads the on-disk metadata for the Warp store found at path and
// returns a Stats summary. It mirrors the initial portion of Load but avoids
// allocating large structures so it can be used in diagnostics and TUIs.
func Inspect(path string) (*Stats, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var ds diskStore
	if err := gob.NewDecoder(f).Decode(&ds); err != nil {
		return nil, err
	}
	stats := &Stats{
		MetaPath:       path,
		VideoPath:      ds.Video,
		SegmentDir:     ds.Segments,
		IndexPath:      ds.IndexSnapshot,
		DocumentCount:  ds.Count,
		YIndexMode:     ds.YIndexMode,
		YIndexNList:    ds.YIndexNList,
		YIndexNProbe:   ds.YIndexNProbe,
		YIndexMaxErr:   ds.YIndexMaxErr,
		YIndexWindow:   ds.YIndexWindow,
		YIndexAdaptive: ds.YIndexAdaptive,
		UsesMemvid:     ds.UseMemvid,
		CandidateBoost: ds.CandidateInflate,
		ResidualCodec:  ds.ResidualCodec,
	}
	return stats, nil
}

// DerivedPaths returns the auxilliary artefact locations (memvid, segments,
// Y-index) for a Warp store, normalising relative paths against the metadata
// location when possible. It mirrors DefaultBuildOptions without needing the
// original build path.
func DerivedPaths(metaPath string) (video, segments, index string) {
	if strings.TrimSpace(metaPath) == "" {
		return "", "", ""
	}
	base := strings.TrimSuffix(metaPath, filepath.Ext(metaPath))
	if base == "" {
		base = metaPath
	}
	return base + ".warp.mp4", base + "_warp_segments", base + ".warp.y.bin"
}
