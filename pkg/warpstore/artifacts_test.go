// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArtifactPaths(t *testing.T) {
	tmpDir := t.TempDir()
	docsDir := filepath.Join(tmpDir, "docs")
	indexPath := filepath.Join(docsDir, "index.json")
	warpPath := filepath.Join(docsDir, "warp.gob")

	opts := DefaultBuildOptions(warpPath)
	artifacts := ArtifactPaths(docsDir, indexPath, opts)

	// Verify expected artifacts are included
	expected := []string{
		"index.json",
		".index_manifest.json",
		"document_titles.json",
		"warp.gob",
		"warp.gob.bak",
		"warp.gob.latent.json",
		"warp.warp.mp4",
		"warp.warp.mp4.sha256",
		"warp.warp.mp4.bak",
		"warp.warp.y.bin",
		"warp.warp.y.bin.sha256",
		"warp_warp_segments",
	}

	found := make(map[string]bool)
	for _, artifact := range artifacts {
		found[artifact] = true
	}

	for _, exp := range expected {
		if !found[exp] {
			t.Errorf("Expected artifact %q not found in list", exp)
		}
	}

	// Verify no unexpected artifacts (len should match)
	if len(artifacts) != len(expected) {
		t.Errorf("Unexpected number of artifacts: got %d, want %d", len(artifacts), len(expected))
		t.Logf("Got artifacts: %v", artifacts)
	}
}

func TestArtifactPathsWithRawVectors(t *testing.T) {
	tmpDir := t.TempDir()
	docsDir := filepath.Join(tmpDir, "docs")
	indexPath := filepath.Join(docsDir, "index.json")
	warpPath := filepath.Join(docsDir, "warp.gob")

	opts := DefaultBuildOptions(warpPath)
	opts.EnableRawVectors = true
	artifacts := ArtifactPaths(docsDir, indexPath, opts)

	// Verify raw vectors are included when enabled
	found := false
	for _, artifact := range artifacts {
		if artifact == "warp.warp.raw" || artifact == "warp.warp.raw.sha256" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Expected raw vector artifacts when EnableRawVectors=true")
	}
}

func TestShouldIgnorePath(t *testing.T) {
	artifacts := []string{
		"index.json",
		"warp.gob",
		"warp_segments",
	}

	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"exact match", "index.json", true},
		{"prefix match directory", "warp_segments/frame001.nv12", true},
		{"prefix match file", "warp.gob.bak", false}, // Not in artifacts list
		{"source file", "guide.md", false},
		{"nested source", "guides/setup.md", false},
		{"warp artefact", "warp.gob", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ShouldIgnorePath(tt.path, artifacts)
			if result != tt.expected {
				t.Errorf("ShouldIgnorePath(%q) = %v, want %v", tt.path, result, tt.expected)
			}
		})
	}
}

func TestCleanupArtifacts(t *testing.T) {
	tmpDir := t.TempDir()
	warpPath := filepath.Join(tmpDir, "warp.gob")

	opts := DefaultBuildOptions(warpPath)

	// Create some test artefacts
	testFiles := []string{
		opts.MetaPath,
		opts.MetaPath + ".bak",
		opts.MetaPath + ".latent.json",
		opts.VideoPath,
		opts.VideoPath + ".sha256",
		opts.IndexPath,
		opts.IndexPath + ".sha256",
	}

	for _, f := range testFiles {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatalf("Failed to create directory for %s: %v", f, err)
		}
		if err := os.WriteFile(f, []byte("test"), 0o644); err != nil {
			t.Fatalf("Failed to create test file %s: %v", f, err)
		}
	}

	// Create segment directory with files
	if err := os.MkdirAll(opts.SegmentDir, 0o755); err != nil {
		t.Fatalf("Failed to create segment directory: %v", err)
	}
	testSegment := filepath.Join(opts.SegmentDir, "frame001.nv12")
	if err := os.WriteFile(testSegment, []byte("frame"), 0o644); err != nil {
		t.Fatalf("Failed to create test segment: %v", err)
	}

	// Run cleanup
	CleanupArtifacts(opts)

	// Verify files are removed
	for _, f := range testFiles {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("Expected file %s to be removed, but it still exists", f)
		}
	}

	// Verify segment directory is removed
	if _, err := os.Stat(opts.SegmentDir); !os.IsNotExist(err) {
		t.Errorf("Expected segment directory to be removed, but it still exists")
	}
}

func TestArtifactPathsExcludesOutsideDocsDir(t *testing.T) {
	tmpDir := t.TempDir()
	docsDir := filepath.Join(tmpDir, "docs")
	outsideIndex := filepath.Join(tmpDir, "external", "index.json")
	warpPath := filepath.Join(docsDir, "warp.gob")

	opts := DefaultBuildOptions(warpPath)
	artifacts := ArtifactPaths(docsDir, outsideIndex, opts)

	// Verify outsideIndex is NOT included (path outside docsDir)
	for _, artifact := range artifacts {
		if filepath.IsAbs(artifact) || filepath.Clean(artifact) == filepath.Clean(outsideIndex) {
			t.Errorf("Expected artifact paths to be relative to docsDir, got: %q", artifact)
		}
	}
}
