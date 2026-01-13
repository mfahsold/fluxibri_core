#!/usr/bin/env bash
set -euo pipefail

NAMESPACE=${NAMESPACE:-kubeai-system}
TIMEOUT=${TIMEOUT:-120}

# Verify qwen2-5-3b-instruct (Pi distribution) and qwen2-5-3b-instruct-jetson (Jetson)
MODELS=("qwen2-5-3b-instruct" "qwen2-5-3b-instruct-pi" "qwen2-5-3b-instruct-jetson" "raptor-mini")

for MODEL in "${MODELS[@]}"; do
  echo "Testing model: ${MODEL}"
  # Per-model timeout override for larger responses (raptor-mini)
  if [ "${MODEL}" = "raptor-mini" ]; then
    MODEL_TIMEOUT=${TIMEOUT:-300}
  else
    MODEL_TIMEOUT=${TIMEOUT}
  fi

  kubectl run tmp-verify-${MODEL} -it --rm --restart=Never -n ${NAMESPACE} --image=curlimages/curl -- sh -c \
    "curl -s -m ${MODEL_TIMEOUT} -X POST 'http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions' -H 'Content-Type: application/json' -d '{\"model\": \"${MODEL}\", \"messages\": [{\"role\": \"user\", \"content\": \"Hello, give me 2 sample outputs\"}] }' | head -c 2048; echo" || echo "Request failed for ${MODEL}"
done

echo "All checks done."
