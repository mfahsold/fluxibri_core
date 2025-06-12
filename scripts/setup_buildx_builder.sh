#!/usr/bin/env bash
# -------------------------------------------------------------------
#  Create / update a multi-node Buildx builder (TCP-2375 flavour)
# -------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "🚨 setup_buildx_builder failed at $LINENO" >&2; exit 1' ERR

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

# 1) Ist das Buildx-Plugin vorhanden?
docker buildx version >/dev/null

# 2) Lokalen Builder anlegen / auswählen
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  docker buildx create \
    --name   "$BUILDER" \
    --driver docker-container \
    --use    --bootstrap
else
  docker buildx use "$BUILDER"
fi

# 3) Remote-Nodes anbinden (falls YAML vorhanden)
if [[ -f "$NODES_FILE" ]]; then
  grep -Eo 'ip:[[:space:]]+[0-9.]+' "$NODES_FILE" | awk '{print $2}' |
  while read -r ip; do
    if timeout 2 bash -c "echo >/dev/tcp/$ip/2375" &>/dev/null; then
      docker buildx create --append --name "$BUILDER" "tcp://$ip:2375"
      echo "✅ added node $ip"
    else
      echo "⚠️  node $ip unreachable on 2375 – skipped"
    fi
  done
else
  echo "🔸 $NODES_FILE not found – skipping remotes"
fi

# 4) Bootstrap – schlägt **nicht** fehl, wenn nur Remote-Nodes fehlen
if ! docker buildx inspect "$BUILDER" --bootstrap &>/dev/null; then
  echo "⚠️  buildx bootstrap had warnings (remote nodes unreachable), continuing locally"
fi
