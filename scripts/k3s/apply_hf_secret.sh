#!/usr/bin/env bash
# Create or update the kubeai Hugging Face secret from .env/.env.local.
# Usage: ./scripts/k3s/apply_hf_secret.sh [<namespace>]
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
NAMESPACE="${1:-kubeai-system}"

# Load environment variables
set -a
source "$REPO_ROOT/.env"
if [[ -f "$REPO_ROOT/.env.local" ]]; then
  source "$REPO_ROOT/.env.local"
fi
set +a

TOKEN="${HF_TOKEN:-${HUGGINGFACE_TOKEN:-}}"

if [[ -z "$TOKEN" ]]; then
  echo "Hugging Face token not set in .env/.env.local (HF_TOKEN or HUGGINGFACE_TOKEN)." >&2
  exit 1
fi

kubectl create secret generic kubeai-huggingface \
  --namespace "$NAMESPACE" \
  --from-literal=hfToken="$TOKEN" \
  --from-literal=huggingfaceToken="$TOKEN" \
  --dry-run=client -o yaml | kubectl apply -f -

echo "Applied secret kubeai-huggingface in namespace $NAMESPACE"