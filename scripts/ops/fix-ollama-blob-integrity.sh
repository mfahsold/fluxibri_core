#!/usr/bin/env bash
# fix-ollama-blob-integrity.sh - Auto-fetch missing Ollama model layer blobs
# Generalized helper to resolve digest mismatch errors (empty blob files)
set -euo pipefail

NAMESPACE="${1:-exo-system}"
DEPLOYMENT="${2:-ollama-cpu}"
REGISTRY="${3:-https://registry.ollama.ai}"

info() { echo -e "\033[1;34m[info]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
err()  { echo -e "\033[1;31m[err ]\033[0m $*"; }

# Ensure deployment exists
if ! kubectl get deploy "$DEPLOYMENT" -n "$NAMESPACE" >/dev/null 2>&1; then
  err "Deployment $DEPLOYMENT not found in namespace $NAMESPACE"
  exit 1
fi

POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  warn "No running pod yet. Waiting for rollout..."
  kubectl rollout status deployment/"$DEPLOYMENT" -n "$NAMESPACE" --timeout=300s
  POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
    -o jsonpath='{.items[0].metadata.name}')
fi

info "Using pod: $POD"

kexec() {
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -lc "$*"
}

# Ensure curl is available
if ! kexec "command -v curl >/dev/null 2>&1"; then
  info "Installing curl (one-time)..."
  kexec "apt-get update && apt-get install -y curl ca-certificates && rm -rf /var/lib/apt/lists/*" || true
fi

info "Scanning for empty blobs (digest e3b0c442...)..."
EMPTY_BLOBS=$(kexec "find /models/blobs -type f -size 0 2>/dev/null | head -20" || true)

if [[ -z "${EMPTY_BLOBS}" ]]; then
  info "No empty blobs found. All layers OK."
  exit 0
fi

info "Found empty blobs. Checking manifest registry for missing layers..."
EMPTY_COUNT=$(echo "$EMPTY_BLOBS" | wc -l)
warn "Detected $EMPTY_COUNT empty blob(s). Attempting auto-fetch from registry..."

# For each empty blob, try to identify its layer and re-download
while IFS= read -r blob_path; do
  [[ -z "$blob_path" ]] && continue
  blob_file=$(basename "$blob_path")
  digest="${blob_file#sha256-}"
  
  info "Checking blob: $digest"
  
  # Try to find which model manifest references this layer
  # This is a heuristic approach - search manifests for the digest
  MANIFEST_FILES=$(kexec "find /models/manifests -name '*.json' 2>/dev/null" || true)
  
  matched=false
  while IFS= read -r manifest_file; do
    [[ -z "$manifest_file" ]] && continue
    
    # Check if this manifest references the empty blob
    if kexec "grep -q '$digest' '$manifest_file' 2>/dev/null"; then
      info "Found reference in manifest: $manifest_file"
      
      # Extract model name from manifest path (registry.ollama.ai/library/model/tag)
      model_path=$(dirname "$manifest_file")
      model_name=$(basename "$(dirname "$model_path")")
      tag=$(basename "$model_path")
      
      info "Attempting to fetch blob for model: $model_name:$tag"
      
      # Fetch the blob directly from registry
      blob_url="$REGISTRY/v2/library/$model_name/blobs/sha256:$digest"
      
      if kexec "curl -L -f -o '/models/blobs/$blob_file' '$blob_url' 2>&1 | tail -5"; then
        info "✓ Successfully fetched blob: $digest"
        matched=true
        break
      else
        warn "Failed to fetch from $blob_url"
      fi
    fi
  done <<< "$MANIFEST_FILES"
  
  if ! $matched; then
    warn "Could not auto-fetch blob $digest (no matching manifest or fetch failed)"
    echo "Manual recovery: Find the model and layer, then:"
    echo "  kubectl exec -n $NAMESPACE $POD -- curl -L -o /models/blobs/$blob_file https://registry.ollama.ai/v2/library/MODEL/blobs/sha256:$digest"
  fi
  
done <<< "$EMPTY_BLOBS"

info "Blob integrity fix complete. Re-run model pull to verify checksums."
