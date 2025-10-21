---
title: "Warp-Core Analysis MCP Server"
summary: "gRPC-based MCP tool for analyzing Warp-Core implementation roadmap, validating energy models, and competitive positioning"
updated: 2025-10-21
---

# Warp-Core Analysis MCP Server

A **gRPC-based Model Context Protocol (MCP) server** that exposes powerful analysis tools for Warp-Core vector search system. Integrates seamlessly with LocalAI+Ollama for LLM-driven analysis and planning.

## Features

### Three Core Analysis Tools

1. **AnalyzeImplementationRoadmap**
   - Track implementation progress
   - Estimate remaining effort
   - Identify dependencies and risks
   - Data source: Git history + codebase analysis

2. **ValidateEnergyModel**
   - Verify energy cost assumptions
   - Real-time Prometheus telemetry integration
   - Hardware-specific calibration
   - Confidence interval computation

3. **CompetitiveAnalysis**
   - Compare vs FAISS, ScaNN, HNSW, DiskANN, etc.
   - Market fit analysis by use case
   - Positioning statements
   - Data source: Academic papers + official benchmarks

### Integration Points

- **gRPC Protocol**: Standard service definitions in `analysis.proto`
- **MCP Bridge**: Compatible with Claude Code and other MCP clients
- **Docker Compose**: Runs alongside Prometheus, Ollama, LocalAI
- **Prometheus**: Optional telemetry for energy validation

## Quick Start

### 1. Build

```bash
cd /home/codeai/fluxibri_core

# Generate proto stubs
protoc --go_out=. --go-grpc_out=. pkg/warpanalysis/analysis.proto

# Build MCP server
go build -o warp-analysis-mcp ./cmd/warp-analysis-mcp
```

### 2. Run

```bash
# Standalone
./warp-analysis-mcp

# Or in Docker
docker-compose -f docker-compose.yml -f deploy/compose.warp-analysis.yml up -d warp-analysis-mcp

# Check health
grpcurl -plaintext localhost:9095 grpc.health.v1.Health/Check
```

### 3. Query

```bash
# List services
grpcurl -plaintext localhost:9095 list

# Example: Analyze roadmap
grpcurl -plaintext -d '{
  "filter": ["pending", "in_progress"],
  "include_metrics": true
}' localhost:9095 warpanalysis.Analysis/AnalyzeImplementationRoadmap

# Example: Validate energy
grpcurl -plaintext -d '{
  "hardware_profile": "arm64",
  "test_vectors": 10000,
  "validate_against_telemetry": true
}' localhost:9095 warpanalysis.Analysis/ValidateEnergyModel

# Example: Competitive analysis
grpcurl -plaintext -d '{
  "analysis_type": "full",
  "include_details": true
}' localhost:9095 warpanalysis.Analysis/CompetitiveAnalysis
```

## Architecture

```
cmd/warp-analysis-mcp/
├── main.go              # Entry point, gRPC server setup
└── server.go            # MCP transport (stub)

pkg/warpanalysis/
├── analysis.proto       # Service definitions
├── service.go           # AnalysisService implementation
├── roadmap_planner.go   # Roadmap analysis logic
├── energy_validator.go  # Energy cost validation
├── competitive_analyzer.go # Market positioning
├── doc.go               # Package documentation
└── (generated files from protoc)

deploy/
├── Dockerfile.warp-analysis   # Container image
├── compose.warp-analysis.yml  # Docker Compose service
└── competitor-data.json       # Static benchmark data
```

## Configuration

### Environment Variables

```bash
# Server
LOG_LEVEL=info                              # Log level
WARP_ANALYSIS_GRPC_PORT=9095               # gRPC port
WARP_ANALYSIS_METRICS_PORT=9096            # Health/metrics port

# Data Sources
PROMETHEUS_URL=http://prometheus:9090      # Prometheus endpoint
FLUXIBRI_REPO_PATH=/app/repo               # Auto-detected if not set
COMPETITOR_DATA_PATH=/app/competitor-data.json

# Optional: LLM Integration
OLLAMA_BASE_URL=http://ollama:11434
LOCALAI_BASE_URL=http://localai:8080
```

### Docker Compose Example

```yaml
services:
  warp-analysis-mcp:
    build:
      context: .
      dockerfile: deploy/Dockerfile.warp-analysis
    ports:
      - "9095:9095"  # gRPC
      - "9096:9096"  # Metrics
    volumes:
      - .:/app/repo:ro
      - ./deploy/competitor-data.json:/app/competitor-data.json:ro
    environment:
      - LOG_LEVEL=info
      - PROMETHEUS_URL=http://prometheus:9090
    depends_on:
      - prometheus
```

## Data Sources

### Analysis Data

**Roadmap Planner**:
- Git history: Extract task completion rates
- Test coverage: Scan `pkg/warpstore/*_test.go` files
- Documentation: Parse `docs/technical/` for status
- Hardcoded defaults: 10 major phases from CLAUDE.md analysis

**Energy Validator**:
- Hardware assumptions: Per-device cost models (ARM64, x86, GPU)
- Prometheus metrics: `warp_*` metrics for validation
- Calibration database: Stored as environment or config

**Competitive Analyzer**:
- Competitor specs: Hardcoded in `loadCompetitorData()` from academic papers
- Market data: Use case analysis tables
- Warp-Core positioning: Dynamically computed

### Data Freshness

- Roadmap data: **Real-time** (analyzed on each query)
- Competitor data: **Static** (update `deploy/competitor-data.json` manually or via CI)
- Prometheus metrics: **Optional** (queries disabled if Prometheus unavailable)

## API Reference

### RoadmapRequest

```protobuf
message RoadmapRequest {
  repeated string filter = 1;        // ["pending", "in_progress", "completed"]
  bool include_metrics = 2;           // Include aggregate metrics
  bool estimate_effort = 3;           // Compute effort estimates
  bool include_dependencies = 4;      // Show task dependencies
}
```

### EnergyValidationRequest

```protobuf
message EnergyValidationRequest {
  string hardware_profile = 1;       // "arm64", "x86", "gpu"
  int32 test_vectors = 2;            // Test corpus size
  map<string, double> assumed_costs = 3;  // Cost overrides
  bool validate_against_telemetry = 4;    // Query Prometheus
  string prometheus_url = 5;         // Override Prometheus URL
}
```

### CompetitiveAnalysisRequest

```protobuf
message CompetitiveAnalysisRequest {
  string analysis_type = 1;          // "full", "compare_qps", "compare_memory", "compare_market_fit"
  repeated string competitors = 2;   // ["faiss", "scann", "hnsw", "diskann"]
  bool include_details = 3;          // Include reasoning
}
```

## Performance

| Operation | Typical Latency | Notes |
|-----------|-----------------|-------|
| AnalyzeImplementationRoadmap | 200-500ms | Scans git + files |
| ValidateEnergyModel | 500ms-1s | May block on Prometheus |
| CompetitiveAnalysis | 100-200ms | Static data in memory |
| gRPC overhead | <100ms | Network + processing |

**Concurrency**: Limited by CPU (no explicit rate limiting)

## Integration with LocalAI+Ollama

### Via MCP Bridge

```bash
# Register with Claude Code
mcp install warp-analysis \
  --transport=grpc \
  --address=localhost:9095
```

### Programmatic (Python)

```python
import grpc
from warpanalysis import analysis_pb2, analysis_pb2_grpc

async def get_roadmap_analysis():
    async with grpc.aio.insecure_channel('localhost:9095') as channel:
        stub = analysis_pb2_grpc.AnalysisStub(channel)
        request = analysis_pb2.RoadmapRequest(
            filter=['pending'],
            include_metrics=True
        )
        response = await stub.AnalyzeImplementationRoadmap(request)
        return response
```

## Testing

### Unit Tests

```bash
# Run all tests
go test ./pkg/warpanalysis/...

# Specific test
go test -run TestRoadmapPlanner ./pkg/warpanalysis/...

# With verbose output
go test -v ./pkg/warpanalysis/...
```

### Manual gRPC Testing

```bash
# Invoke method directly
grpcurl -plaintext \
  -d @ localhost:9095 \
  warpanalysis.Analysis/AnalyzeImplementationRoadmap < request.json

# List available methods
grpcurl -plaintext localhost:9095 describe warpanalysis.Analysis
```

### Integration Test

```bash
# Full stack in docker
docker-compose -f docker-compose.yml \
  -f deploy/compose.warp-analysis.yml \
  up -d

# Wait for service to be ready
sleep 10

# Test all three tools
./scripts/test_warp_analysis.sh
```

## Development

### Adding New Tools

1. **Define in proto**:
   ```protobuf
   service Analysis {
     rpc MyTool(MyRequest) returns (MyResponse);
   }
   ```

2. **Regenerate stubs**:
   ```bash
   protoc --go_out=. --go-grpc_out=. pkg/warpanalysis/analysis.proto
   ```

3. **Implement in Go**:
   ```go
   func (s *AnalysisService) MyTool(ctx context.Context, req *MyRequest) (*MyResponse, error) {
     // Implementation
   }
   ```

4. **Test**:
   ```bash
   go test ./pkg/warpanalysis/...
   ```

### Updating Competitor Data

Edit `deploy/competitor-data.json`:

```json
{
  "competitors": {
    "new_competitor": {
      "name": "New Competitor",
      "qps_1m": 50000,
      "recall_at_10": 0.95,
      ...
    }
  }
}
```

Rebuild and restart:

```bash
docker-compose down warp-analysis-mcp
docker-compose build --no-cache warp-analysis-mcp
docker-compose up -d warp-analysis-mcp
```

## Troubleshooting

### "connection refused" when calling gRPC

```bash
# Check if service is running
docker-compose ps warp-analysis-mcp

# Check logs
docker-compose logs warp-analysis-mcp

# Verify port
netstat -tlnp | grep 9095
```

### Prometheus metrics not available

```bash
# Check if Prometheus is running
curl http://prometheus:9090/api/v1/query?query=up

# Verify service is querying Prometheus
docker-compose logs warp-analysis-mcp | grep prometheus

# Service gracefully degrades without Prometheus
```

### Proto files not compiling

```bash
# Install protoc and Go plugins
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Regenerate
protoc --go_out=. --go-grpc_out=. pkg/warpanalysis/analysis.proto
```

## Documentation

- **User Guide**: `docs/technical/guides/Warp_Analysis_MCP_User_Guide.md`
- **Analysis Report**: `docs/technical/reports/Warp_Core_Comprehensive_Analysis_Report.md`
- **Architecture**: `CLAUDE.md` (repo overview)
- **Roadmap**: Task descriptions in `roadmap_planner.go`

## License

SPDX-License-Identifier: AGPL-3.0-or-later

Copyright 2025 The Fluxibri Authors

## Contributing

See `AGENTS.md` for contribution guidelines. All PRs must:
- Include tests
- Follow Go code style
- Update docs if changing behavior
- Reference related issues

## Support

- **Issues**: GitHub Issues (link to repo)
- **Questions**: Check `docs/technical/`
- **Development**: See "Development" section above
