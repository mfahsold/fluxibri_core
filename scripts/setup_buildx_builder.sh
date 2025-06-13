#!/usr/bin/env bash
# ╭──────────────────────────────────────────────────────────────────────────────╮
# │ Buildx‑Builder (idempotent)                                                 │
# │ • legt lokalen BuildKit‑Container an                                        │
# │ • bindet Remote‑Worker (TCP 2375) aus YAML an                               │
# ╰──────────────────────────────────────────────────────────────────────────────╯
set -Eeuo pipefail
trap 'echo "🚨 setup_buildx_builder failed @ ${BASH_SOURCE[0]}:${LINENO}" >&2' ERR
[[ -n ${__FLUX_BUILDER_DONE:-} ]] && return 0
readonly __FLUX_BUILDER_DONE=1

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

docker buildx version >/dev/null   # Plugin vorhanden?

#######################################
# 1 ▸ lokalen Builder sicherstellen   #
#######################################
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  docker buildx create --name "$BUILDER" \
                       --driver docker-container \
                       --use --bootstrap
else
  docker buildx use "$BUILDER"
fi

#######################################
# 2 ▸ Remote‑Worker anhängen          #
#######################################
if [[ -f $NODES_FILE ]]; then
  awk '/ip:[[:space:]]/{print $2}' "$NODES_FILE" \
    | sort -u | while read -r ip; do
        if timeout 2 bash -c "echo >/dev/tcp/${ip}/2375" &>/dev/null; then
          docker buildx create --append --name "$BUILDER" "tcp://${ip}:2375"
          echo "✅ added node $ip"
        else
          echo "⚠️  node $ip unreachable on 2375 – skipped"
        fi
      done
else
  echo "🔸 $NODES_FILE not found – skipping remotes"
fi

#######################################
# 3 ▸ Bootstrap (Remote‑Fehler ≠ fatal)#
#######################################
docker buildx inspect "$BUILDER" --bootstrap \
  || echo "⚠️  buildx bootstrap warnings – using local node only"
