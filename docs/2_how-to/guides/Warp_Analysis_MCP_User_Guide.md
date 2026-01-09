---
title: "Warp-Core Analysis MCP Tool User Guide"
updated: 2026-01-09
---

# Warp-Core Analysis MCP Tool User Guide

**Warp-Core Analysis MCP** is a gRPC-based service that exposes three
powerful tools for analyzing Fluxibri's implementation roadmap,
validating energy models, and understanding competitive positioning. It
integrates seamlessly with ollama+Ollama for LLM-driven analysis.

------------------------------------------------------------------------

# # Quick Start (5 minutes)

# ## 1. Start the Service

Using docker-compose:

``` bash
# Include the Warp-Analysis service in your compose stack
docker-compose -f docker-compose.yml -f deploy/compose.warp-analysis.yml up -d warp-analysis-mcp

# Verify service health
docker-compose ps warp-analysis-mcp
docker-compose logs warp-analysis-mcp
```

Or build and run directly:

``` bash
cd /home/codeai/fluxibri_core
go build -o warp-analysis-mcp ./cmd/warp-analysis-mcp
./warp-analysis-mcp
# Service listens on :9095 (gRPC), :9096 (metrics)
```

# ## 2. Query a Tool

Using `grpcurl`:

``` bash
# Install grpcurl (if needed)
go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest

# List available services
grpcurl -plaintext localhost:9095 list

# Call AnalyzeImplementationRoadmap
grpcurl -plaintext -d '{
  "filter": ["pending", "in_progress"],
  "include_metrics": true,
  "estimate_effort": true
}' localhost:9095 warpanalysis.Analysis/AnalyzeImplementationRoadmap
```

------------------------------------------------------------------------

# # Tools Overview

# ## Tool 1: AnalyzeImplementationRoadmap

**Purpose**: Track implementation progress and estimate remaining effort

**Input**:

``` json
{
  "filter": ["pending", "in_progress", "completed"],  // Optional
  "include_metrics": true,                             // Include aggregate metrics
  "estimate_effort": true,                             // Compute effort estimates
  "include_dependencies": true                         // Show task dependencies
}
```

**Output**:

``` json
{
  "tasks": [
    {
      "id": "streaming_pca",
      "title": "Streaming PCA + Memvid encode",
      "description": "...",
      "status": "completed",
      "completion_percent": 100,
      "estimated_days": 5,
      "dependencies": [],
      "risk_level": "low",
      "risk_notes": "Core foundation, already implemented"
    },
    // ... more tasks
  ],
  "metrics": {
    "overall_completion_percent": 62.5,
    "total_tasks": 10,
    "completed_tasks": 3,
    "in_progress_tasks": 2,
    "pending_tasks": 5,
    "total_estimated_days": 56,
    "days_completed": 15
  },
  "analysis_date": "2025-10-21T14:30:00Z",
  "data_source": "combined"
}
```

**Use Cases**: - Status reports for stakeholders - Resource planning
(estimate timeline for pending work) - Risk assessment (identify
high-risk tasks) - Dependency analysis (see what blocks what)

**Example**: View pending critical-path items:

``` bash
grpcurl -plaintext -d '{
  "filter": ["pending"],
  "include_metrics": true,
  "estimate_effort": true
}' localhost:9095 warpanalysis.Analysis/AnalyzeImplementationRoadmap
```

------------------------------------------------------------------------

# ## Tool 2: ValidateEnergyModel

**Purpose**: Validate energy cost assumptions against real telemetry

**Input**:

``` json
{
  "hardware_profile": "arm64",           // "arm64", "x86", "gpu"
  "test_vectors": 10000,                 // Number of test vectors
  "assumed_costs": {                     // Optional cost overrides
    "gpu_decode_uj": 10.0,
    "cpu_op_nj": 1.0,
    "memory_access_nj": 5.0
  },
  "validate_against_telemetry": true,   // Query Prometheus for validation
  "prometheus_url": "http://prometheus:9090"
}
```

**Output**:

``` json
{
  "measurements": [
    {
      "device_type": "gpu",
      "assumed_cost": 10.0,
      "actual_cost": 9.2,
      "error_percent": 8.0,
      "notes": "Based on 1000 GPU decode operations"
    },
    {
      "device_type": "cpu",
      "assumed_cost": 1.0,
      "actual_cost": 1.15,
      "error_percent": 15.0,
      "notes": "Based on 2000 CPU operations"
    }
  ],
  "breakdown": {
    "gpu_decode_energy": 9.2,
    "cpu_refinement_energy": 0.023,
    "memory_access_energy": 0.050,
    "total_energy": 9.273
  },
  "confidence_interval_lower": 8.345,
  "confidence_interval_upper": 10.201,
  "calibration_recommendations": [
    "Energy model assumptions validated successfully",
    "Current settings are well-calibrated for this hardware",
    "Consider WARP_ENERGY_PROFILE=eco for power-constrained scenarios"
  ],
  "all_assumptions_valid": true,
  "validation_date": "2025-10-21T14:35:00Z"
}
```

**Use Cases**: - Pre-deployment energy model validation -
Hardware-specific tuning (ARM64 vs x86 vs GPU) - Calibrating energy
budgets for embedded systems - Validating "4,760× energy reduction"
claims

**Example**: Validate energy on ARM64 hardware:

``` bash
grpcurl -plaintext -d '{
  "hardware_profile": "arm64",
  "test_vectors": 50000,
  "validate_against_telemetry": true,
  "prometheus_url": "http://localhost:9090"
}' localhost:9095 warpanalysis.Analysis/ValidateEnergyModel
```

------------------------------------------------------------------------

# ## Tool 3: CompetitiveAnalysis

**Purpose**: Analyze market positioning vs competitors

**Input**:

``` json
{
  "analysis_type": "full",                    // "compare_qps", "compare_memory", "compare_market_fit", "full"
  "competitors": ["faiss", "scann", "hnsw"],  // Leave empty for all
  "include_details": true                     // Include reasoning
}
```

**Output**:

``` json
{
  "comparison": {
    "specs": [
      {
        "name": "Warp-Core",
        "qps_1m": 8400,
        "recall_at_10": 0.95,
        "memory_mb_1m": 500,
        "compression_ratio": 50,
        "energy_efficient": "yes",
        "best_for": "edge, semantic search, energy-constrained",
        "url": "..."
      },
      // ... competitor specs
    ],
    "metric_names": ["QPS@1M", "Recall@10", "Memory(MB)", "Compression", "Energy-Efficient"],
    "warp_core_position": {
      "qps": "conservative",
      "memory": "excellent",
      "energy": "unique",
      "compression": "high"
    }
  },
  "market_fit": [
    {
      "use_case": "edge",
      "competitor_scores": {"faiss": 0.3, "scann": 0.2, "hnsw": 0.4, "diskann": 0.6, "warp-core": 0.95},
      "warp_core_score": 0.95,
      "reasoning": [
        "Warp-Core excels with energy-aware scheduling",
        "Compression reduces model deployment size",
        "GPU optional, CPU-efficient fallbacks"
      ]
    },
    // ... more use cases
  ],
  "key_findings": [
    "Warp-Core uniquely combines video compression + energy scheduling",
    "No public project unifies YCbCr + learned indices + power-aware GPU gating",
    "Compression advantage: 50-100× vs FAISS/ScaNN baseline",
    "Trade-off: ~10% QPS reduction vs FAISS for 50× memory savings",
    "Strong fit for edge_ai: Warp-Core score 0.95"
  ],
  "analysis_date": "2025-10-21T14:40:00Z"
}
```

**Use Cases**: - Marketing material generation (positioning
statements) - Sales enablement (competitive talking points) - Strategic
decisions (where to focus development) - Market fit analysis (which
segments to target)

**Example**: Compare QPS and memory efficiency:

``` bash
grpcurl -plaintext -d '{
  "analysis_type": "full",
  "competitors": ["faiss", "scann", "hnsw", "diskann"],
  "include_details": true
}' localhost:9095 warpanalysis.Analysis/CompetitiveAnalysis
```

------------------------------------------------------------------------

# # Integration with ollama+Ollama

# ## MCP Protocol Bridge

The service exposes a **MCP-compatible interface** for local LLMs:

``` bash
# Run with MCP client (e.g., Claude Code via MCP bridge)
mcp install warp-analysis \
  --transport=grpc \
  --address=localhost:9095
```

# ## Example: Ollama + Claude Integration

``` python
from ollama import Client
import grpc
from warpanalysis import analysis_pb2_grpc

# Query LLM for analysis
client = Client(host="http://localhost:11434")
response = client.generate(
    model="mistral",
    prompt="""
    Using the Warp-Core Analysis MCP tool, analyze:
        1. What's the current roadmap completion status?
        2. Which tasks have high risk?
        3. How does Warp-Core compare to FAISS in edge scenarios?

    Call tools as needed to answer these questions.
    """
)
```

# ## Example: Interactive Analysis Script

``` bash
# !/bin/bash

echo "=== Warp-Core Analysis Report ==="
echo ""

echo "1. Roadmap Status:"
grpcurl -plaintext -d '{
  "filter": ["pending", "in_progress"],
  "include_metrics": true
}' localhost:9095 warpanalysis.Analysis/AnalyzeImplementationRoadmap | jq '.metrics'

echo ""
echo "2. Energy Validation:"
grpcurl -plaintext -d '{
  "hardware_profile": "arm64",
  "test_vectors": 10000,
  "validate_against_telemetry": true
}' localhost:9095 warpanalysis.Analysis/ValidateEnergyModel | jq '.all_assumptions_valid'

echo ""
echo "3. Market Fit (Edge AI):"
grpcurl -plaintext -d '{
  "analysis_type": "compare_market_fit",
  "competitors": ["faiss", "scann", "hnsw"],
  "include_details": true
}' localhost:9095 warpanalysis.Analysis/CompetitiveAnalysis | jq '.market_fit[] | select(.use_case=="edge")'
```

------------------------------------------------------------------------

# # Configuration

# ## Environment Variables

``` bash
# Server Configuration
LOG_LEVEL=info                           # Log level (debug, info, warn, error)
WARP_ANALYSIS_GRPC_PORT=9095            # gRPC server port
WARP_ANALYSIS_METRICS_PORT=9096         # Metrics/health port

# Data Sources
PROMETHEUS_URL=http://prometheus:9090   # Prometheus endpoint
FLUXIBRI_REPO_PATH=/app/repo            # Repo root (auto-detected if not set)
COMPETITOR_DATA_PATH=/app/competitor-data.json

# Optional: ollama/Ollama Integration
OLLAMA_BASE_URL=http://ollama:11434
ollama_BASE_URL=http://ollama:8080
```

# ## Docker Compose Override

``` yaml
environment:
  LOG_LEVEL: debug
  PROMETHEUS_URL: http://prometheus:9090
  WARP_ANALYSIS_GRPC_PORT: 9095
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Service Won't Start

``` bash
# Check logs
docker-compose logs warp-analysis-mcp

# Verify ports aren't in use
lsof -i :9095
lsof -i :9096

# Try manual build
cd /home/codeai/fluxibri_core
go build -v ./cmd/warp-analysis-mcp
```

# ## gRPC Connection Refused

``` bash
# Ensure service is healthy
grpcurl -plaintext localhost:9095 grpc.health.v1.Health/Check

# Check firewall
sudo ufw allow 9095/tcp
sudo ufw allow 9096/tcp
```

# ## Prometheus Metrics Not Fetching

``` bash
# Verify Prometheus is accessible
curl http://prometheus:9090/api/v1/query?query=warp_gpu_scratch_in_use_bytes

# Check service logs
docker-compose logs warp-analysis-mcp | grep prometheus
```

# ## Analysis Results Outdated

The service analyzes the **local codebase** at query time: - Git history
scanned for completion rates - Tests counted for coverage estimates -
Docs parsed for task descriptions

To refresh:

``` bash
# Restart service (re-scans codebase)
docker-compose restart warp-analysis-mcp

# Or re-clone latest code (if in container)
```

------------------------------------------------------------------------

# # Advanced: Custom Analysis

# ## Extending with New Tools

To add a new analysis tool:

1.  Add to `pkg/warpanalysis/analysis.proto`:

``` protobuf
service Analysis {
  rpc MyCustomAnalysis(CustomRequest) returns (CustomResponse);
}
```

2.  Implement in Go:

``` go
func (s *AnalysisService) MyCustomAnalysis(ctx context.Context, req *CustomRequest) (*CustomResponse, error) {
  // Implementation
}
```

3.  Rebuild and test:

``` bash
protoc --go_out=. --go-grpc_out=. pkg/warpanalysis/analysis.proto
go build ./cmd/warp-analysis-mcp
```

# ## Calling from Python

``` python
import grpc
from warpanalysis import analysis_pb2, analysis_pb2_grpc

channel = grpc.aio.secure_channel('localhost:9095', grpc.aio.ssl_channel_credentials())
stub = analysis_pb2_grpc.AnalysisStub(channel)

request = analysis_pb2.RoadmapRequest(
    filter=['pending'],
    include_metrics=True
)
response = await stub.AnalyzeImplementationRoadmap(request)
print(f"Completion: {response.metrics.overall_completion_percent}%")
```

------------------------------------------------------------------------

# # Performance & Limits

  Metric                 Target    Notes
  ---------------------- --------- -------------------------------
  Roadmap analysis       \<500ms   Fast git/file scanning
  Energy validation      \<1s      May block on Prometheus query
  Competitive analysis   \<200ms   Static data loaded in memory
  gRPC latency           \<100ms   Network + processing
  Concurrent requests    10+       Resource-constrained by CPU

------------------------------------------------------------------------

# # Support & Feedback

-   **Issues**: Report bugs in GitHub
-   **Questions**: Check `docs/4_explanation/warp_core/`
-   **Contributions**: PRs welcome (follow AGENTS.md)

------------------------------------------------------------------------

# # See Also

-   `docs/4_explanation/concepts/Warp_Core_Foundations_and_Implementation.md`
-   `docs/3_reference/performance/Warp_Core_Vector_Index_Analysis_2025-10-04.md`
-   `docs/3_reference/benchmarks/Warp_Core_Benchmark_Results_2025-10-02.md`
-   `docs/3_reference/benchmarks/Warp_Core_Competitive_Landscape.md`
