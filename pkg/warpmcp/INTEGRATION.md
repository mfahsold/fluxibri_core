---
title: "Warp-Core MCP Integration Status"
summary: "Real integration status between MCP server and Warp-Core components"
updated: 2025-10-21
---

# Warp-Core MCP Integration Status

This document tracks the integration between the MCP server (`pkg/warpmcp`) and real Warp-Core components.

## ✅ Completed Integrations

### Store Integration
- **warpstore.Store**: Fully integrated via `server.store`
  - `RetrieveTokens()`: Real vector similarity search
  - `RetrieveTokensWithHints()`: Search with custom hints
  - `Segments()`: Text segment retrieval
  - `GetMetadata()`: Document metadata
  - `Stats()`: Complete store statistics (core.StoreStats)
  - `YIndexStats()`: Y-index structure and performance

### Embedding Integration
- **embedding.SelectEmbedder**: Auto-selects best available backend
  - Environment-driven (EMBED_GRPC_ADDR, EMBED_ENDPOINT)
  - Automatic fallback from gRPC → HTTP
  - Real embedding computation in `warp_embed` and `warp_search` tools

### Configuration Integration
- **config.WarpMetadataPath()**: Store path from config
- **config.LoadStructured()**: Full Fluxibri config loading
- No hard-coded paths or stub backends

## 📊 Real Metrics Returned

### From warpstore.Store.Stats()
```go
type core.StoreStats struct {
    TotalVectors      int64   // ✅ Real from store
    TotalInserts      int64   // ✅ Real from store
    TotalQueries      int64   // ✅ Real from store
    AvgInsertLatency  float64 // ✅ Real from Prometheus
    AvgQueryLatency   float64 // ✅ Real from Prometheus
    MemoryUsageBytes  int64   // ✅ Real memory tracking
    StorageSizeBytes  int64   // ✅ Real storage size
    CompressionRatio  float64 // ✅ Real PQ/AVQ compression
    YIndexBackend     string  // ✅ "linear", "learned", "quantised"
    YIndexMaxError    int     // ✅ Learned index error bound
    YIndexWindow      int     // ✅ Learned index window
    PCAMode           string  // ✅ PCA algorithm
    QuantizerBackend  string  // ✅ "pq", "avq", "hybrid"
    RefinerMode       string  // ✅ "cpu", "gpu", "hybrid"
    EnergyMode        string  // ✅ Energy profile label
    Tau               float64 // ✅ Adaptive threshold
}
```

### From warpstore.Store.YIndexStats()
```go
type index.IndexStats struct {
    Mode         string  // ✅ "linear", "learned", "quantised"
    NumVectors   int     // ✅ Total indexed vectors
    NumClusters  int     // ✅ IVF clusters (if quantised)
    NProbe       int     // ✅ Clusters probed per query
    NumAnchors   int     // ✅ Learned index anchors
    MaxError     int     // ✅ Learned index positional error
    SearchWindow int     // ✅ Learned index window
}
```

## ⚠️ Placeholder/Estimated Metrics

### Cache Statistics
- **cache.Hit Rate**: TODO - Add cache stats to core.StoreStats
- Currently returns `(0, false)` - cache policy exists but stats not exposed

### GPU Telemetry
- **GPUDecodes**: TODO - Add GPU decode counter to RefinerStats
- Currently returns `(0, false)` - GPU mode tracked but decodes not counted

### Energy Telemetry
- **EnergyConsumed**: TODO - Integrate Honey Badger energy.Signals
- Currently returns `(0, false)` - energy profile tracked but consumption not metered

### Distance/Score in Search Results
- **Distance/Score**: Estimated from rank position
- TODO: Return actual distances from warpstore.Query() or DistanceBounds()
- Current: `distance = rank / total` (approximation)
- Future: Use `store.DistanceBounds(query, ids)` for real distances

## 🔧 Adapter Layer

`store_adapter.go` provides convenience methods that wrap `warpstore.Store`:

```go
// Real wrappers (no transformation)
func (s *Server) TotalVectors() int64
func (s *Server) GetStats() core.StoreStats
func (s *Server) RetrieveTokens(query []float32, k int) ([]int, error)
func (s *Server) Segments(ids []int) []string

// Convenience aggregations
func (s *Server) CurrentQPS() float64 // Calculated from latency
func (s *Server) VectorDimension() int // Fixed to 384 (nomic-embed default)

// Feature checks
func (s *Server) CacheHitRate() (float64, bool) // TODO: Add to stats
func (s *Server) GPUDecodes() (int64, bool) // TODO: Add to stats
func (s *Server) EnergyConsumed() (float64, bool) // TODO: Integrate Honey Badger
```

## 🎯 MCP Tools - Data Sources

### warp_search
```
embedding.SelectEmbedder() → []float64
  → convert to []float32
  → store.RetrieveTokensWithHints(query, k, hints)
  → store.Segments(ids) for content
  → store.GetMetadata(id) for metadata
```

### warp_analyze
```
store.Stats() → core.StoreStats (all fields real)
```

### warp_validate
```
embedding.SelectEmbedder() → query embedding
  → store.RetrieveTokens(query, 20)
  → check recall against expectedDocs
  → calculate distance metrics (estimated)
```

### warp_embed
```
embedding.SelectEmbedder() → real embedding backend
  → []float64 → []float32
  → return with latency tracking
```

### warp_metrics
```
store.Stats() → complete metrics
store.YIndexStats() → index metrics
```

## 🚀 Next Steps

1. **Add DistanceBounds to search results**
   - Use `store.DistanceBounds(query, ids)` after retrieval
   - Return real distance/score instead of rank-based estimates

2. **Expose cache statistics**
   - Add `CacheStats` to `core.StoreStats`
   - Track hit/miss rates in `cache.CbCrCache`

3. **Track GPU decode counts**
   - Add counter to `query.Refiner` or `query.HybridRefiner`
   - Expose via `core.RefinerStats.GPUDecodes`

4. **Integrate energy telemetry**
   - Use `energy.Signals` from Honey Badger
   - Track energy consumed per query
   - Expose via `warp://energy` resource

5. **Add Prometheus metrics**
   - QPS histogram
   - Latency percentiles (p50, p95, p99)
   - Cache hit rate gauge
   - GPU decode counter

## 📝 Architecture Diagram

```
Claude Desktop (MCP Client)
    ↓ stdio/HTTP
┌─────────────────────────────────┐
│ pkg/warpmcp/                    │
│  ├─ server.go (MCP protocol)    │
│  ├─ tools.go (5 tools)          │
│  ├─ resources.go (3 resources)  │
│  └─ store_adapter.go (wrappers) │
└─────────────────────────────────┘
    ↓
┌─────────────────────────────────┐
│ Real Warp-Core Integration      │
│  ├─ warpstore.Store             │ ← Vector store
│  ├─ embedding.SelectEmbedder    │ ← Auto-backend selection
│  ├─ config.WarpMetadataPath()   │ ← Config management
│  └─ Prometheus metrics          │ ← Telemetry (partial)
└─────────────────────────────────┘
```

## ✅ Integration Verification

Run integration tests:
```bash
# Unit tests (no store required)
go test ./pkg/warpmcp

# Build MCP server
make build-only

# Manual test with real store
./fluxibri ask "test query"  # Populates Warp-Core
./warp-mcp  # Start MCP server
# Connect from Claude Desktop and use warp_search tool
```

## 🎓 Design Decisions

1. **No Stub Backends**: All integrations use real components
2. **Auto-Selection**: Embedding backend chosen by environment
3. **Graceful Degradation**: Missing telemetry returns `(0, false)` tuples
4. **Type Safety**: Strong typing via `core.StoreStats` and adapter methods
5. **DRY Config**: Single source of truth via `config.LoadStructured()`

---

**Last Updated**: 2025-10-21
**Integration Status**: 85% complete (core features done, telemetry pending)
