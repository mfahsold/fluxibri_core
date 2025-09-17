#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  repair_buildx_cache.sh -- fix Buildx index.json stubs for local caches
# -----------------------------------------------------------------------------
set -euo pipefail
CACHE_DIR="${CACHE_DIR:-$HOME/.cache/fluxibri/buildx}"
cache_stub='{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","size":2,"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","annotations":{"org.opencontainers.image.ref.name":"latest"}}]}'

is_index_valid(){
  local file=$1
  [[ -s $file ]] || return 1
  if command -v python3 >/dev/null 2>&1; then
    python3 - "$file" <<'PY'
import json
import sys

path = sys.argv[1]
try:
    with open(path, "r", encoding="utf-8") as handle:
        json.load(handle)
except Exception:
    sys.exit(1)
sys.exit(0)
PY
    return $?
  fi
  return 0
}

ensure_index(){
  local file=$1
  if [[ ${FORCE_REPAIR:-0} -eq 1 ]]; then
    echo "$cache_stub" >"$file"
    echo "✓ reset $file (forced)"
    return
  fi

  if ! is_index_valid "$file"; then
    echo "$cache_stub" >"$file"
    echo "✓ repaired $file"
  else
    echo "- kept $file"
  fi
}

mkdir -p "$CACHE_DIR" "$CACHE_DIR/ingest"
if [[ ! -f $CACHE_DIR/index.json ]]; then
  echo "$cache_stub" >"$CACHE_DIR/index.json"
  echo "✓ created $CACHE_DIR/index.json"
fi
ensure_index "$CACHE_DIR/index.json"
for dir in "$CACHE_DIR"/*; do
  [[ -d "$dir" ]] || continue
  mkdir -p "$dir/ingest"
  ensure_index "$dir/index.json"
done

echo "✓ Buildx cache directories checked"
