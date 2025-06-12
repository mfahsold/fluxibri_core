#!/usr/bin/env bash
# Fetch & build the llama.cpp submodule, fall back to master if pinned SHA fehlt.
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# 1) Submodule initialisieren
if [ ! -d third_party/go-llama.cpp/.git ]; then
    git submodule update --init third_party/go-llama.cpp
fi

# 2) Pinned Commit vs. master
pushd third_party/go-llama.cpp >/dev/null
git fetch origin --tags

PINNED="ac43576124a75c2de6e333ac31a3444ff9eb9458"
if git cat-file -e "${PINNED}^{commit}" 2>/dev/null; then
    echo "Checking out pinned commit ${PINNED}"
    git checkout "$PINNED"
else
    echo "Pinned commit $PINNED nicht gefunden → verwende master"
    git checkout master
    git pull --ff-only origin master
fi
popd >/dev/null

# 3) CUDA-Patch anwenden (Warnung statt Abbruch, falls nicht verfügbar)
PATCH_SRC="third_party/go-llama.cpp/patches/1902-cuda.patch"
if [ -f "$PATCH_SRC" ]; then
    echo "Wende CUDA-Patch an…"
    if ! patch -d third_party/go-llama.cpp -p1 < "$PATCH_SRC"; then
        echo "⚠️ CUDA-Patch konnte nicht angewendet werden, fahre ohne fort"
    fi
else
    echo "⚠️ Patch-Datei $PATCH_SRC nicht gefunden, fahre ohne CUDA-Patch fort"
fi

# 4) Build-Flags und Kompilieren
export CGO_CFLAGS="-I$(pwd)/third_party/go-llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
make -C third_party/go-llama.cpp

echo "llama.cpp ready"
