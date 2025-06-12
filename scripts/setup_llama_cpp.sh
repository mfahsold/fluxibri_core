#!/usr/bin/env bash
# Fetch and build the llama.cpp submodule via module replace instead of a fixed commit.
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# 1) Submodul initialisieren, falls noch nicht geschehen
if [ ! -d third_party/go-llama.cpp/.git ]; then
  echo "Initializing llama.cpp submodule…"
  git submodule update --init --recursive third_party/go-llama.cpp
fi

# 2) Sicherstellen, dass das lokale Submodul als Ersatz in go.mod steht
#    (damit Go beim Build immer lokal auf third_party/go-llama.cpp zeigt)
echo "Applying module replace for go-llama.cpp…"
go mod edit -replace github.com/go-skynet/go-llama.cpp=./third_party/go-llama.cpp
go mod tidy

# 3) (Optional) Falls ihr CUDA-Patches aus dem Modulcache übernehmen möchtet:
patch_file=$(go env GOPATH)/pkg/mod/github.com/go-skynet/go-llama.cpp*/patches/1902-cuda.patch
if [ -f $patch_file ]; then
  echo "Applying CUDA patch to llama.cpp…"
  patch -d third_party/go-llama.cpp -p1 < "$patch_file"
else
  echo "No CUDA patch found at $patch_file; skipping." >&2
fi

# 4) Build-Flags setzen und kompilieren
export CGO_CFLAGS="-I$(pwd)/third_party/go-llama.cpp"
export CGO_CPPFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp"
echo "Building llama.cpp native library…"
make -C third_party/go-llama.cpp

echo "✅ llama.cpp ready"
