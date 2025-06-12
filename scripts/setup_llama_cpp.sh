#!/usr/bin/env bash
# Fetch & build the llama.cpp submodule, fall back to master, und finde Patch direkt im Submodul.
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SUBMODULE_DIR="$ROOT/third_party/go-llama.cpp"
PATCH_FILE="$SUBMODULE_DIR/patches/1902-cuda.patch"
VENDORED_DIR="$SUBMODULE_DIR/llama.cpp"

# 1) Submodul initialisieren, falls nötig
if [ ! -d "$SUBMODULE_DIR/.git" ]; then
    git submodule update --init --recursive "$SUBMODULE_DIR"
fi

# 2) Auf master zurücksetzen
pushd "$SUBMODULE_DIR" >/dev/null
git fetch origin
git checkout master
git reset --hard origin/master
popd >/dev/null

# 3) Patch-Datei prüfen
if [ ! -f "$PATCH_FILE" ]; then
    echo "❌ Patch-Datei nicht gefunden: $PATCH_FILE" >&2
    exit 1
fi

# 4) Patch in das vendored llama.cpp legen
echo "🩹 Wende CUDA-Patch an in $VENDORED_DIR …"
patch -d "$VENDORED_DIR" -p1 < "$PATCH_FILE"

# 5) Build-Flags setzen und kompilieren
export CGO_CFLAGS="-I$VENDORED_DIR"
export CGO_CXXFLAGS="$CGO_CFLAGS"
echo "⚙️ Baue llama.cpp mit make …"
make -C "$SUBMODULE_DIR"

echo "✅ llama.cpp ready"
