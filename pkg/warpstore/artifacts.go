// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore provides high-performance vector indexing and storage for Fluxibri Core.
//
// This package implements Warp-Core, a specialized vector database optimized for
// document retrieval and similarity search. It uses SIMD-accelerated indexing,
// GPU-accelerated operations, and advanced compression techniques to deliver
// sub-second similarity search at scale.
//
// # Key Features
//
//   - SIMD-Optimized Indexing: Hardware-accelerated vector indexing using CPU intrinsics
//   - GPU Acceleration: CUDA/OpenCL support for large-scale similarity computation
//   - Advanced Compression: Product quantization and OPQ for memory-efficient storage
//   - Real-time Updates: Incremental index updates without full rebuilds
//   - Multi-modal Storage: Support for text, image, and mixed embeddings
//   - Energy-Aware Operation: Power consumption optimization for inference workloads
//
// # Architecture
//
// Warp-Core implements a multi-layered architecture:
//   - Index Layer: Hierarchical navigable small world (HNSW) graphs
//   - Quantization Layer: Product quantization with optimized codebooks
//   - Storage Layer: Memory-mapped files with zero-copy access
//   - Cache Layer: GPU memory management with prefetching
//
// # Performance Characteristics
//
//   - Index Build: 100K vectors in <30s on modern hardware
//   - Query Latency: <10ms for 100K vector searches
//   - Memory Usage: 50-80% reduction via quantization
//   - Throughput: 1000+ QPS on single GPU node
//   - Scalability: Linear scaling across multiple GPUs
//
// # Configuration
//
// Key configuration options:
//   - WARP_PQ_M: Product quantization parameter M (16-64)
//   - WARP_PQ_K: Product quantization parameter K (256-1024)
//   - WARP_PQ_OPQ: Enable optimized product quantization
//   - WARP_QUANTIZE: Quantization algorithm ("auto", "pq", "opq")
//   - WARP_EMBED_ENDPOINT: Embedding service endpoint
//
// # Usage
//
//	// Create new Warp index
//	store := warpstore.NewStore("docs/index.warp.gob")
//
//	// Add documents with embeddings
//	err := store.AddDocument(ctx, "doc1", text, embedding)
//
//	// Search for similar documents
//	results, err := store.Search(ctx, queryEmbedding, 10)
//
//	// Save index to disk
//	err = store.Save()
//
// # Integration
//
// Warp-Core integrates with:
//   - Embedding services for vector computation
//   - Retrieval pipeline for document search
//   - Caching layer for performance optimization
//   - Metrics collection for performance monitoring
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
