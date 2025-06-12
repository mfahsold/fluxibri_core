#!/usr/bin/env bash
# Fetch and build the llama.cpp submodule.
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# Clone the submodule if necessary
if [ ! -d third_party/go-llama.cpp/.git ]; then
    git submodule update --init third_party/go-llama.cpp
fi

# Checkout the pinned commit
(cd third_party/go-llama.cpp && git fetch && git checkout ac43576124a75c2de6e333ac31a3444ff9eb9458)

# Apply the CUDA patch supplied by go-llama.cpp
patch_file=$(ls $(go env GOPATH)/pkg/mod/github.com/go-skynet/go-llama.cpp*/patches/1902-cuda.patch 2>/dev/null | head -n 1)
if [ -z "$patch_file" ]; then
    echo "Patch file 1902-cuda.patch not found in GOPATH" >&2
    exit 1
fi
patch -d third_party/go-llama.cpp -p1 < "$patch_file"

export CGO_CFLAGS=-I./third_party/go-llama.cpp
export CGO_CXXFLAGS=$CGO_CFLAGS
make -C third_party/go-llama.cpp

echo "llama.cpp ready"
