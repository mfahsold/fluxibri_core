#!/usr/bin/env bash
# Fetch & build the llama.cpp submodule, fall back to master if pinned SHA fehlt.
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# 1) Submodule initialisieren, falls nötig
if [ ! -d third_party/go-llama.cpp/.git ]; then
    git submodule update --init third_party/go-llama.cpp
fi

# 2) Pinned commit vs. master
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

# 3) CUDA-Patch anwenden
patch_file=$(ls "$(go env GOPATH)/pkg/mod/github.com/go-skynet/go-llama.cpp@"*/patches/1902-cuda.patch 2>/dev/null | head -n1)
if [ -z "$patch_file" ]; then
    echo "Patch file 1902-cuda.patch nicht gefunden in GOPATH" >&2
    exit 1
fi
patch -d third_party/go-llama.cpp -p1 < "$patch_file"

# 4) Build flags & Kompilieren
export CGO_CFLAGS="-I$(pwd)/third_party/go-llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
make -C third_party/go-llama.cpp

echo "llama.cpp ready"
