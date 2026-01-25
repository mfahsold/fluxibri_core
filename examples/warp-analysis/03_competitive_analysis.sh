#!/bin/bash
# Example 3: Competitive Analysis (Tool 3)
set -euo pipefail
GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 3: CompetitiveAnalysis"
echo "═══════════════════════════════════════════════════════════════════════"

# Full competitive analysis
echo "📊 Full market comparison against FAISS, ScaNN, HNSW, DiskANN"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "analysis_type": "full",
    "competitors": ["faiss", "scann", "hnsw", "diskann"],
    "include_details": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/CompetitiveAnalysis | jq .

echo ""
echo "💡 Key Insights:"
echo "  • Warp-Core: Unique energy + compression combination"
echo "  • FAISS: High QPS (50k), no energy focus"
echo "  • ScaNN: Fastest QPS (100k), complex setup"
echo "  • HNSW: Dynamic updates, lower performance"
echo "  • DiskANN: Hybrid RAM/SSD approach"
echo ""
