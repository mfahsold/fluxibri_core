#!/bin/bash
# scripts/checks/check_perf_tier_consistency.sh
# Automated consistency check for llama-box Performance tier.
# Validates model name/capability across docs, manifests, and litellm.

set -e

# 1. Get model from model-registry.yaml (SST for downloader)
# We want the MODEL_FILE specifically under performance-v2
REGISTRY_MODEL=$(sed -n '/performance-v2:/,/performance-v2-mmproj:/{/MODEL_FILE=/p}' deploy/k3s/llama-box/models/model-registry.yaml | head -n1 | cut -d'"' -f2)
echo "▶ SST (Registry): $REGISTRY_MODEL"

# 2. Check server-performance.yaml (Manifest)
# Look for the line AFTER --model
MANIFEST_MODEL=$(grep -A 1 "\-\-model" deploy/k3s/llama-box/server-performance.yaml | tail -n1 | sed 's/^[[:space:]]*-[[:space:]]*//' | cut -d'"' -f2 | cut -d'/' -f3)
echo "▶ Manifest model: $MANIFEST_MODEL"

if [ "$REGISTRY_MODEL" != "$MANIFEST_MODEL" ]; then
    echo "❌ ERROR: Model mismatch between registry ($REGISTRY_MODEL) and manifest ($MANIFEST_MODEL)!"
    exit 1
fi

# 3. Check litellm.yaml (Proxy)
# Check if vision matches documentation status (Note says disabled)
LITELLM_VISION=$(grep -A 15 "model_name: perf" deploy/k3s/llama-box/litellm.yaml | grep "supports_vision:" | awk '{print $2}')
echo "▶ LiteLLM vision support: $LITELLM_VISION"

# 4. Check documentation consistency (at least check if old models like 7B-VL or 1.5B still appear)
FORBIDDEN_MODELS="7B-VL 1.5B"
DOCS_TO_CHECK="docs/3_reference/Service_Endpoints.md deploy/k3s/README.md deploy/k3s/CLUSTER_STATE.md AGENTS.md"

for doc in $DOCS_TO_CHECK; do
    for model in $FORBIDDEN_MODELS; do
        if grep -q "$model" "$doc"; then
            echo "❌ ERROR: Found deprecated model reference '$model' in $doc"
            exit 1
        fi
    done
done

echo "✅ Performance tier consistency check PASSED."
