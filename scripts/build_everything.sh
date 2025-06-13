#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo "❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# ── Parameter ─────────────────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
AUTO_REGISTRY=1               # -r → kein Autostart
while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,160p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
  esac
done

# ── Prerequisites ──────────────────────────────────────────────────────
for bin in docker nc ko; do command -v "$bin" >/dev/null; done
docker compose version >/dev/null
docker buildx   version >/dev/null

# ── Registry (distroless) ──────────────────────────────────────────────
port_free(){ ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }
if (( AUTO_REGISTRY )); then
  if ! docker ps -q -f name=flux-registry | grep -q . && port_free; then
    echo "▶ starting local registry on :$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  else
    echo "▶ using existing registry on :$REGISTRY_PORT"
  fi
fi
export KO_DOCKER_REPO="${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}"

# ── Buildx‑Builder ─────────────────────────────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
echo "▶ Buildx builder ready"

# ── go‑llama.cpp libs ──────────────────────────────────────────────────
echo "▶ preparing go‑llama.cpp (multi‑arch)"
source <(scripts/setup_llama_cpp.sh --export)

# Helper: ko‑Build für eine Plattform
ko_build() {
  local plat=$1 arch=${plat#linux/}
  export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp/build/$arch -lbinding"
  echo "▶ ko build ($plat) …"
  KO_DEFAULTPLATFORMS="$plat" ko build "${targets[@]}"
}

targets=(./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager})
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}

for plat in ${platforms//,/ }; do
  case $plat in
    linux/amd64) ko_build $plat ;;
    linux/arm64)
      if command -v aarch64-linux-gnu-gcc &>/dev/null; then
        CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_build $plat
      else
        echo "⚠️  aarch64 cross‑compiler missing – skipping arm64"
      fi ;;
    *) echo "‼️  unsupported platform $plat" ;;
  esac
done

# ── Buildx bake (Tags / Manifests) ─────────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "✅ Build pipeline finished – images tagged '$TAG'"
