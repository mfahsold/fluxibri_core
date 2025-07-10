#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  repair_buildx_cache.sh -- fix Buildx index.json stubs for local caches
# -----------------------------------------------------------------------------
set -euo pipefail
CACHE_DIR="${CACHE_DIR:-$HOME/.cache/fluxibri/buildx}"
cache_stub='{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","size":2,"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","annotations":{"org.opencontainers.image.ref.name":"latest"}}]}'

ensure_index(){
  local file=$1
  if [[ ! -f "$file" ]] || ! grep -q 'ref.name' "$file" 2>/dev/null; then
    echo "$cache_stub" >"$file"
  fi
}

mkdir -p "$CACHE_DIR" "$CACHE_DIR/ingest"
ensure_index "$CACHE_DIR/index.json"
for dir in "$CACHE_DIR"/*; do
  [[ -d "$dir" ]] || continue
  mkdir -p "$dir/ingest"
  ensure_index "$dir/index.json"
  echo "✔ ensured $dir/index.json"
done

echo "🏁 Buildx cache directories repaired"
