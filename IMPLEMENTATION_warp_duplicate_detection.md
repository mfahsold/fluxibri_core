---
title: "Warp-Core Duplicate Detection Implementation"
summary: Phase 1.1 completion - LSH-based duplicate vector detection integrated into Warp Core
updated: 2025-10-11
---

## Warp-Core Duplicate Detection Implementation

### Overview

Successfully integrated LSH-based duplicate vector detection into the Warp-Core pipeline (Phase 1.1 of Latent Space Reasoning Enhancements). This prevents noisy search results and performance degradation from duplicate embeddings.

### Changes Implemented

#### 1. Store Struct Restoration (`pkg/warpstore/store.go`)

**Problem**: Critical fields were accidentally deleted in recent refactoring, causing 105 compilation errors.

**Solution**: Restored missing fields to Store struct:
- **Refinement state**: `refineThreshold`, `candidateInflate`, `tauFloor`, `tauAlpha`, `tauAdaptive`, `lastTau`
- **Indexing**: `ivfIndex` (corrected type from `*ivf.IVF` to `*ivf.IVFIndex`)
- **Residual metadata**: `residualMeta` (type `residualVideoMeta`), `residualCodec`
- **Candidate tracking**: `candMu`, `lastCandidates`, `lastBounds` (type `[]CandidateBound`), `lastYDistances`
- **Synchronization**: `updateMu`
- **Duplicate detection**: `duplicateDetector *DuplicateDetector`

#### 2. DuplicateDetector Integration (`pkg/warpstore/store.go`)

**BuildWithOptions Integration** (lines 1234-1249):
```go
// Phase 1.1: Initialize duplicate detector for LSH-based deduplication
dims := len(embeds[0])
detector, err := NewDuplicateDetector(dims)
if err != nil {
    return nil, fmt.Errorf("warpstore: duplicate detector init failed: %w", err)
}
store.duplicateDetector = detector
duplicateCount := store.duplicateDetector.BatchAdd(embeds)
if duplicateCount > 0 {
    warpDuplicateCandidateTotal.Add(float64(duplicateCount))
    logging.Logger.Sugar().Infow("warpstore: duplicate vectors detected during build",
        "total_vectors", len(embeds),
        "duplicates", duplicateCount,
        "unique_ratio", float64(len(embeds)-duplicateCount)/float64(len(embeds)))
}
```

**AddEmbedding Integration** (lines 3239-3247):
```go
// Phase 1.1: Check for duplicate vectors before adding
if s.duplicateDetector != nil {
    isDuplicate := s.duplicateDetector.AddAndCheck(vec)
    if isDuplicate {
        warpDuplicateCandidateTotal.Inc()
        return -1, fmt.Errorf("warpstore: duplicate vector detected (LSH fingerprint collision)")
    }
}
```

#### 3. DuplicateDetector Validation (`pkg/warpstore/duplicate.go`)

Added dimension validation to prevent panics:
```go
func NewDuplicateDetector(dims int) (*DuplicateDetector, error) {
    if dims <= 0 {
        return nil, fmt.Errorf("duplicate detector: invalid dimensions %d (must be > 0)", dims)
    }
    // ... rest of implementation
}
```

#### 4. Comprehensive Test Suite (`pkg/warpstore/duplicate_test.go`)

Created 7 test cases + 2 benchmarks:

**Functional Tests**:
1. `TestDuplicateDetector_BasicFingerprinting` - Verifies identical vectors produce same fingerprint and are detected as duplicates
2. `TestDuplicateDetector_BatchAdd` - Tests batch duplicate detection on corpus with known duplicates
3. `TestDuplicateDetector_ConcurrentAccess` - Validates thread safety with 10 goroutines × 100 vectors
4. `TestDuplicateDetector_FingerprintConsistency` - Ensures deterministic fingerprint computation
5. `TestDuplicateDetector_DifferentVectors` - Confirms different vectors produce different fingerprints (>90% unique)
6. `TestDuplicateDetector_ZeroVector` - Tests edge case handling
7. `TestDuplicateDetector_InvalidDimensions` - Validates error handling for invalid inputs

**Performance Benchmarks**:
- `BenchmarkDuplicateDetector_AddAndCheck` - Measures end-to-end duplicate check performance
- `BenchmarkDuplicateDetector_Fingerprint` - Measures fingerprint computation speed

**Test Results**: All tests passing ✅
```
=== RUN   TestDuplicateDetector_BasicFingerprinting
--- PASS: TestDuplicateDetector_BasicFingerprinting (0.00s)
=== RUN   TestDuplicateDetector_BatchAdd
--- PASS: TestDuplicateDetector_BatchAdd (0.00s)
=== RUN   TestDuplicateDetector_ConcurrentAccess
--- PASS: TestDuplicateDetector_ConcurrentAccess (0.00s)
=== RUN   TestDuplicateDetector_FingerprintConsistency
--- PASS: TestDuplicateDetector_FingerprintConsistency (0.00s)
=== RUN   TestDuplicateDetector_DifferentVectors
--- PASS: TestDuplicateDetector_DifferentVectors (0.00s)
=== RUN   TestDuplicateDetector_ZeroVector
--- PASS: TestDuplicateDetector_ZeroVector (0.00s)
=== RUN   TestDuplicateDetector_InvalidDimensions
--- PASS: TestDuplicateDetector_InvalidDimensions (0.00s)
PASS
ok      github.com/mfahsold/fluxibri_core/pkg/warpstore 0.014s
```

### Technical Details

**LSH Algorithm**: SimHash with 64-bit fingerprints
- Uses random hyperplane projections (dims × 64 matrix)
- O(1) duplicate lookup via map[uint64]struct{}
- Thread-safe with sync.RWMutex
- Batch processing for initial corpus

**Prometheus Metrics**:
- `warp_duplicate_candidate_total` (Counter) - Total duplicate vectors detected
- Emitted during BuildWithOptions (batch detection)
- Incremented in AddEmbedding (runtime detection)

**Error Handling**:
- Dimension validation in NewDuplicateDetector
- Graceful nil checks in Fingerprint method
- Descriptive error messages for duplicate detection

### References

- **Enhancement Plan**: `docs/technical/refactors/2025-10-11_Latent_Space_Reasoning_Enhancements.md` (Phase 1.1)
- **AGENTS.md**: Integration workflow guidelines
- **CHANGELOG.md**: Added [Unreleased] entry documenting changes

### Next Steps (Remaining Phases)

**Phase 1.2**: Adaptive Confidence Thresholds
- Add confidence scoring to `pkg/warpstore/query` package
- Calculate score from top-K distance distribution
- Integrate into `Store.shouldUseGPU` decision gate
- Add metrics: `warp_refinement_trigger_reason_total`, `warp_retrieval_quality_confidence_score`

**Phase 2**: Retriever-Orchestrator Loop
- Wire latent panel snapshots (v2alpha1) to Warp Core retrieval
- Enable latent steering vectors to guide Y-channel search
- Store latent metadata in Redis with Warp index checksums

**Phase 3**: Integration Testing
- End-to-end pipeline validation
- Curated dataset testing
- Performance regression checks

### Commit Message Template

```
feat(warpstore): integrate LSH duplicate detection (Phase 1.1)

- Add DuplicateDetector field to Store struct with SimHash fingerprinting
- Initialize detector in BuildWithOptions, call BatchAdd on initial corpus
- Check duplicates in AddEmbedding before insertion
- Emit warp_duplicate_candidate_total Prometheus metric
- Restore missing Store fields (refineThreshold, ivfIndex, etc.)
- Add dimension validation to NewDuplicateDetector
- Create comprehensive test suite (7 tests + 2 benchmarks, all passing)

Prevents noisy search results and performance degradation from duplicate
embeddings. Refs AGENTS.md, Phase 1.1 of Latent Space Reasoning Enhancements.
```

### Files Modified

- `pkg/warpstore/store.go` (restored fields + duplicate detection integration)
- `pkg/warpstore/duplicate.go` (added dimension validation)
- `pkg/warpstore/duplicate_test.go` (new file, 7 tests + 2 benchmarks)
- `CHANGELOG.md` (added [Unreleased] entry)
- `IMPLEMENTATION_warp_duplicate_detection.md` (this document)
