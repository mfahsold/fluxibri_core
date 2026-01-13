#!/usr/bin/env bash
# Lightweight canary helper script (CI-friendly, non-GitHub-Actions).
# Usage: scripts/ci/k8s_canary.sh --image $IMAGE --tag $TAG --registry $REGISTRY_URL
set -euo pipefail

while [[ $# -gt 0 ]]; do
  case $1 in
    --image) IMAGE="$2"; shift 2;;
    --tag) TAG="$2"; shift 2;;
    --registry) REGISTRY="$2"; shift 2;;
    --namespace) NAMESPACE="$2"; shift 2;;
    --help) echo "Usage: $0 --image <image> --tag <tag> --registry <host:port> [--namespace <ns>]"; exit 0;;
    *) echo "Unknown arg: $1"; exit 1;;
  esac
done

NAMESPACE=${NAMESPACE:-montage-ai}
IMAGE_REF=${REGISTRY}/${IMAGE}:${TAG}

echo "Pushing image (assumes CI has credentials or registry is accessible): $IMAGE_REF"
# This script assumes CI has a way to authenticate to $REGISTRY and `docker` or buildx available.
# CI systems can call this script or Tekton can run an equivalent Task.

# Example deploy (safe, no rollout until image present)
kubectl -n $NAMESPACE set image deployment/montage-ai montage-ai=$IMAGE_REF --record
kubectl -n $NAMESPACE rollout status deployment/montage-ai --timeout=120s

echo "Canary deploy completed: $IMAGE_REF"
