#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  Create / update a multi-node Buildx builder (TCP 2375 flavour)
# -----------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "🚨 setup_buildx_builder failed at $LINENO" >&2; exit 1' ERR

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

# --- prerequisite: Buildx plugin ------------------------------------------------
docker buildx version >/dev/null  # aborts early if missing

# --- ensure local builder -------------------------------------------------------
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  docker buildx create --name "$BUILDER" \
                       --driver docker-container \
                       --use --bootstrap
else
  docker buildx use "$BUILDER"
fi

# --- attach remote nodes --------------------------------------------------------
[[ -f "$NODES_FILE" ]] || {
  echo "🔸 $NODES_FILE not found – skipping remotes"
  exit 0
}

grep -Eo 'ip:[[:space:]]+[0-9.]+' "$NODES_FILE" | awk '{print $2}' |
while read -r ip; do
  if timeout 2 bash -c "echo >/dev/tcp/$ip/2375" &>/dev/null; then
    docker buildx create --append --name "$BUILDER" "tcp://$ip:2375"
    echo "✅ added node $ip"
  else
    echo "⚠️  node $ip unreachable on 2375 – skipped"
  fi
done
source <(grep ^CGO_LDFLAGS= scripts/setup_llama_cpp.sh | tail -1)
docker buildx inspect "$BUILDER" --bootstrap
