#!/bin/bash
# Example 5: Optimization (Tool 7)
set -euo pipefail
GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 7: OptimizeRetrievalPipeline"
echo "═══════════════════════════════════════════════════════════════════════"

echo ""
echo "📊 Optimize for latency (target: 50ms)"
grpcurl -plaintext \
  -d '{
    "instance_addr": "/nonexistent",
    "constraint": "latency",
    "target": 50.0,
    "sample_size": 100
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/OptimizeRetrievalPipeline | jq '{
    strategy,
    recommendations: [.recommendations[] | {
      parameter,
      current_value,
      recommended_value,
      confidence_score,
      estimated_impact
    }],
    aggregate_impact
  }'

echo ""
echo "📊 Optimize for energy (target: 0.05µJ)"
grpcurl -plaintext \
  -d '{
    "instance_addr": "/nonexistent",
    "constraint": "energy",
    "target": 0.05,
    "sample_size": 100
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/OptimizeRetrievalPipeline | jq '.strategy'

echo ""
echo "📊 Optimize for recall (target: 0.98)"
grpcurl -plaintext \
  -d '{
    "instance_addr": "/nonexistent",
    "constraint": "recall",
    "target": 0.98,
    "sample_size": 100
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/OptimizeRetrievalPipeline | jq '.strategy'

echo ""
echo "💡 Strategies:"
echo "  - aggressive: Large impact changes"
echo "  - balanced: Trade-off optimizations"
echo "  - conservative: Minimal recall loss"
echo ""
