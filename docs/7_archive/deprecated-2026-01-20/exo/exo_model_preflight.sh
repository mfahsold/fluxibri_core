#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: scripts/ops/exo_model_preflight.sh [options] <model-id> [model-id ...]

Options:
  --all                 Check all Tinygrad-backed models (many HTTP requests)
  --namespace <ns>       Kubernetes namespace (default: kubeai-system)
  --label <selector>     Pod label selector (default: app=exo)
  --hf-endpoint <url>    Hugging Face endpoint (default: https://huggingface.co)
  -h, --help             Show this help

Examples:
  scripts/ops/exo_model_preflight.sh llama-3.2-1b llama-3.2-3b
  scripts/ops/exo_model_preflight.sh --hf-endpoint https://hf-mirror.com llama-3.2-3b
  scripts/ops/exo_model_preflight.sh --all
USAGE
}

NAMESPACE="kubeai-system"
LABEL_SELECTOR="app=exo"
HF_ENDPOINT="https://huggingface.co"
CHECK_ALL=false
MODELS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --all)
      CHECK_ALL=true
      shift
      ;;
    --namespace)
      NAMESPACE="$2"
      shift 2
      ;;
    --label)
      LABEL_SELECTOR="$2"
      shift 2
      ;;
    --hf-endpoint)
      HF_ENDPOINT="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      MODELS+=("$1")
      shift
      ;;
  esac
done

if [[ "${CHECK_ALL}" != "true" && ${#MODELS[@]} -eq 0 ]]; then
  usage
  exit 1
fi

POD=$(kubectl -n "${NAMESPACE}" get pods -l "${LABEL_SELECTOR}" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  echo "No Exo pods found in ${NAMESPACE} with selector ${LABEL_SELECTOR}." >&2
  exit 1
fi

REPO_LINES=$(kubectl -n "${NAMESPACE}" exec -i "${POD}" -- python - <<'PY'
from exo.models import model_cards
for model_id, info in model_cards.items():
  repo_map = info.get("repo", {}) or {}
  repo = None
  for key in sorted(repo_map.keys()):
    if "tinygrad" in key.lower():
      repo = repo_map[key]
      break
  if repo:
    print(f"{model_id}\t{repo}")
PY
)

declare -A REPO_MAP
ALL_MODELS=()
while IFS=$'\t' read -r model_id repo; do
  [[ -z "$model_id" ]] && continue
  REPO_MAP["$model_id"]="$repo"
  ALL_MODELS+=("$model_id")
done <<<"${REPO_LINES}"

if [[ "${CHECK_ALL}" == "true" ]]; then
  MODELS=("${ALL_MODELS[@]}")
fi

if [[ ${#MODELS[@]} -eq 0 ]]; then
  echo "No Tinygrad-backed models found to check." >&2
  exit 1
fi

echo "Checking shardability via ${HF_ENDPOINT}"
for model_id in "${MODELS[@]}"; do
  repo="${REPO_MAP[$model_id]:-}"
  if [[ -z "${repo}" ]]; then
    echo "${model_id}: no Tinygrad repo mapping (likely MLX-only)"
    continue
  fi
  index_url="${HF_ENDPOINT}/${repo}/resolve/main/model.safetensors.index.json"
  code=$(curl -sS -o /dev/null -w "%{http_code}" -I "${index_url}" || true)
  case "${code}" in
    200|301|302|307|308)
      echo "${model_id}: shardable (index present)"
      ;;
    401|403)
      echo "${model_id}: gated (HF token required)"
      ;;
    404)
      echo "${model_id}: non-shardable (no index)"
      ;;
    000)
      echo "${model_id}: unable to reach ${HF_ENDPOINT}"
      ;;
    *)
      echo "${model_id}: unknown response (${code})"
      ;;
  esac
done
