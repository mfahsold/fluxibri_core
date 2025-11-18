#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: axera_patch_env.sh <model> KEY=VALUE [KEY=VALUE ...]

Sets or overrides entries under spec.env for the given KubeAI Model CR. The
script generates a JSON merge patch and calls kubectl. Existing keys that are
not mentioned remain untouched.

Environment overrides:
  KUBECTL            kubectl binary to invoke (default: kubectl)
  KUBEAI_NAMESPACE   Namespace for the Model CR (default: kubeai-system)
EOF
}

if [[ $# -lt 2 ]]; then
  usage
  exit 1
fi

MODEL_NAME=$1
shift

KUBECTL_BIN=${KUBECTL:-kubectl}
NAMESPACE=${KUBEAI_NAMESPACE:-kubeai-system}

if ! command -v "$KUBECTL_BIN" >/dev/null 2>&1; then
  echo "Missing kubectl binary: $KUBECTL_BIN" >&2
  exit 1
fi

declare -a assignments
for pair in "$@"; do
  if [[ "$pair" != *=* ]]; then
    echo "Invalid assignment (expected KEY=VALUE): $pair" >&2
    exit 1
  fi
  key=${pair%%=*}
  value=${pair#*=}
  if [[ -z "$key" ]]; then
    echo "Missing key in assignment: $pair" >&2
    exit 1
  fi
  # Escape backslashes and double quotes for JSON embedding.
  safe_value=${value//\\/\\\\}
  safe_value=${safe_value//\"/\\\"}
  assignments+=("\"$key\":\"$safe_value\"")
done

if [[ ${#assignments[@]} -eq 0 ]]; then
  echo "At least one KEY=VALUE pair is required" >&2
  exit 1
fi

patch_body=$(printf '{"spec":{"env":{%s}}}' "$(IFS=,; printf '%s' "${assignments[*]}")")

echo "▶ kubectl patch model ${MODEL_NAME} -n ${NAMESPACE}"
$KUBECTL_BIN -n "$NAMESPACE" patch model "$MODEL_NAME" --type merge -p "$patch_body"
