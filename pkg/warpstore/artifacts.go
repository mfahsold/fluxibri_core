// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"os"
	"path/filepath"
	"strings"
)

// ArtifactPaths returns all file paths that should be ignored during
// document scanning to prevent including generated Warp artefacts.
// This centralizes the ignore logic used by context_builder and other
// components that need to distinguish source documents from build outputs.
//
// The function returns relative paths (slash-separated) that can be used
// with filepath.Match or prefix matching. All paths are relative to docsDir.
//
// Parameters:
//   - docsDir: The root directory containing source documents
//   - indexPath: Path to the JSON context index (if applicable)
//   - opts: Warp build options containing artefact paths
//
// Returns a slice of relative paths (slash-separated) to ignore.
func ArtifactPaths(docsDir, indexPath string, opts BuildOptions) []string {
	var artifacts []string

	// Helper to convert absolute path to relative slash-separated path
	addPath := func(p string) {
		if p == "" {
			return
		}
		if rel, err := filepath.Rel(docsDir, p); err == nil && !strings.HasPrefix(rel, "..") {
			artifacts = append(artifacts, filepath.ToSlash(rel))
		}
	}

	// Add context index if present
	addPath(indexPath)

	// Add manifest file (always in docsDir)
	artifacts = append(artifacts, ".index_manifest.json")

	// Add title mapping file (always in docsDir)
	artifacts = append(artifacts, "document_titles.json")

	// Add Warp metadata and backups
	addPath(opts.MetaPath)
	addPath(opts.MetaPath + ".bak")
	addPath(opts.MetaPath + ".latent.json")

	// Add video artefacts (MP4 residuals)
	addPath(opts.VideoPath)
	addPath(opts.VideoPath + ".sha256")
	addPath(opts.VideoPath + ".bak")

	// Add Y-channel index and checksums
	addPath(opts.IndexPath)
	addPath(opts.IndexPath + ".sha256")

	// Add segment directory (NV12 frames)
	addPath(opts.SegmentDir)

	// Add raw vectors if enabled
	if opts.EnableRawVectors && opts.RawVectorsPath != "" {
		addPath(opts.RawVectorsPath)
		addPath(opts.RawVectorsPath + ".sha256")
	}

	return artifacts
}

// ShouldIgnorePath checks if a given relative path should be ignored
// based on the artifact list. Handles both exact matches and directory
// prefixes (e.g., "foo_warp_segments/frame001.nv12").
//
// Parameters:
//   - relPath: Relative path to check (slash-separated)
//   - artifacts: List of artifact paths from ArtifactPaths()
//
// Returns true if the path should be ignored.
func ShouldIgnorePath(relPath string, artifacts []string) bool {
	relSlash := filepath.ToSlash(relPath)
	for _, skip := range artifacts {
		if relSlash == skip || strings.HasPrefix(relSlash, skip+"/") {
			return true
		}
	}
	return false
}

// CleanupArtifacts removes all Warp artefacts for a given base path.
// This is useful when a build fails and partial artefacts need cleanup.
//
// Parameters:
//   - opts: Build options containing paths to clean
func CleanupArtifacts(opts BuildOptions) {
	if opts.MetaPath != "" {
		_ = os.Remove(opts.MetaPath)
		_ = os.Remove(opts.MetaPath + ".bak")
		_ = os.Remove(opts.MetaPath + ".latent.json")
	}
	if opts.VideoPath != "" {
		_ = os.Remove(opts.VideoPath)
		_ = os.Remove(opts.VideoPath + ".sha256")
		_ = os.Remove(opts.VideoPath + ".bak")
	}
	if opts.IndexPath != "" {
		_ = os.Remove(opts.IndexPath)
		_ = os.Remove(opts.IndexPath + ".sha256")
	}
	if opts.SegmentDir != "" {
		_ = os.RemoveAll(opts.SegmentDir)
	}
	if opts.EnableRawVectors && opts.RawVectorsPath != "" {
		_ = os.Remove(opts.RawVectorsPath)
		_ = os.Remove(opts.RawVectorsPath + ".sha256")
	}
}
