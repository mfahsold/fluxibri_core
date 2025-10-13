---
title: "Warp Artifact Management"
summary: Centralized handling of Warp-Core build artifacts across components
updated: 2025-10-13
---

## Overview

Warp-Core generates multiple build artifacts during index construction:
- Metadata files (`.warp.gob`, backups, latent snapshots)
- Video residuals (`.warp.mp4` for GPU decode)
- Y-channel indices (`.warp.y.bin` for fast search)
- Segment directories (NV12 frame storage)
- Raw vectors (optional exact similarity fallback)
- Checksums (`.sha256` integrity verification)

When scanning document directories for incremental updates, these generated artifacts must be excluded to avoid treating them as source documents.

## Centralized API

The `pkg/warpstore` package provides centralized artifact management to prevent scattered implementations across the codebase.

### Core Functions

```go
// Get all artifact paths relative to docsDir
artifacts := warpstore.ArtifactPaths(docsDir, indexPath, opts)

// Check if a path should be ignored
if warpstore.ShouldIgnorePath(relPath, artifacts) {
    // Skip this file during document scanning
}

// Clean up artifacts after failed build
warpstore.CleanupArtifacts(opts)
```

### Artifact List

The `ArtifactPaths()` function returns relative paths (slash-separated) for:

1. **Context Index**: `index.json` (if provided)
2. **Manifest**: `.index_manifest.json` (incremental state)
3. **Title Mapping**: `document_titles.json` (custom titles)
4. **Warp Metadata**: `warp.gob`, `warp.gob.bak`, `warp.gob.latent.json`
5. **Video Residuals**: `warp.warp.mp4`, `warp.warp.mp4.sha256`, `warp.warp.mp4.bak`
6. **Y-Channel Index**: `warp.warp.y.bin`, `warp.warp.y.bin.sha256`
7. **Segments**: `warp_warp_segments/` (entire directory)
8. **Raw Vectors** (if enabled): `warp.warp.raw`, `warp.warp.raw.sha256`

## Usage Examples

### Document Scanner (context_builder)

```go
func buildIndexIncremental(cfg config, existing *Index) (*Index, bool, bool, error) {
    m, err := loadManifest(cfg.docsDir)
    if err != nil {
        return nil, false, false, err
    }
    
    // Use centralized artifact logic
    opts := warpstore.DefaultBuildOptions(cfg.warpPath)
    artifactPaths := warpstore.ArtifactPaths(cfg.docsDir, cfg.indexPath, opts)
    ignore := make(map[string]struct{}, len(artifactPaths))
    for _, path := range artifactPaths {
        ignore[path] = struct{}{}
    }
    
    newPaths, changed, err := scanNewDocFiles(cfg.docsDir, m, ignore)
    // ... continue processing
}
```

### File Walker with Filtering

```go
err := filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, walkErr error) error {
    if walkErr != nil || d.IsDir() {
        return nil
    }
    
    rel, _ := filepath.Rel(docsDir, p)
    if warpstore.ShouldIgnorePath(rel, artifacts) {
        return nil // Skip generated artifacts
    }
    
    // Process source document
    return processDocument(p)
})
```

### Cleanup After Failed Build

```go
func buildWarpStore(cfg config, idx *Index) error {
    opts := warpstore.DefaultBuildOptions(cfg.warpPath)
    store, err := warpstore.BuildWithOptions(opts, embeds)
    if err != nil {
        warpstore.CleanupArtifacts(opts) // Remove partial artifacts
        return fmt.Errorf("warp build: %w", err)
    }
    return store.Save()
}
```

## Implementation Details

### Path Normalization

All artifact paths are:
- **Relative** to `docsDir` (not absolute)
- **Slash-separated** (platform-independent)
- **Filtered** to exclude paths outside `docsDir` (prevents `../` escapes)

### Directory Prefix Matching

`ShouldIgnorePath()` handles both:
- Exact matches: `warp.gob` == `warp.gob`
- Prefix matches: `warp_segments/frame001.nv12` starts with `warp_segments/`

This ensures all files within a segment directory are ignored without explicit enumeration.

### Raw Vectors (Optional)

Raw vector artifacts are only included when:
```go
opts.EnableRawVectors == true && opts.RawVectorsPath != ""
```

This prevents unnecessary paths when exact fallback is disabled.

## Migration Checklist

When migrating code to use centralized artifact management:

1. **Replace inline path construction** with `warpstore.ArtifactPaths()`
2. **Remove hardcoded artifact lists** (e.g., manual `.warp.gob`, `.warp.mp4` arrays)
3. **Use `ShouldIgnorePath()`** for filtering instead of custom logic
4. **Replace cleanup code** with `warpstore.CleanupArtifacts()`
5. **Add tests** to verify integration (see `pkg/warpstore/artifacts_test.go`)

### Before (Scattered Implementation)

```go
ignore := make(map[string]struct{})
addIgnorePath := func(p string) {
    // Manual relative path conversion
}
addIgnorePath(cfg.indexPath)
addIgnorePath(opts.MetaPath)
addIgnorePath(opts.MetaPath + ".bak")
addIgnorePath(opts.VideoPath)
// ... 10+ lines of hardcoded paths
```

### After (Centralized)

```go
artifacts := warpstore.ArtifactPaths(cfg.docsDir, cfg.indexPath, opts)
ignore := make(map[string]struct{}, len(artifacts))
for _, path := range artifacts {
    ignore[path] = struct{}{}
}
```

## Testing

Test coverage includes:
- **Artifact enumeration** (`TestArtifactPaths`)
- **Raw vector conditionals** (`TestArtifactPathsWithRawVectors`)
- **Path filtering logic** (`TestShouldIgnorePath`)
- **Cleanup operations** (`TestCleanupArtifacts`)
- **Path escaping** (`TestArtifactPathsExcludesOutsideDocsDir`)

Run tests:
```bash
go test -v ./pkg/warpstore -run TestArtifact
go test -v ./cmd/context_builder
```

## Benefits

1. **Single Source of Truth**: Artifact paths defined once in `pkg/warpstore`
2. **Consistency**: All components use identical ignore logic
3. **Maintainability**: New artifacts added in one place
4. **Testability**: Centralized logic easier to validate
5. **Safety**: Path escaping prevents `.env.local`-style issues

## Related

- `pkg/warpstore/store.go`: `DefaultBuildOptions()` defines artifact paths
- `cmd/context_builder/main.go`: First component migrated to centralized API
- `AGENTS.md`: Documents TAG workflow rules that inspired this centralization
