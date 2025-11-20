#!/usr/bin/env bash
set -euo pipefail

# Canonical KubeAI endpoint; can be overridden by env
: "${KUBEAI_BASE_URL:=http://kubeai.kubeai-system.svc.cluster.local/openai/v1}"

echo "Querying KubeAI models from: ${KUBEAI_BASE_URL}" >&2

if ! command -v curl >/dev/null 2>&1; then
	echo "curl is required but not installed" >&2
	exit 1
fi

if ! command -v jq >/dev/null 2>&1; then
	echo "jq is required but not installed" >&2
	exit 1
fi

curl -sS "${KUBEAI_BASE_URL}/models" | jq '.data[].id'
