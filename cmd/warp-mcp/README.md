---
title: "Warp-Core MCP Server"
summary: "Model Context Protocol server for Warp-Core vector store inspection and analysis"
updated: 2025-10-21
---

# Warp-Core MCP Server

A Model Context Protocol (MCP) server that exposes Fluxibri's Warp-Core vector store for inspection, analysis, and debugging via Claude Desktop and other MCP clients.

## Overview

Warp-Core is Fluxibri's high-performance context-window vector store used for RAG (Retrieval-Augmented Generation). This MCP server provides tools and resources to:

- **Search** the vector store with custom hints
- **Analyze** index structure and performance
- **Validate** context quality and relevance
- **Inspect** real-time metrics and energy telemetry

## Quick Start

### Local Development (stdio transport)

1. **Build the server**:
   ```bash
   make build-only
   ```

2. **Configure Claude Desktop** (`~/.config/claude/claude_desktop_config.json`):
   ```json
   {
     "mcpServers": {
       "warp-core": {
         "command": "/path/to/fluxibri_core/warp-mcp",
         "env": {
           "WARP_STORE_PATH": "/path/to/fluxibri_core/data/warp/store"
         }
       }
     }
   }
   ```

3. **Restart Claude Desktop** and use the `warp_search` tool

### Docker Deployment (HTTP/SSE transport)

```bash
# Start with main Fluxibri stack
docker-compose -f docker-compose.yml \
               -f deploy/compose.warp-mcp.yml \
               up -d warp-mcp

# Access via HTTP
curl http://localhost:8090/health
```

## MCP Capabilities

### Tools

#### `warp_search`
Search Warp-Core vector store for similar documents.

```javascript
// Example request
{
  "query": "What is latent space reasoning?",
  "topK": 10,
  "hints": {
    "probe-scale": "1.5",
    "candidate-multiplier": "2.0"
  }
}

// Response
{
  "results": [
    {
      "docId": "warp_42",
      "content": "Latent space reasoning reduces token count...",
      "distance": 0.23,
      "score": 0.77,
      "metadata": {"source": "docs/technical/concepts/..."}
    }
  ],
  "stats": {
    "queryTimeMs": 12.3,
    "candidatesFound": 10,
    "totalVectors": 15420
  }
}
```

#### `warp_analyze`
Deep analysis of index structure and performance.

```javascript
{
  "deep": true  // Optional
}

// Returns: indexStructure, vectorSpace, performance, energy
```

#### `warp_validate`
Validate context quality for a query.

```javascript
{
  "query": "energy-aware inference",
  "expectedDocs": ["warp_100", "warp_200"],  // Optional
  "threshold": 0.8
}

// Returns: valid, issues[], metrics, suggestions[]
```

#### `warp_embed`
Compute embedding vector for input text.

```javascript
{
  "text": "vector similarity search"
}

// Returns: embedding[], dimension, backend, latencyMs
```

#### `warp_metrics`
Real-time performance and energy telemetry.

```javascript
{
  "window": "5m"  // 1m, 5m, 1h
}

// Returns: store, performance, energy metrics
```

### Resources

#### `warp://stats`
Store statistics, index configuration, performance metrics.

```javascript
{
  "storeStats": {
    "totalVectors": 15420,
    "totalInserts": 15500,
    "totalQueries": 8934,
    "compressionRatio": 24.3
  },
  "indexInfo": {
    "yIndexMode": "learned",
    "maxError": 1024,
    "quantizerType": "pq",
    "refinerMode": "hybrid"
  },
  "config": {
    "storePath": "/app/data/warp/store",
    "pcaMode": "streaming",
    "tauAdaptive": true
  }
}
```

#### `warp://energy`
Energy profile and Honey Badger signals.

```javascript
{
  "currentProfile": "balanced",
  "tau": 0.65,
  "gpuEnabled": true,
  "recommendations": [
    "Consider 'efficiency' mode - query latency is low"
  ]
}
```

#### `warp://index`
Y-index, PCA, quantizer, refiner component details.

```javascript
{
  "yIndex": {
    "mode": "learned",
    "size": 15420,
    "maxError": 1024,
    "avgSearchMs": 0.8
  },
  "pca": {
    "mode": "streaming",
    "algorithm": "oja",
    "driftEvents": 3
  }
}
```

## Configuration

### Environment Variables

```bash
# Warp-Core store path
WARP_STORE_PATH=/app/data/warp/store

# Embedding backend (auto-selected if not set)
EMBED_GRPC_ADDR=localhost:9002
EMBED_ENDPOINT=http://localhost:8080/embed

# Feature flags
WARP_MCP_TELEMETRY=true
WARP_MCP_VALIDATION=true

# Logging
LOG_LEVEL=info
LOG_FORMAT=json
```

### Command-line Flags

```bash
# stdio mode (default, for Claude Desktop)
warp-mcp

# HTTP/SSE mode (for remote clients)
warp-mcp --port 8090

# Custom store path
warp-mcp --store /custom/path/to/store

# Version
warp-mcp --version
```

## Architecture

```
Claude Desktop (MCP Client)
    ↓ stdio/HTTP
┌──────────────────────────────┐
│ warp-mcp (MCP Server)        │
│  ├─ 5 tools                  │
│  ├─ 3 resources              │
│  └─ JSON-RPC 2.0 protocol    │
└──────────────────────────────┘
    ↓
┌──────────────────────────────┐
│ Warp-Core (Shared Store)     │
│  ├─ warpstore.Store          │ ← Same instance as orchestrator
│  ├─ Y-index (learned/IVF)    │ ← O(log N) candidate selection
│  ├─ PCA+PQ/AVQ compression   │ ← 24x compression
│  └─ Context tree (√N depth)  │ ← Hierarchical clustering
└──────────────────────────────┘
```

## Use Cases

### 1. Debugging RAG Context

```javascript
// Check what documents Fluxibri retrieved for a query
warp_search({
  "query": "energy-aware load balancing",
  "topK": 5
})

// Validate context quality
warp_validate({
  "query": "energy-aware load balancing",
  "threshold": 0.8
})
```

### 2. Index Optimization

```javascript
// Analyze current configuration
warp_analyze({"deep": true})

// Check if learned index is skewed
warp://index  // View maxError, avgSearchMs

// Tune search parameters
warp_search({
  "query": "test",
  "hints": {
    "probe-scale": "2.0",          // Broader search
    "candidate-multiplier": "3.0"   // More candidates
  }
})
```

### 3. Performance Monitoring

```javascript
// Real-time metrics
warp_metrics({"window": "5m"})

// Energy telemetry
warp://energy  // View tau, GPU usage, recommendations
```

### 4. Embedding Testing

```javascript
// Test embedding backend
warp_embed({"text": "sample query"})
// Returns: dimension (384), backend (grpc/http), latencyMs
```

## Integration with Fluxibri

The MCP server shares the same Warp-Core store as the Fluxibri orchestrator:

```yaml
# docker-compose.yml
volumes:
  - warp-data:/app/data/warp        # Orchestrator (read-write)

# deploy/compose.warp-mcp.yml
volumes:
  - warp-data:/app/data/warp:ro     # MCP server (read-only)
```

This allows real-time inspection of the same vectors used for RAG without impacting production performance.

## Development

### Run Tests

```bash
go test ./pkg/warpmcp -v
```

### Build

```bash
make build-only
# Binary: ./warp-mcp
```

### Docker

```bash
docker build -f deploy/Dockerfile.warp-mcp -t fluxibri-warp-mcp .
docker run -p 8090:8090 -v warp-data:/app/data/warp:ro fluxibri-warp-mcp
```

## Troubleshooting

### "Store not loaded"

Ensure WARP_STORE_PATH points to a valid, populated store:
```bash
ls -la $WARP_STORE_PATH
# Should show: index.gob, video.mp4, metadata.gob
```

### "Embedding service unavailable"

Set embedding backend environment variables:
```bash
export EMBED_GRPC_ADDR=localhost:9002
# OR
export EMBED_ENDPOINT=http://localhost:8080/embed
```

### Claude Desktop not seeing tools

1. Check config path: `~/.config/claude/claude_desktop_config.json`
2. Verify binary path in config
3. Restart Claude Desktop completely
4. Check logs: `~/.config/claude/logs/mcp-server-warp-core.log`

## Performance

- **Search latency**: 5-20ms (depending on k and hints)
- **Analyze latency**: <5ms (cached stats)
- **Embed latency**: 10-50ms (depends on backend)
- **Memory**: ~256MB base + store size
- **CPU**: <0.5 core average

## Security

- **Read-only access**: MCP server cannot modify vectors
- **No authentication**: Intended for local development only
- **HTTP mode**: For trusted networks only (no TLS)

For production deployments, use stdio transport with local Claude Desktop.

## Related Documentation

- [Warp-Core Architecture](../../docs/technical/concepts/Warp_Core_Foundations_and_Implementation.md)
- [Integration Status](../../pkg/warpmcp/INTEGRATION.md)
- [MCP Protocol Spec](https://spec.modelcontextprotocol.io/)

## License

AGPL-3.0-or-later

---

**Version**: 0.1.0
**Status**: Beta
**Last Updated**: 2025-10-21
