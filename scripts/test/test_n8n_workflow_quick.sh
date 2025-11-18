#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "${SCRIPT_DIR}/../.." && pwd)"
WORKFLOW_PATH="${1:-${REPO_ROOT}/infra/n8n/workflows/smart-llm-router.json}"

if ! command -v jq >/dev/null 2>&1; then
  echo "❌ jq is required for this test. Install jq and re-run." >&2
  exit 1
fi

if [ ! -f "${WORKFLOW_PATH}" ]; then
  echo "❌ Workflow file not found: ${WORKFLOW_PATH}" >&2
  exit 1
fi

echo "🔍 Validating n8n workflow: ${WORKFLOW_PATH}"

if ! jq -e 'any(.nodes[]; .type == "n8n-nodes-base.openAi")' "${WORKFLOW_PATH}" >/dev/null; then
  echo "❌ No OpenAI node found. The workflow must use n8n-nodes-base.openAi." >&2
  exit 1
fi

CREDENTIAL_NAME=$(jq -r '.nodes[] | select(.type == "n8n-nodes-base.openAi") | .credentials.openAiApi.name // empty' "${WORKFLOW_PATH}")
if [ -z "${CREDENTIAL_NAME}" ] || [ "${CREDENTIAL_NAME}" != "KubeAI Local Models" ]; then
  echo "❌ OpenAI node credential name must be 'KubeAI Local Models' (found: '${CREDENTIAL_NAME}')." >&2
  exit 1
fi

echo "✅ OpenAI node detected and bound to credential: ${CREDENTIAL_NAME}"

echo "ℹ️ To execute the workflow in n8n, import ${WORKFLOW_PATH} and hit 'Execute Workflow' or trigger via webhook."
