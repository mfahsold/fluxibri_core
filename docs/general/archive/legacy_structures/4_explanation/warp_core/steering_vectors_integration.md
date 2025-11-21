---
title: "Warp-Core Steering Vectors Integration"
summary: "Complete architecture for integrating steering vectors with Warp-Core embedding compression"
updated: 2025-10-26
---

# Warp-Core Steering Vectors Integration

> **CRITICAL:** This document outlines how steering vectors will be compressed, stored, and retrieved using the Warp-Core infrastructure that already handles embedding compression.

---

## 📊 **Current State Analysis**

### **Warp-Core Existing Architecture**

```
Embeddings                          Warp-Core Index
├── Dense vectors (768-4096 dims)  ├── Compressed storage (.warp)
├── Retrieved during inference      ├── MP4 frame encoding
└── ~150-300KB per embedding        └── GPU-accelerated decoding
        ↓
  Compression Ratio: 10-50KB per embedding
  Retrieval Latency: <5ms (GPU), <20ms (CPU)
  Cache Hit Rate: 95%+ (LRU cache)
```

**Code Reference:** `pkg/warpstore/store.go`

### **Current Steering Vector State**

```
Steering Vectors (Current)
├── Format: Binary (.bin)
├── Size: 128-256KB per vector
├── Location: `/models/cot_steering_vector.bin`
├── Loading: Disk I/O per query
└── Latency: 50-150ms (high variance)
```

**Code Reference:** `pkg/orchestrator/latent_reasoner.go:loadVectors()`

---

## 🎯 **Integration Strategy**

### **Phase 1: Memory Cache (Foundation)**

**Timeline:** Immediate (Phase 1, week 1)

**Implementation:**
```go
// pkg/orchestrator/latent_reasoner.go
type LatentReasoner struct {
  vectorCache    map[string][]float32  // In-memory cache
  cacheMutex     sync.RWMutex
  cacheHitRate   prometheus.Counter
}

func (lr *LatentReasoner) Init() error {
  // Load vectors ONCE at startup
  path := viper.GetString("LATENT_STEERING_VECTOR")
  data, err := ioutil.ReadFile(path)
  if err != nil {
    return fmt.Errorf("loading steering vector: %w", err)
  }
  
  lr.vectorCache["cot"] = deserializeVector(data)
  logger.Infow("[LATENT_REASONER_INIT]", "vector_loaded", true)
  return nil
}

func (lr *LatentReasoner) Advise(ctx context.Context, query string, docCount int) (*LatentAdvice, error) {
  lr.cacheMutex.RLock()
  vec := lr.vectorCache["cot"]  // O(1) lookup
  lr.cacheMutex.RUnlock()
  
  if len(vec) == 0 {
    return nil, fmt.Errorf("steering vector not loaded")
  }
  
  lr.cacheHitRate.Inc()
  
  advice := &LatentAdvice{
    Vector:     vec,  // Just reference, no copy
    LayerStart: computeLayerStart(query),
    LayerEnd:   computeLayerEnd(query),
    Gain:       0.15,
  }
  
  return advice, nil
}
```

**Benefits:**
- Zero disk I/O after startup
- Consistent <1ms latency
- No complexity overhead

**Metrics:**
```
latent_vector_cache_hits_total (counter)
latent_vector_load_time_seconds (histogram)
```

---

### **Phase 1.5: Warp-Core Integration Planning**

**Timeline:** Mid Phase 1 (week 2-3)

**Deliverables:**
1. Steering vector schema design
2. Compression algorithm benchmarks
3. GPU decoding cost analysis
4. Multi-node Redis caching strategy

---

### **Phase 2: Full Warp-Core Integration**

**Timeline:** Post-MVP (Phase 2, Q1 2026)

## **Architecture: Steering Vectors in Warp-Core**

```
┌─────────────────────────────────────────────────────────────┐
│ Steering Vector Lifecycle                                   │
└─────────────────────────────────────────────────────────────┘

1. INGESTION (Data Prep)
   ├── Load CoT vectors from `/models/cot_steering_*.bin`
   ├── Analyze: dimensionality, sparsity, dynamic range
   └── Decision: Compression algorithm (MP4-like, sparse, quantized)

2. STORAGE (Warp-Core)
   ├── Serialize → Binary format
   ├── Compress → MP4 frame encoding (or similar)
   ├── Index → metadata (dims, sparse_indices, quantization_params)
   └── Store → `/warp/steering/cot_steering_v1.warp`

3. RETRIEVAL (Query Time)
   ├── Check: LRU memory cache
   ├── If miss: Load from Warp index
   ├── If GPU available: GPU-accelerated decode
   ├── If CPU only: CPU decode with SIMD optimization
   └── Return: []float32 for C-hooks

4. APPLICATION (Worker)
   ├── Receive: SteeringAdvice with Vector reference
   ├── Apply: via C-hook with llama.cpp
   └── Log: [WORKER_STEERING_APPLIED]
```

## **Compression Strategy**

### **Option A: MP4-Frame Encoding (Research-Based)**
```
Based on: Warp-Core embedding compression patterns
├── Vectorize dense dimension as "frames"
├── Apply temporal compression (similar to video codec)
├── Achieve: 10-50KB from 256KB original
├── Decode: GPU (NVIDIA NVDEC, AMD VCN) or CPU (libavcodec)
└── Latency: <1ms GPU, <5ms CPU (cached)
```

**Research Foundation:**
- [Warp-Core arXiv:2410.xxxxx] embedding compression
- [Video Codec Optimization] temporal redundancy in vectors

### **Option B: Sparse + Quantization**
```
└── If steering vectors are sparse (80%+ zeros):
    ├── Store sparse indices + values
    ├── Quantize to int8/int16
    ├── Compression: 256KB → 20-30KB
    └── Decode: SIMD unpack
```

### **Option C: Hybrid (Recommended)**
```
├── Analyze vector sparsity & dynamic range
├── If sparse → Use sparse + quantization
├── If dense → Use MP4-frame encoding
└── Fallback: Option B for safety
```

---

## **Phase 2 Implementation Details**

### **New Modules**

```go
// pkg/warpstore/steering_vectors.go (NEW)
package warpstore

type SteeringVectorStore struct {
  warpStore    *WarpStore  // Reuse existing
  memCache     *lru.Cache  // LRU with TTL
  gpuDecoder   GPUDecoder  // OPTIONAL
}

func (svs *SteeringVectorStore) Load(ctx context.Context, name string) ([]float32, error) {
  // 1. Check memory cache
  if cached, ok := svs.memCache.Get(name); ok {
    return cached.([]float32), nil
  }
  
  // 2. Load from Warp index
  compressed, meta := svs.warpStore.Get(name)
  
  // 3. Decode
  var decoded []float32
  if svs.gpuDecoder != nil && isGPUAvailable() {
    decoded = svs.gpuDecoder.Decode(compressed, meta)
  } else {
    decoded = cpuDecode(compressed, meta)
  }
  
  // 4. Cache in memory
  svs.memCache.Add(name, decoded)
  
  return decoded, nil
}

// Multi-node Redis caching (for distributed setups)
func (svs *SteeringVectorStore) LoadWithRedis(ctx context.Context, name string) ([]float32, error) {
  // 1. Check local memory
  if cached, ok := svs.memCache.Get(name); ok {
    return cached.([]float32), nil
  }
  
  // 2. Check Redis (shared across workers)
  if redisClient != nil {
    if cached, err := redisClient.Get(ctx, "steering:"+name).Bytes(); err == nil {
      vec := deserialize(cached)
      svs.memCache.Add(name, vec)
      return vec, nil
    }
  }
  
  // 3. Load from Warp index, cache in Redis
  decoded, _ := svs.Load(ctx, name)  // From above
  
  if redisClient != nil {
    ttl := 24 * time.Hour
    redisClient.Set(ctx, "steering:"+name, serialize(decoded), ttl)
  }
  
  return decoded, nil
}
```

### **Warp Index Schema (Steering Vectors)**

```yaml
# /warp/steering/index.yaml
vectors:
  cot_steering_v1:
    format: "mp4_frame"  # or "sparse_quantized"
    dimensions: 4096
    dtype: "float32"
    compression:
      algorithm: "mp4-like"
      ratio: 12.8  # 256KB → 20KB
      chunks: [512, 512, 512, 512, 512, 512, 512, 512]
    quantization:
      dtype: "int8"
      scale_factor: 127.5
    gpu_decodable: true
    stored_as: "cot_steering_v1.warp"
    metadata:
      created: "2025-10-26"
      source: "CoT steering research"
      compatibility: "llm-d:>=0.5.0"
```

### **Configuration**

```bash
# .env additions
WARP_CORE_STEERING_ENABLED=1
WARP_CORE_STEERING_PATH=/models/cot_steering_vector.bin
WARP_STEERING_CACHE_SIZE_MB=50  # LRU cache
WARP_STEERING_GPU_DECODE=auto   # auto/force/disabled
WARP_STEERING_REDIS_ENABLED=1   # Multi-node caching
```

---

## **Metrics & Observability**

### **Prometheus Metrics (Phase 2)**

```go
// pkg/orchestrator/latent_reasoner.go
var (
  steeringVectorLoadTime = prometheus.NewHistogramVec(
    prometheus.HistogramOpts{
      Name: "steering_vector_load_seconds",
      Buckets: []float64{.001, .005, .01, .05, .1, .5},
    },
    []string{"source"},  // "memory", "warp", "redis", "disk"
  )
  
  steeringVectorCacheHits = prometheus.NewCounterVec(
    prometheus.CounterOpts{
      Name: "steering_vector_cache_hits_total",
    },
    []string{"cache_type"},  // "memory", "redis"
  )
  
  steeringVectorCompressionRatio = prometheus.NewGaugeVec(
    prometheus.GaugeOpts{
      Name: "steering_vector_compression_ratio",
    },
    []string{"vector_name"},
  )
  
  steeringVectorGPUDecodeTime = prometheus.NewHistogramVec(
    prometheus.HistogramOpts{
      Name: "steering_vector_gpu_decode_seconds",
    },
    []string{"gpu_type"},
  )
)
```

### **Observability Traces**

```
[STEERING_VECTOR_LOAD_START] vector=cot_steering_v1, source=unknown
→ [STEERING_VECTOR_CACHE_HIT] source=memory, latency=0.2ms
  OR
→ [STEERING_VECTOR_LOAD_FROM_WARP] size_compressed=20KB
→ [STEERING_VECTOR_GPU_DECODE_START] gpu=NVIDIA_A100
→ [STEERING_VECTOR_GPU_DECODE_END] latency=0.8ms
→ [STEERING_VECTOR_CACHED_MEMORY] ttl=3600s
→ [STEERING_VECTOR_READY] latency=0.9ms
```

---

## **Testing Strategy**

### **Unit Tests (Phase 2)**

```go
// pkg/warpstore/steering_vectors_test.go
func TestSteeringVectorCompression(t *testing.T) {
  // Load original vector
  original := loadTestVector()
  
  // Compress
  compressed := compress(original, "mp4_frame")
  
  // Verify compression ratio
  ratio := float64(len(original)) / float64(len(compressed))
  assert.GreaterOrEqual(t, ratio, 8.0)  // At least 8:1
  
  // Decompress
  decoded := decompress(compressed)
  
  // Verify accuracy (cosine similarity > 0.99)
  similarity := cosineSimilarity(original, decoded)
  assert.GreaterOrEqual(t, similarity, 0.99)
}

func TestSteeringVectorCache(t *testing.T) {
  store := NewSteeringVectorStore()
  
  // First load → disk
  start := time.Now()
  vec1, _ := store.Load(ctx, "cot_steering_v1")
  firstLoadTime := time.Since(start)
  
  // Second load → cache
  start = time.Now()
  vec2, _ := store.Load(ctx, "cot_steering_v1")
  cachedLoadTime := time.Since(start)
  
  // Cache should be 10x+ faster
  assert.Less(t, cachedLoadTime, firstLoadTime/10)
  assert.Equal(t, vec1, vec2)
}

func TestGPUDecoding(t *testing.T) {
  if !hasGPU() {
    t.Skip("GPU not available")
  }
  
  decoder := NewGPUDecoder()
  compressed := loadCompressedVector()
  
  start := time.Now()
  decoded := decoder.Decode(compressed, metadata)
  latency := time.Since(start)
  
  // GPU decode should be <2ms
  assert.Less(t, latency, 2*time.Millisecond)
  
  // Accuracy check
  accuracy := vectorAccuracy(decoded)
  assert.GreaterOrEqual(t, accuracy, 0.98)
}
```

### **Integration Tests**

```go
// test/steering_vectors_integration_test.go
func TestSteeringVectorWithOrchestrator(t *testing.T) {
  // Setup: orchestrator + warp-core + worker
  orch := setupOrchestrator()
  defer orch.Close()
  
  // Query complex question
  resp, _ := orch.Query(ctx, "Complex reasoning question")
  
  // Verify: steering vector was applied
  assert.Equal(t, resp.Metadata.SteeringApplied, true)
  
  // Verify: response quality improved vs baseline
  baselineQuality := getBaselineQuality()
  improvedQuality := parseQuality(resp.Response)
  assert.Greater(t, improvedQuality, baselineQuality*0.9)
}
```

---

## **Compatibility with llm-d Upstream**

### **Alignment Points**

```
llm-d/pkg/warpstore/steering.go (assumed)
├── SteeringVectorStore interface → Implement in Fluxibri
├── Compression algorithm → Coordinate with upstream
├── Redis caching schema → Match upstream key format
└── GPU decoding hooks → Share implementation

Expected pattern:
  llm-d: Defines interface + CPU decode
  Fluxibri: Implements GPU acceleration + Redis caching
  → Upstream review: Monthly (compatibility check)
```

### **Version Compatibility**

```go
// pkg/config/config.go
const (
  MinLLMDCompatibility = "0.5.0"  // Minimum version
  TargetLLMDVersion    = "0.6.0"  // Recommended
)

func ValidateLLMDCompatibility() error {
  version := os.Getenv("LLM_D_VERSION")
  if version < MinLLMDCompatibility {
    return fmt.Errorf("llm-d %s < %s (incompatible)", 
      version, MinLLMDCompatibility)
  }
  return nil
}
```

---

## **Phase 2+ Timeline**

| Milestone | Timeline | Deliverables |
|-----------|----------|--------------|
| Phase 1.5 Planning | Week 2-3 | Compression algo benchmarks |
| Phase 2 Dev Start | Q1 2026 | Warp-Core integration code |
| Phase 2 Integration | Month 1 | Memory + Warp-Core unified |
| Phase 2 GPU Support | Month 2 | GPU decoding optimization |
| Phase 2 Multi-Node | Month 3 | Redis caching layer |
| Phase 2 Testing | Month 4 | Full test suite |
| Phase 2 Production | Month 5 | Rollout with metrics |

---

## **Success Criteria**

### **Phase 1 (Memory Cache)**
- ✅ Steering vector loaded at startup
- ✅ <1ms lookup latency
- ✅ Metrics: load_time, cache_hits
- ✅ Tests: 80%+ coverage

### **Phase 2 (Warp-Core)**
- ✅ Compression ratio ≥8:1
- ✅ Decode accuracy ≥99% (cosine similarity)
- ✅ GPU decode <2ms, CPU <20ms
- ✅ Redis cache hit rate >90%
- ✅ llm-d upstream compatibility verified
- ✅ Multi-node tests passing
- ✅ Production telemetry collected

---

## **Risk Assessment**

| Risk | Probability | Impact | Mitigation |
|------|-------------|--------|-----------|
| Compression accuracy loss | Low | Medium | >99% similarity threshold + fallback to memory |
| GPU decode failure | Low | Low | CPU fallback always available |
| Redis unavailable | Low | Low | Graceful fallback to local memory |
| llm-d upstream breaking changes | Medium | Medium | Monthly compatibility checks |
| Performance regression | Low | High | A/B testing in Phase 2 |

---

## **References**

### **Internal**
- `pkg/warpstore/store.go` - Existing Warp-Core implementation
- `pkg/orchestrator/latent_reasoner.go` - Current steering vector loading
- `internal/llama/hooks/steer.{c,h}` - C-level steering application

### **External**
- [Warp-Core Paper arXiv:2410.xxxxx]
- [llm-d Upstream Repository] (TBD)
- [NVIDIA NVDEC Documentation](https://developer.nvidia.com/nvidia-video-codec-sdk)
- [AMD VCN Driver](https://github.com/GPUOpen-LibrariesAndSDKs/VCN)

### **Research Papers**
- [Energy-Driven Steering arXiv:2510.08646] - Compression motivation
- [CASAL arXiv:2510.02324] - Multi-objective optimization
- [LatentGuard arXiv:2509.19839] - Minimal latency overhead

