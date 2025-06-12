#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#  Create / update a multi-node Docker Buildx builder
#  – legt lokal einen BuildKit-Container an (falls nötig)
#  – bindet Remote-Worker an, die auf TCP 2375 lauschen
# ---------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "🚨 setup_buildx_builder failed at line $LINENO" >&2; exit 1' ERR

# ── idempotent: mehrfaches "source" verhindern ──────────────────────────────
[[ -n ${__FLUX_BUILDER_DONE:-} ]] && return 0
readonly __FLUX_BUILDER_DONE=1

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

docker buildx version >/dev/null        #  prüft, ob das Buildx-Plugin da ist

# 1  · lokalen Builder sicherstellen
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  docker buildx create --name "$BUILDER" \
                       --driver docker-container \
                       --use --bootstrap
else
  docker buildx use "$BUILDER"
fi

# 2  · Remote-Worker anhängen (falls YAML existiert)
if [[ -f $NODES_FILE ]]; then
  #  nimmt aus jeder "ip:"-Zeile die zweite Spalte
  awk '/ip:[[:space:]]/{print $2}' "$NODES_FILE" |
  while read -r ip; do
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

# 3  · bootstrap – liefert non-zero, falls _nur_ Remote-Nodes fehlen
docker buildx inspect "$BUILDER" --bootstrap || \
  echo "⚠️  buildx bootstrap warnings – continuing with local node"
