#!/usr/bin/env bash
# ╭──────────────────────────────────────────────────────────────────────────────╮
# │ Fluxibri Build‑Pipeline                                                     │
# │ • baut Go‑Binaries per ko für alle angeforderten Architekturen              │
# │ • erzeugt & pusht Multi‑Arch‑Manifeste via docker buildx bake               │
# │ • optional: Remote‑Worker (BuildKit‑TCP/2375) & lokale Registry             │
# ╰──────────────────────────────────────────────────────────────────────────────╯
set -Eeuo pipefail
shopt -s lastpipe            # robustes Pipelining

################################################################################
## Helper                                                                     ##
################################################################################
die()   { echo "❌ $*" >&2; exit 1; }
log()   { echo "▶ $*";           }
usage() { grep -E '^# │' "$0" | cut -c4-; exit 0; }

trap 'die "Build stopped at ${BASH_SOURCE[0]}:${LINENO} ⇒ $BASH_COMMAND"' ERR

################################################################################
## CLI‑Argumente / Defaults                                                   ##
################################################################################
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

while getopts ':hb:n:r' opt; do
  case $opt in
    h) usage ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
    *) usage ;;
  esac
done

################################################################################
## Vorbedingungen                                                             ##
################################################################################
for bin in docker ko nc; do command -v "$bin" >/dev/null \
    || die "$bin not found, please install."; done
docker compose version >/dev/null
docker buildx   version >/dev/null

################################################################################
## Lokale Registry                                                            ##
################################################################################
port_free() { ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }

if (( START_REGISTRY )); then
  if ! docker ps -q -f name=flux-registry | grep -q . && port_free; then
    log "starting local registry on :$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  else
    log "using existing registry on :$REGISTRY_PORT"
  fi
fi
export KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}

################################################################################
## Buildx‑Builder vorbereiten                                                 ##
################################################################################
log "preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
log "Buildx builder ready"

################################################################################
## go‑llama.cpp vorbereiten                                                   ##
################################################################################
log "preparing go‑llama.cpp (multi‑arch)"
# liefert Export‑Statements für CGO_*
source <(scripts/setup_llama_cpp.sh --export)

################################################################################
## ko‑Build per Architektur                                                   ##
################################################################################
targets=( ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager} )
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}

ko_build() {
  local plat=$1            # ← *erst* binden …
  local arch=${plat#linux/} # … *dann* expandieren  (Bugfix)
  export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp/build/$arch -lbinding"
  log "ko build ($plat)"
  KO_DEFAULTPLATFORMS="$plat" ko build "${targets[@]}"
}

[[ $platforms == *linux/amd64* ]] && ko_build linux/amd64

if [[ $platforms == *linux/arm64* ]]; then
  if command -v aarch64-linux-gnu-gcc &>/dev/null; then
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_build linux/arm64
  else
    log "⚠️  cross‑compiler aarch64-linux-gnu-gcc missing – skipping arm64"
  fi
fi

################################################################################
## docker buildx bake                                                        ##
################################################################################
TAG=${TAG:-$(git -C "$(git rev-parse --show-toplevel)" rev-parse --short HEAD 2>/dev/null || echo dev)}
log "docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

log "✅ Build pipeline finished – images tagged '$TAG'"
