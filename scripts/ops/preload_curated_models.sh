#!/bin/bash
# Preload Curated Models for Exo Distributed Inference
# 3-model strategy:
#  1. MICRO:        phi-2 (2.7B) - tests, embeddings, fast iteration
#  2. ALLPURPOSE:   mistral-7b (7B) - balanced, Schweizertaschenmesser
#  3. DISTRIBUTED:  llama-3.1-70b (70B) - sharding across 4 nodes

set -e

EXO_API_URL="http://exo-api.kubeai-system.svc.cluster.local:80/v1/chat/completions"
NAMESPACE="kubeai-system"

# 3 Curated Models
MICRO_MODEL="phi-2"
ALLPURPOSE_MODEL="mistral-7b-instruct"
DISTRIBUTED_MODEL="llama-3.1-70b"

MODELS=("$MICRO_MODEL" "$ALLPURPOSE_MODEL" "$DISTRIBUTED_MODEL")

echo "============================================"
echo "Exo Curated Model Preload"
echo "============================================"
echo ""
echo "Strategy:"
echo "  1. MICRO        : $MICRO_MODEL (2.7B) - tests & embeddings"
echo "  2. ALLPURPOSE   : $ALLPURPOSE_MODEL (7B) - versatile"
echo "  3. DISTRIBUTED  : $DISTRIBUTED_MODEL (70B) - sharded"
echo ""
echo "API: $EXO_API_URL"
echo ""

# Check if exo pods are running
POD_COUNT=$(kubectl -n "$NAMESPACE" get pods -l app=exo --no-headers 2>/dev/null | wc -l)
if [ "$POD_COUNT" -lt 4 ]; then
  echo "⚠️  Warning: Found $POD_COUNT Exo pods, expected 4"
fi
echo "✓ Found $POD_COUNT Exo pods"
echo ""

# Monitor memory before
echo "=== Memory BEFORE Preload ==="
kubectl top pods -n "$NAMESPACE" -l app=exo --sort-by=memory 2>&1 | head -6
TOTAL_MEM_BEFORE=$(kubectl top pods -n "$NAMESPACE" -l app=exo --no-headers 2>&1 | awk '{sum+=$2} END {print sum}')
echo "Total: ${TOTAL_MEM_BEFORE}Mi"
echo ""

# Preload models
echo "=== Triggering Model Downloads ==="
for model in "${MODELS[@]}"; do
  echo ""
  echo "Preloading: $model"
  echo "  Sending request with max_tokens=1 (minimal)..."
  
  START=$(date +%s)
  RESPONSE=$(timeout 120 curl -s -X POST "$EXO_API_URL" \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"$model\",
      \"messages\": [{\"role\": \"user\", \"content\": \"test\"}],
      \"max_tokens\": 1
    }" 2>&1) || true
  END=$(date +%s)
  ELAPSED=$((END - START))
  
  if echo "$RESPONSE" | grep -q "choices"; then
    echo "  ✓ Success! Response time: ${ELAPSED}s"
  else
    echo "  ⚠️  Model still loading (normal for first request, may take 1-5 min)"
    echo "  Response preview: $(echo "$RESPONSE" | head -c 100)"
  fi
done

echo ""
echo "=== Memory AFTER Preload Requests ==="
sleep 5
kubectl top pods -n "$NAMESPACE" -l app=exo --sort-by=memory 2>&1 | head -6
TOTAL_MEM_AFTER=$(kubectl top pods -n "$NAMESPACE" -l app=exo --no-headers 2>&1 | awk '{sum+=$2} END {print sum}')
DELTA=$((TOTAL_MEM_AFTER - TOTAL_MEM_BEFORE))
echo "Total: ${TOTAL_MEM_AFTER}Mi (Δ +${DELTA}Mi)"
echo ""

echo "=== Next Steps ==="
echo "1. Wait 2-5 minutes for models to fully download"
echo "2. Monitor memory: kubectl top pods -n $NAMESPACE -l app=exo --watch"
echo "3. Test once loaded: curl -X POST $EXO_API_URL \\"
echo "     -d '{\"model\": \"$ALLPURPOSE_MODEL\", \"messages\": [...]}'"
echo ""
echo "✓ Preload triggered!"
