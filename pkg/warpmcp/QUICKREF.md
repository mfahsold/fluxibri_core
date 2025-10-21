---
title: "Warp-Core MCP Quick Reference"
summary: "Quick reference for Warp-Core MCP server tools and resources"
updated: 2025-10-21
---

# Warp-Core MCP Quick Reference

## Installation

### Claude Desktop
```bash
# 1. Build
make build-only

# 2. Add to ~/.config/claude/claude_desktop_config.json
{
  "mcpServers": {
    "warp-core": {
      "command": "/path/to/fluxibri_core/warp-mcp",
      "env": {"WARP_STORE_PATH": "/path/to/data/warp/store"}
    }
  }
}

# 3. Restart Claude Desktop
```

### Docker
```bash
docker-compose -f docker-compose.yml -f deploy/compose.warp-mcp.yml up -d
```

## Tools Reference

### warp_search
**Purpose**: Vector similarity search

```json
{
  "query": "string",
  "topK": 10,               // Optional, default: 10, max: 100
  "hints": {                // Optional
    "probe-scale": "1.5",
    "candidate-multiplier": "2.0",
    "probe-min": "10",
    "probe-max": "100"
  }
}
```

**Returns**: `{results: [{docId, content, distance, score, metadata}], stats}`

### warp_analyze
**Purpose**: Index structure analysis

```json
{
  "deep": false  // Optional, slower but more detailed
}
```

**Returns**: `{indexStructure, vectorSpace, performance, energy}`

### warp_validate
**Purpose**: Context quality validation

```json
{
  "query": "string",
  "expectedDocs": ["warp_1", "warp_2"],  // Optional
  "threshold": 0.8                        // Optional, default: 0.8
}
```

**Returns**: `{valid, issues[], metrics, suggestions[]}`

### warp_embed
**Purpose**: Text-to-vector embedding

```json
{
  "text": "string"
}
```

**Returns**: `{embedding: float32[], dimension, backend, latencyMs}`

### warp_metrics
**Purpose**: Real-time telemetry

```json
{
  "window": "5m"  // Optional: "1m", "5m", "1h"
}
```

**Returns**: `{timestamp, store, performance, energy}`

## Resources Reference

### warp://stats
Complete store statistics and configuration

**Fields**:
- `storeStats`: totalVectors, totalInserts, totalQueries, compressionRatio
- `indexInfo`: yIndexMode, quantizerType, refinerMode, compressionRatio
- `config`: storePath, pcaMode, tauAdaptive, energyMode

### warp://energy
Energy profile and Honey Badger signals

**Fields**:
- `currentProfile`: "performance", "balanced", "efficiency"
- `tau`: Adaptive refinement threshold (0.0-1.0)
- `gpuEnabled`: Boolean
- `recommendations`: String array

### warp://index
Index component details

**Fields**:
- `yIndex`: mode, size, maxError, windowSize, avgSearchMs
- `pca`: mode, algorithm, driftEvents, avgTransformMs
- `quantizer`: type, compressionRatio, codebookSize, avgDistortion
- `refiner`: mode, avgRefinementMs, gpuDecodes

## Search Hints

### Optimizing for Recall
```json
{
  "probe-scale": "2.0",          // Broader Y-index search
  "candidate-multiplier": "3.0",  // More candidates before refinement
  "probe-min": "20"               // Minimum probes (learned index)
}
```

### Optimizing for Latency
```json
{
  "probe-scale": "0.8",           // Tighter Y-index search
  "candidate-multiplier": "1.3",  // Fewer candidates
  "probe-max": "10"               // Maximum probes
}
```

## Common Workflows

### Debug RAG Context
```javascript
// 1. Search for what Fluxibri retrieved
warp_search({query: "my query", topK: 10})

// 2. Validate quality
warp_validate({query: "my query", threshold: 0.8})

// 3. Check metrics
warp_metrics({window: "5m"})
```

### Optimize Index
```javascript
// 1. Analyze current state
warp_analyze({deep: true})

// 2. Check index details
warp://index

// 3. Experiment with hints
warp_search({
  query: "test",
  hints: {"probe-scale": "1.5"}
})
```

### Monitor Performance
```javascript
// Real-time metrics
warp_metrics({window: "1m"})

// Energy telemetry
warp://energy

// Index health
warp://stats
```

## Metrics Interpretation

### Good Performance
- `avgQueryLatency`: 5-20ms
- `compressionRatio`: >20x
- `cacheHitRate`: >0.7 (if available)

### Needs Attention
- `avgQueryLatency`: >50ms → Check index mode, reduce candidates
- `compressionRatio`: <10x → Review quantizer settings
- `yIndexMode`: "linear" with >10k vectors → Switch to "learned"

### Energy Modes

| Mode | Tau | GPU | Use Case |
|------|-----|-----|----------|
| `performance` | 0.4-0.5 | Yes | Critical queries, offline indexing |
| `balanced` | 0.6-0.7 | Adaptive | General use, good quality/energy trade-off |
| `efficiency` | 0.75-0.85 | No | Battery-powered, edge deployment |

## Error Messages

### "Store not loaded"
→ Check `WARP_STORE_PATH`, ensure store files exist

### "Embedding service unavailable"
→ Set `EMBED_GRPC_ADDR` or `EMBED_ENDPOINT`

### "Invalid params"
→ Check JSON syntax, required fields

### "Method not found"
→ Restart Claude Desktop, verify MCP config

## Environment Variables

```bash
# Required
WARP_STORE_PATH=/path/to/store

# Optional (auto-selected if not set)
EMBED_GRPC_ADDR=localhost:9002
EMBED_ENDPOINT=http://localhost:8080/embed

# Feature flags
WARP_MCP_TELEMETRY=true
WARP_MCP_VALIDATION=true

# Logging
LOG_LEVEL=info  # debug, info, warn, error
LOG_FORMAT=json # json, console
```

## HTTP/SSE Mode

```bash
# Start server
warp-mcp --port 8090

# Test health
curl http://localhost:8090/health

# Send MCP request
curl -X POST http://localhost:8090/mcp \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/list"
  }'
```

## Performance Tips

1. **Warm up cache**: First query is slower (CbCr cache cold)
2. **Batch queries**: Group multiple searches for better GPU utilization
3. **Tune topK**: Lower values = faster queries
4. **Use hints**: Experiment with probe-scale and candidate-multiplier
5. **Monitor tau**: Adaptive tau saves energy on easy queries

## Debugging

### Enable debug logging
```bash
export LOG_LEVEL=debug
warp-mcp
```

### Check store contents
```bash
ls -lh $WARP_STORE_PATH
# Should show: index.gob, video.mp4, metadata.gob, etc.
```

### Test embedding
```javascript
warp_embed({text: "test"})
// Check backend, latency, dimension
```

### Verify metrics
```javascript
warp_metrics({window: "1m"})
// Check totalVectors, totalQueries, avgQueryLatency
```

---

**Quick Reference Version**: 0.1.0
**Last Updated**: 2025-10-21
