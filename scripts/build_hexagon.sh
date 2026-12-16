#!/bin/bash
# Cross-build llama.cpp with the Snapdragon/Hexagon backend and push it to a
# target host. The Hexagon tools are x86_64 binaries, so the build host must
# provide an amd64 environment: on Apple Silicon this script starts or reuses
# the colima x86_64 profile (Virtualization.framework + Rosetta), and the
# upstream toolchain container carries the Hexagon SDK.
#
# Usage: HOST=user@host bash scripts/build_hexagon.sh [-- hexagon-build-args...]
#   HOST=user@host    required for --push; omitted for a build-only run
#   LLAMA_DIR=path    llama.cpp checkout (default ~/Projects/llama.cpp)
#   VM_CPUS / VM_MEM  colima profile size when starting it (default 12 / 8)
#   PUSH=0            build without deploying
# Args after -- are passed to scripts/snapdragon/build.py.
set -euo pipefail

if [ "${1:-}" = "--" ]; then
  shift
fi

HOST="${HOST:-}"
LLAMA_DIR="${LLAMA_DIR:-$HOME/Projects/llama.cpp}"
VM_CPUS="${VM_CPUS:-12}"
VM_MEM="${VM_MEM:-8}"
PUSH="${PUSH:-1}"
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
RUN_DIR="$REPO_ROOT/.run"
LOG="$RUN_DIR/hexagon-build-$(date +%Y%m%d-%H%M%S).log"
mkdir -p "$RUN_DIR"

log() { printf '%s %s\n' "$(date +%H:%M:%S)" "$*"; }

if [ ! -d "$LLAMA_DIR/.git" ]; then
  log "llama.cpp checkout fehlt — shallow clone nach $LLAMA_DIR"
  git clone --depth 1 https://github.com/ggml-org/llama.cpp "$LLAMA_DIR"
fi

if ! docker context show | grep -qx colima; then
  docker context use colima >/dev/null
fi
if ! colima list | awk '$1 == "default" && $2 == "Running"' | grep -q .; then
  log "Starte colima x86_64 (${VM_CPUS} vCPU, ${VM_MEM} GiB) — Build-Host der Hexagon-Kette"
  colima start --arch x86_64 --vm-type vz --cpu "$VM_CPUS" --memory "$VM_MEM" >/dev/null 2>&1
fi

DOCKER_OK=0
for i in $(seq 1 24); do
  if docker info --format "{{.ServerVersion}}" 2>/dev/null | grep -q .; then DOCKER_OK=1; break; fi
  sleep 5
done
if [ "$DOCKER_OK" != "1" ]; then
  log "FATAL: Docker-Daemon nach Start nicht erreichbar" >&2
  exit 1
fi

TARGET_ARGS=(--target linux)
if [ -n "$HOST" ] && [ "$PUSH" = "1" ]; then
  TARGET_ARGS=(--target "lnx:$HOST" --push)
  log "Hinweis: --push räumt das Zielverzeichnis (~/llama.cpp) vor dem Kopieren"
fi

log "Build läuft; Log: $LOG"
cd "$LLAMA_DIR"
./scripts/snapdragon/build.py "${TARGET_ARGS[@]}" "$@" 2>&1 | tee "$LOG"
RC=${PIPESTATUS[0]}
log "build.py exit=$RC"
exit "$RC"
