#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#  Build (or reuse) libbinding.a from third_party/go-llama.cpp
#
#  • Auf dem Host wird das Skript direkt ausgeführt (Bauen + Variablen setzen)
#  • Im ko-Container wird es via  source <(scripts/setup_llama_cpp.sh --export)
#    nur benutzt, um CGO_* Variablen zu exportieren, *ohne* neu zu bauen.
# ---------------------------------------------------------------------------

set -Eeuo pipefail
trap 'echo "❌ llama-setup failed @ $LINENO" >&2; exit 1' ERR

LLAMA_DIR=third_party/go-llama.cpp
BUILD_DIR="$LLAMA_DIR/build"

# ---------------------------------------------------------------------------
# --export  ⇒  nur CGO-Variablen ausgeben, keine Kompilierung
# ---------------------------------------------------------------------------
if [[ ${1:-} == "--export" ]]; then
  if [[ -n ${KO_DATA_PATH:-} ]]; then         # ko-Container
    prefix=/ko_app/src/github.com/mfahsold/llm_local
  else                                        # Host
    prefix=$(pwd)
  fi
  inc="${prefix}/third_party/go-llama.cpp/llama.cpp"
  export CGO_CFLAGS="-I${inc}"
  export CGO_CXXFLAGS="${CGO_CFLAGS}"
  # LDFLAGS werden pro Arch in .ko.yaml angegeben oder vom Host-Script überschrieben
  : "${CGO_LDFLAGS:=}"
  exit 0
fi

echo "🔧 preparing go-llama.cpp"

# 1) Wrapper + inneres llama.cpp-Submodul holen
git submodule update --init --recursive --depth=1 "$LLAMA_DIR"

# 2) Go-Modul umbiegen: immer die lokale Kopie nehmen
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# ---------------------------------------------------------------------------
# Hilfsfunktionen
# ---------------------------------------------------------------------------
needs_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] || ! file "$lib" | grep -q "$magic"
}

build_one() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc;                     cxx=g++ ;;
    arm64) cc=aarch64-linux-gnu-gcc;  cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️ unsupported arch $arch" >&2; return ;;
  esac
  echo "🔨 (re)building libbinding.a for $arch"
  (
    cd "$LLAMA_DIR"
    make clean libbinding.a NO_CUDA=1 CC=$cc CXX=$cxx
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# ---------------------------------------------------------------------------
# Build-Matrix  {arch : `file`-Magic-String}
# ---------------------------------------------------------------------------
for spec in "amd64:Intel 80386" "arm64:AArch64"; do
  IFS=: read -r arch magic <<<"$spec"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if needs_rebuild "$lib" "$magic"; then
    build_one "$arch"
  else
    echo "✅ $arch-library already up-to-date"
  fi
done
