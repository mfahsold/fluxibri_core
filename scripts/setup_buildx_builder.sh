#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo \"🚨 buildx‑setup failed @ $LINENO\" >&2' ERR
[[ -n ${__FLUX_BUILDER_DONE:-} ]] && return 0
readonly __FLUX_BUILDER_DONE=1

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

docker buildx version >/dev/null   # plugin vorhanden?

# 1. lokalen Builder garantieren
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  docker buildx create --name "$BUILDER" --driver docker-container --use --bootstrap
else
  docker buildx use "$BUILDER"
fi

# 2. Remote‑Worker aus YAML hinzufügen (non‑blocking)
if [[ -f $NODES_FILE ]]; then
  awk '/ip:[[:space:]]/{print $2}' "$NODES_FILE" | sort -u |
  while read -r ip; do
    if timeout 2 bash -c "echo >/dev/tcp/${ip}/2375" &>/dev/null; then
      docker buildx create --append --name "$BUILDER" "tcp://${ip}:2375"
      echo "✅ added remote node $ip"
    else
      echo "⚠️  $ip unreachable on 2375 – skipped"
    fi
  done
else
  echo "🔸 $NODES_FILE not found – skipping remote nodes"
fi

docker buildx inspect "$BUILDER" --bootstrap \
  || echo "⚠️  bootstrap warnings – fallback to local node"
