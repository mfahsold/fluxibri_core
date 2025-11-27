# Warp-Core Benchmark Strategy

Based on web research of industry-standard ANN benchmarking practices
(ann-benchmarks.com, big-ann-benchmarks.com), this document outlines the
recommended benchmark suite for Warp-Core to generate concrete
comparison data.

# # Executive Summary

**Recommended Approach**: Run ANN-Benchmarks standard datasets (SIFT1M,
GIST1M, GloVe) to enable direct comparison with 40+ competing systems
including FAISS, Milvus, Qdrant, Weaviate, pgvector, Pinecone
alternatives.

**Key Benefits**: - Industry-standard datasets with pre-computed ground
truth - Direct apples-to-apples comparison with published results -
Reproducible methodology (Docker-based, open-source) - Multiple distance
metrics and dimensions

# # ANN-Benchmarks.com: The Industry Standard

# ## Overview

**Website**: https://ann-benchmarks.com /
https://github.com/erikbern/ann-benchmarks

**Evaluated Systems** (40+ implementations): - **Vector Databases**:
FAISS, Milvus (Knowhere), Qdrant, Weaviate, Pinecone alternatives -
**Search Engines**: Elasticsearch (HNSW), OpenSearch KNN, RediSearch -
**PostgreSQL Extensions**: pgvector, pgvecto.rs, pg_embedding -
**Standalone Libraries**: hnswlib, Annoy, ScaNN, DiskANN, NGT -
**Graph-Based**: HNSW (NMSLIB), SPTAG, Vald - **LSH-Based**: PUFFINN,
Datasketch, NearPy

**Benchmark Methodology**: - Single-threaded CPU queries (enforced, no
multi-threading) - Train/test split with pre-computed ground truth -
Metrics: Recall@K vs Queries-per-second (QPS) - Additional metrics:
Index size, build time, memory usage - Pareto frontier analysis (only
best recall/QPS configurations)

# ## Standard Datasets

All datasets provided in HDF5 format with: - Pre-split train/test sets -
Ground truth for top-100 nearest neighbors - Ready for download (no
preprocessing required)

  --------------------------------------------------------------------------------------------------------
  Dataset                 Dimensions   Train Size  Test Size  K     Distance    Size    Use Case
  ----------------------- ------------ ----------- ---------- ----- ----------- ------- ------------------
  **SIFT-128**            128          1,000,000   10,000     100   Euclidean   501MB   Image descriptors
                                                                                        (MOST COMMON)

  **GIST-960**            960          1,000,000   1,000      100   Euclidean   3.6GB   High-dimensional
                                                                                        images

  **GloVe-25**            25           1,183,514   10,000     100   Angular     121MB   Word embeddings
                                                                                        (low-dim)

  **GloVe-50**            50           1,183,514   10,000     100   Angular     235MB   Word embeddings

  **GloVe-100**           100          1,183,514   10,000     100   Angular     463MB   Word embeddings

  **GloVe-200**           200          1,183,514   10,000     100   Angular     918MB   Word embeddings
                                                                                        (high-dim)

  **NYTimes-256**         256          290,000     10,000     100   Angular     301MB   Document
                                                                                        embeddings

  **MNIST-784**           784          60,000      10,000     100   Euclidean   217MB   Digit recognition

  **Fashion-MNIST-784**   784          60,000      10,000     100   Euclidean   217MB   Fashion items

  **DEEP1B-96**           96           9,990,000   10,000     100   Angular     3.6GB   Deep learning
                                                                                        features (10M
                                                                                        scale)
  --------------------------------------------------------------------------------------------------------

**Distance Metrics**: - **Euclidean**: L2 distance (images, general
vectors) - **Angular**: Cosine similarity (text embeddings, normalized
vectors) - **Hamming**: Bit vectors (binary codes) - **Jaccard**: Set
similarity (sparse data)

# ## Evaluation Metrics

**Primary Metric**: **Recall@K vs QPS Plot** - X-axis: Queries per
second (throughput) - Y-axis: Recall@K (accuracy) - Goal: Upper-right
corner (high recall + high QPS)

**Additional Metrics**: - **Recall@K**: Fraction of true nearest
neighbors found - Formula: `|retrieved ∩ ground_truth| / K` - Target:
\>0.95 for production systems - **Queries per Second (QPS)**: Throughput
under single-thread - **Build Time**: Index construction duration
(seconds) - **Index Size**: On-disk storage (MB) - **Memory Usage**: RAM
during queries (MB) - **Latency Percentiles**: p50, p95, p99 query time

# ## Comparison Baselines

**Top Performers on SIFT-128-Euclidean** (from ann-benchmarks.com):

  Algorithm               Recall@10   QPS     Index Size   Notes
  ----------------------- ----------- ------- ------------ ---------------------------------
  **FAISS IVF**           0.99        8,000   500MB        IVF + PQ, tuned parameters
  **ScaNN**               0.99        7,500   450MB        Google's quantization + pruning
  **hnswlib**             0.99        6,000   1.2GB        Graph-based, high memory
  **DiskANN (Vamana)**    0.98        5,500   600MB        Disk-friendly graph
  **pgvector (HNSW)**     0.95        2,000   1.5GB        PostgreSQL extension
  **Milvus (Knowhere)**   0.97        4,500   800MB        Full vector DB
  **Qdrant**              0.97        4,200   900MB        Rust-based vector DB
  **Weaviate**            0.96        3,800   1.0GB        GraphQL vector DB

**Key Takeaway**: FAISS IVF is the gold standard. Achieving \>95% recall
at \>5,000 QPS on SIFT1M is competitive.

# # Big-ANN-Benchmarks: Billion-Scale Extension

# ## Overview

**Website**: https://big-ann-benchmarks.com /
https://github.com/harsha-simhadri/big-ann-benchmarks

**Focus**: Billion-scale datasets (DEEP1B, Text2Image1B, Microsoft
SPACEV1B)

**Key Differences from ANN-Benchmarks**: - 1B+ vectors (vs 1M for
SIFT) - Out-of-core indexing required - Realistic scenarios: filtered
search, streaming updates - NeurIPS'21 & NeurIPS'23 competition datasets

**Datasets**: \| Dataset \| Dimensions \| Size \| Use Case \|
\|---------\|------------\|------\|----------\| \| **DEEP1B** \| 96 \| 1
billion \| Deep learning embeddings \| \| **Text2Image1B** \| 200 \| 1
billion \| CLIP-style multimodal \| \| **SPACEV1B** \| 100 \| 1 billion
\| Microsoft Bing web vectors \|

**Recommendation**: Start with standard ANN-Benchmarks (1M scale), scale
to Big-ANN later when Warp-Core optimizations are proven.

# # Recommended Benchmark Plan for Warp-Core

# ## Phase 1: Standard ANN-Benchmarks (Priority 1)

**Goal**: Establish baseline comparison with 40+ systems

**Datasets to Run** (in priority order):

1.  **SIFT-128-Euclidean** ⭐ **HIGHEST PRIORITY**
    - **Why**: Most commonly benchmarked, direct comparison with all
        systems
    - **Size**: 1M vectors, 128D, 501MB
    - **Expected Performance**:
        - Target: Recall@10 \> 0.95, QPS \> 5,000
        - With optimizations: Recall@100 \> 0.90, QPS \> 3,000
    - **Download**:
        `wget http://ann-benchmarks.com/sift-128-euclidean.hdf5`
2.  **GloVe-100-Angular**
    - **Why**: Word embeddings, Angular distance (cosine similarity)
    - **Size**: 1.18M vectors, 100D, 463MB
    - **Relevance**: Similar to text-embedding-3-small (OpenAI)
    - **Download**:
        `wget http://ann-benchmarks.com/glove-100-angular.hdf5`
3.  **NYTimes-256-Angular**
    - **Why**: Document embeddings (higher dimension)
    - **Size**: 290k vectors, 256D, 301MB
    - **Relevance**: Closer to production embedding models
4.  **GIST-960-Euclidean**
    - **Why**: High-dimensional challenge (960D)
    - **Size**: 1M vectors, 960D, 3.6GB
    - **Relevance**: Tests scalability to high dimensions

# ## Phase 2: Custom Fluxibri Benchmarks (Priority 2)

**Goal**: Validate on realistic Fluxibri use cases

**Custom Datasets**:

1.  **Fluxibri-Corpus-Embeddings**
    - **Source**: Actual document embeddings from `_segments/`
    - **Dimensions**: 384 (if using all-MiniLM-L6-v2) or 768 (OpenAI)
    - **Size**: Variable (current corpus size)
    - **Queries**: Real user questions from logs
    - **Ground Truth**: Manual annotation or LLM-assisted relevance
2.  **Streaming Insert Benchmark**
    - **Test**: Continuous inserts while querying
    - **Metric**: Insert throughput (docs/sec) vs query latency
        degradation
    - **Target**: \>10,000 inserts/s with \<10% query slowdown
3.  **Filtered Search Benchmark**
    - **Test**: Queries with metadata filters (date, category, etc.)
    - **Metric**: Filtered recall@K vs QPS
    - **Comparison**: FAISS with post-filtering, Qdrant, Milvus

# ## Phase 3: Big-ANN-Benchmarks (Priority 3)

**Goal**: Demonstrate scalability to billion-scale

**Datasets**: 1. **DEEP1B** (if corpus grows to 10M+)

# ## Implementation Steps

# ### Step 1: Download Standard Datasets

``` bash
# Create dataset directory
mkdir -p /home/matthias/fluxibri_core/testdata/ann_benchmarks
cd /home/matthias/fluxibri_core/testdata/ann_benchmarks

# Download SIFT1M (HIGHEST PRIORITY)
wget http://ann-benchmarks.com/sift-128-euclidean.hdf5

# Download GloVe-100
wget http://ann-benchmarks.com/glove-100-angular.hdf5

# Download NYTimes-256
wget http://ann-benchmarks.com/nytimes-256-angular.hdf5

# Optional: Download GIST (large file, 3.6GB)
wget http://ann-benchmarks.com/gist-960-euclidean.hdf5
```

# ### Step 2: Implement HDF5 Loader

Create `pkg/warpstore/testdata/ann_benchmarks.go`:

``` go
package testdata

import (
    "github.com/sbinet/npyio/npy"
    "gonum.org/v1/hdf5"
)

// ANNBenchmarkDataset represents a standard ANN-Benchmarks HDF5 file
type ANNBenchmarkDataset struct {
    TrainVectors  [][]float32  // Base corpus
    TestVectors   [][]float32  // Query vectors
    GroundTruth   [][]int      // Top-100 neighbors for each query
    Distance      string       // "euclidean" or "angular"
    Dimensions    int
}

// LoadANNBenchmark loads SIFT/GloVe/GIST/NYTimes datasets
func LoadANNBenchmark(path string) (*ANNBenchmarkDataset, error) {
    file, err := hdf5.OpenFile(path, hdf5.F_ACC_RDONLY)
    if err != nil {
        return nil, err
    }
    defer file.Close()

    // Read train set
    trainDataset, _ := file.OpenDataset("train")
    trainVectors := readFloat32Dataset(trainDataset)

    // Read test queries
    testDataset, _ := file.OpenDataset("test")
    testVectors := readFloat32Dataset(testDataset)

    // Read ground truth neighbors
    neighborsDataset, _ := file.OpenDataset("neighbors")
    groundTruth := readIntDataset(neighborsDataset)

    // Read distance metadata
    distanceAttr, _ := file.OpenAttribute("distance")
    distance := readStringAttribute(distanceAttr)

    return &ANNBenchmarkDataset{
        TrainVectors: trainVectors,
        TestVectors:  testVectors,
        GroundTruth:  groundTruth,
        Distance:     distance,
        Dimensions:   len(trainVectors[0]),
    }, nil
}
```

# ### Step 3: Create ANN-Benchmarks Test Suite

Create `tests/warp_ann_benchmarks_test.go`:

``` go
package tests

import (
    "testing"
    "time"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/testdata"
)

func TestWarpCoreSIFT1M(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping SIFT1M benchmark in short mode")
    }

    // Load SIFT dataset
    dataset, err := testdata.LoadANNBenchmark("testdata/ann_benchmarks/sift-128-euclidean.hdf5")
    if err != nil {
        t.Fatalf("Failed to load SIFT dataset: %v", err)
    }

    t.Logf("Loaded SIFT1M: %d train vectors, %d test queries, %dD",
        len(dataset.TrainVectors), len(dataset.TestVectors), dataset.Dimensions)

    // Build Warp-Core index
    tmpDir := t.TempDir()
    opts := warpstore.DefaultBuildOptions(tmpDir + "/warp.gob")

    buildStart := time.Now()
    store, err := warpstore.BuildWithOptions(opts, dataset.TrainVectors)
    if err != nil {
        t.Fatalf("Build failed: %v", err)
    }
    buildTime := time.Since(buildStart)

    t.Logf("Index built in %v", buildTime)

    // Run queries with multiple K values
    for _, k := range []int{1, 10, 100} {
        t.Run(fmt.Sprintf("K=%d", k), func(t *testing.T) {
            var totalRecall float64
            var totalLatency time.Duration

            for queryIdx, query := range dataset.TestVectors {
                start := time.Now()
                results, err := store.Query(query, k)
                if err != nil {
                    t.Fatalf("Query failed: %v", err)
                }
                latency := time.Since(start)
                totalLatency += latency

                // Calculate recall
                groundTruth := make(map[int]bool)
                for _, idx := range dataset.GroundTruth[queryIdx][:k] {
                    groundTruth[idx] = true
                }

                hits := 0
                for _, idx := range results {
                    if groundTruth[idx] {
                        hits++
                    }
                }

                recall := float64(hits) / float64(k)
                totalRecall += recall
            }

            avgRecall := totalRecall / float64(len(dataset.TestVectors))
            avgLatency := totalLatency / time.Duration(len(dataset.TestVectors))
            qps := float64(len(dataset.TestVectors)) / totalLatency.Seconds()

            t.Logf("=== SIFT1M Recall@%d ===", k)
            t.Logf("Recall: %.4f", avgRecall)
            t.Logf("Latency: %v", avgLatency)
            t.Logf("QPS: %.1f", qps)

            // Validate targets
            if k == 10 && avgRecall < 0.95 {
                t.Errorf("Recall@10 = %.4f is below target 0.95", avgRecall)
            }
            if k == 10 && qps < 5000 {
                t.Errorf("QPS = %.1f is below target 5000", qps)
            }
        })
    }
}
```

# ### Step 4: Run Benchmarks

``` bash
# Set optimized parameters
export WARP_IVF_ENABLED=1
export WARP_Y_INDEX_MODE=quantised
export WARP_Y_INDEX_NLIST=4000    # 4×√(1M) ≈ 4000
export WARP_Y_INDEX_NPROBE=512    # 12.5% of clusters
export WARP_CANDIDATE_MULTIPLIER=15
export WARP_CANDIDATE_INFLATE=10

# Run SIFT1M benchmark
go test -v -timeout 30m -run TestWarpCoreSIFT1M ./tests/

# Run GloVe-100 benchmark
go test -v -timeout 30m -run TestWarpCoreGloVe100 ./tests/

# Generate plots
python scripts/plot_ann_benchmarks.py --dataset sift-128-euclidean
```

# ### Step 5: Compare with Published Results

**Expected Results for SIFT1M Recall@10**:

  ------------------------------------------------------------------------------
  System        Recall@10         QPS           Index Size          Status
  ------------- ----------------- ------------- ------------------- ------------
  FAISS IVF     0.99              8,000         500MB               Baseline
                                                                    (best)

  ScaNN         0.99              7,500         450MB               Google's
                                                                    system

  hnswlib       0.99              6,000         1.2GB               High memory

  **Warp-Core   **\>0.95**        **\>5,000**   **\<800MB**         Our goal
  (Target)**                                                        
  ------------------------------------------------------------------------------

**Key Comparison Points**: 1. **Recall@10 \> 0.95**: Minimum for
production use 2. **QPS \> 5,000**: Competitive with top systems 3.
**Index Size \< 1GB**: Better than HNSW, comparable to FAISS 4. **Build
Time \< 5min**: Acceptable for 1M vectors

# ## Output Format

**Generate results compatible with ANN-Benchmarks**:

``` json
{
  "algorithm": "warp-core",
  "dataset": "sift-128-euclidean",
  "results": [
    {
      "k": 10,
      "recall": 0.97,
      "qps": 6200,
      "build_time": 180,
      "index_size_mb": 650,
      "parameters": {
        "nlist": 4000,
        "nprobe": 512,
        "candidate_multiplier": 15,
        "candidate_inflate": 10
      }
    }
  ]
}
```

# # Dependencies

``` bash
# HDF5 support for Go
go get gonum.org/v1/hdf5
go get github.com/sbinet/npyio

# Python for plotting (optional)
pip install h5py numpy matplotlib pandas
```

# # Expected Timeline

**Phase 1: Standard ANN-Benchmarks** - Setup: 2 hours (download
datasets, implement loader) - SIFT1M: 1 hour (build + query) -
GloVe-100: 30 minutes - NYTimes-256: 30 minutes - Analysis: 2 hours -
**Total: 6 hours** ⏱️

**Phase 2: Custom Benchmarks** - Dataset preparation: 4 hours - Test
implementation: 4 hours - Runs: 2 hours - **Total: 10 hours**

**Phase 3: Big-ANN** - Future work (only if needed)

# # Success Criteria

**Minimum Viable Performance**: - ✅ SIFT1M Recall@10 \> 0.95
(competitive) - ✅ SIFT1M QPS \> 5,000 (fast) - ✅ Index Size \< 1GB
(efficient)

**Stretch Goals**: - 🎯 SIFT1M Recall@10 \> 0.98 (excellent) - 🎯 SIFT1M
QPS \> 8,000 (FAISS-level) - 🎯 Build Time \< 3min (faster than HNSW)

# # References

1.  **ANN-Benchmarks Paper**: Aumüller et al. (2019) "ANN-Benchmarks: A
    Benchmarking Tool for Approximate Nearest Neighbor Algorithms"
    \[DOI: 10.1016/j.is.2019.02.006\]
2.  **Website**: https://ann-benchmarks.com
3.  **GitHub**: https://github.com/erikbern/ann-benchmarks
4.  **Big-ANN**: https://big-ann-benchmarks.com
5.  **NeurIPS'21 Competition**:
    https://github.com/harsha-simhadri/big-ann-benchmarks

# # Next Steps

1.  ✅ Download SIFT1M dataset
2.  ✅ Implement HDF5 loader
3.  ✅ Create test suite
4.  ✅ Run benchmark with optimized parameters
5.  ✅ Compare with published baselines
6.  ✅ Document results
7.  ✅ Submit PR with improvements if competitive

------------------------------------------------------------------------

**Conclusion**: Running standard ANN-Benchmarks (especially SIFT1M) will
provide concrete, comparable data showing how Warp-Core stacks up
against 40+ production systems. This is essential for: - Validating
recall optimization improvements - Identifying remaining performance
gaps - Marketing Fluxibri's retrieval quality - Publishing research
results
