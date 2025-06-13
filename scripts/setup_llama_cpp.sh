#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#  Build (or reuse) libbinding.a from third_party/go-llama.cpp
#
#  - Auf dem Host ruft build_everything.sh dieses Skript direkt auf.
#  - Im ko-Container wird es via `source <(scripts/setup_llama_cpp.sh --export)`
#    nur benutzt, um die nötigen CGO-Variablen zu exportieren.
# ---------------------------------------------------------------------------

set -Eeuo pipefail
trap 'echo "❌ llama-setup failed @ $LINENO" >&2; exit 1' ERR

LLAMA_DIR=third_party/go-llama.cpp
BUILD_DIR="$LLAMA_DIR/build"

# ---------------------------------------------------------------------------
# --export  ⇒  nur Umgebungsvariablen ausgeben (wird im ko-Container gesourct)
# ---------------------------------------------------------------------------
if [[ ${1:-} == "--export" ]]; then
  # Container?  -> /ko_app;    Host? -> $(pwd)
  if [[ -n ${KO_DATA_PATH:-} ]]; then
    inc_base="/ko_app/src/third_party/go-llama.cpp/llama.cpp"
  else
    inc_base="$(pwd)/third_party/go-llama.cpp/llama.cpp"
  fi
  export CGO_CFLAGS="-I${inc_base}"
  export CGO_CXXFLAGS="$CGO_CFLAGS"
  : "${CGO_LDFLAGS:=}"          # LDFLAGS weiter Script setzen lassen
  exit 0
fi

# ---------------------------------------------------------------------------
echo "🔧 preparing go-llama.cpp"

# 1) Submodul holen (tiefe = 1 reicht)
git submodule update --init --depth=1 "$LLAMA_DIR"

# 2) Lokales Replace, damit Go immer die Projekt-Kopie benutzt
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# ---------------------------------------------------------------------------
# Helper: Prüfen, ob libbinding.a für die Ziel-Architektur neu gebaut werden
#         muss (Datei fehlt oder falsche Architektur-Magic-String in `file`).
# ---------------------------------------------------------------------------
needs_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] || ! file "$lib" | grep -q "$magic"
}

# ---------------------------------------------------------------------------
# Helper: genau eine Architektur bauen
# ---------------------------------------------------------------------------
build_one() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc;                     cxx=g++  ;;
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
# Build-Matrix: {arch : erwarteter `file`-Magic-String }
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
