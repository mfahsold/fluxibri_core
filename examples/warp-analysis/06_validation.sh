#!/bin/bash
# Example 6: Context Quality Validation (Tool 8)
set -euo pipefail
GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 8: ValidateContextQuality"
echo "═══════════════════════════════════════════════════════════════════════"

echo ""
echo "📊 Validate context quality with gold-standard documents"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "instance_addr": "/nonexistent",
    "sample_queries": [
      "energy efficient vector search",
      "product quantization memory",
      "learned indices latency"
    ],
    "gold_standard_docs": [
      "doc_0",
      "doc_1",
      "doc_2"
    ],
    "include_detailed_analysis": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/ValidateContextQuality | jq '{
    metrics: {
      recall_at_1: .metrics.recall_at_1,
      recall_at_10: .metrics.recall_at_10,
      ndcg_at_10: .metrics.ndcg_at_10,
      mrr: .metrics.mrr
    },
    overall_quality_score: .overall_quality_score,
    recommendation: .recommendation,
    issues: [.issues[] | {issue_type, severity, description}]
  }'

echo ""
echo "💡 Quality Metrics:"
echo "  • Recall@K: Percentage of gold docs found in top-K"
echo "  • NDCG@10: Ranking quality (1.0 = perfect)"
echo "  • MRR: Position of first gold document"
echo ""
echo "Recommendations:"
echo "  - ready: Quality > 0.8, no issues"
echo "  - needs_refresh: Quality < 0.7, moderate issues"
echo "  - needs_rebuild: Critical issues detected"
echo ""
