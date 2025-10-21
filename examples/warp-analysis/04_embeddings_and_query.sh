#!/bin/bash
# Example 4: Embedding & Query (Tools 4-5)
set -euo pipefail
GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 5: EmbedDocuments"
echo "═══════════════════════════════════════════════════════════════════════"

# Embed multiple documents
echo "📊 Embed documents with L2 normalization"
grpcurl -plaintext \
  -d '{
    "texts": [
      "Warp-Core enables energy-efficient vector search",
      "Product quantization reduces memory by 128x",
      "Learned indices improve query latency"
    ],
    "model": "default",
    "normalize": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/EmbedDocuments | jq '{
    model_used,
    embedding_dimension,
    total_tokens_used,
    embeddings: [.embeddings[] | {tokens_used, text_hash}]
  }'

echo ""
echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 4: QueryVectorStore"
echo "═══════════════════════════════════════════════════════════════════════"
echo ""
echo "Note: Requires running Warp-Core instance at /data/warp.store"
echo "Example usage (when store available):"
echo ""
echo 'grpcurl -plaintext \'
echo '  -d '"'"'{
echo '    "instance_addr": "/data/warp.store",
echo '    "query_vector": [0.1, 0.2, 0.3, ...],
echo '    "k": 10,
echo '    "refinement_mode": "pq"
echo '  }'"'"' \'
echo '  localhost:9095 \'
echo '  warpanalysis.Analysis/QueryVectorStore'
echo ""
