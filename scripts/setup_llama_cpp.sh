#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#  Prepare go-llama.cpp
#  – holt das Submodul, patched go.mod, baut libbinding.a (NO_CUDA=1)
#  – liefert bei --export die nötigen CGO-Variablen für ko-Builds
# ---------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "❌ setup_llama_cpp failed at line $LINENO" >&2; exit 1' ERR

LLAMA_DIR=third_party/go-llama.cpp
BUILD_LIB="${LLAMA_DIR}/libbinding.a"

if [[ ${1:-} == "--export" ]]; then
  #  nur die Variablen ausgeben, keine Aktion
  cat <<EOF
export CGO_CFLAGS="-I$(pwd)/${LLAMA_DIR}/llama.cpp"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
export CGO_LDFLAGS="-L$(pwd)/${LLAMA_DIR} -lbinding"
EOF
  exit 0
fi

echo "🔧 preparing go-llama.cpp in ${LLAMA_DIR}"

#  Submodule holen
git submodule update --init --depth=1 "${LLAMA_DIR}"

#  go.mod anpassen
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./${LLAMA_DIR}"

#  bauen, falls lib fehlt
if [[ ! -f $BUILD_LIB ]]; then
  echo "🔨 building libbinding.a (NO_CUDA=1)"
  ( cd "$LLAMA_DIR" && make libbinding.a NO_CUDA=1 )
else
  echo "✅ libbinding.a already present"
fi
