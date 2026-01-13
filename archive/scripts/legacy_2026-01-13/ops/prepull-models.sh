#!/usr/bin/env bash
set -euo pipefail

# Pre-pull models on all Ollama hosts (kubeai-system) to avoid cold-start delays.
# This script finds pods that expose an Ollama container and issues `ollama pull` for each
# model name given in the MODELS array.

# Usage:
#  MODESL="qwen2.5:3b-instruct-q4_K_M qwen2.5:7b-instruct" ./scripts/ops/prepull-models.sh

MODELS=(
  "qwen2.5:3b-instruct-q4_K_M"
  "qwen2.5:7b-instruct"
  "qwen2.5:1.5b-instruct"
  "raptor-mini"
)

NAMESPACE=${NAMESPACE:-kubeai-system}

echo "Pre-pull models into Ollama pods in namespace: ${NAMESPACE}"

# Find pods with a container named 'ollama' or any pod that has 'ollama' in container names
pods=$(kubectl get pods -n ${NAMESPACE} -o jsonpath='{range .items[*]}{.metadata.name}{"|"}{range .spec.containers[*]}{.name}{" "}{end}{"\n"}{end}' | awk -F'|' '/ollama/{print $1}')

if [ -z "${pods}" ]; then
  echo "No Ollama pods found in ${NAMESPACE}."
  exit 1
fi

for pod in ${pods}; do
  echo "--- Pulling into pod: ${pod}"
  for m in "${MODELS[@]}"; do
    echo "Pulling model: ${m} into pod: ${pod}"
    if kubectl exec -n ${NAMESPACE} ${pod} -- ollama list | grep -q "${m}"; then
      echo "Model ${m} already present on ${pod}; skipping"
      continue
    fi
    kubectl exec -n ${NAMESPACE} ${pod} -- ollama pull ${m} || {
      echo "Warning: pull failed for ${m} on ${pod}; continue"
      continue
    }
  done
done

echo "Pre-pull complete."

exit 0
