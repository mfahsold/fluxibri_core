#!/usr/bin/env bash
# build libs once, for every arch required
set -Eeuo pipefail
trap 'echo "❌ llama‑setup failed @ $LINENO" >&2; exit 1' ERR

LLAMA_DIR=third_party/go-llama.cpp
BUILD_DIR="$LLAMA_DIR/build"

# --export ⇒ nur Variablen erzeugen
if [[ ${1:-} == "--export" ]]; then
  # Pfad nur setzen, wenn er noch nicht existiert
  if [[ -z ${CGO_CFLAGS:-} ]]; then
    if [[ -n ${KO_DATA_PATH:-} ]]; then   # ko-Container
      export CGO_CFLAGS="-I/ko_app/src/third_party/go-llama.cpp/llama.cpp"
    else                                  # Host-Build
      export CGO_CFLAGS="-I$(pwd)/third_party/go-llama.cpp/llama.cpp"
    fi
    export CGO_CXXFLAGS="$CGO_CFLAGS"
  fi
  : "${CGO_LDFLAGS:=}"                    # unverändert lassen, falls schon gesetzt
  exit 0
fi
echo "🔧 preparing go‑llama.cpp"
git submodule update --init --depth=1 "$LLAMA_DIR"
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# Hilfsfunktion: ist lib entweder nicht vorhanden oder falsche Architektur?
needs_rebuild() {
  local file=$1 magic=$2
  [[ ! -f "$file" ]] || ! file "$file" | grep -q "$magic"
}

build_one () {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc;                     cxx=g++ ;;
    arm64) cc=aarch64-linux-gnu-gcc;  cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️ unsupported arch $arch" >&2; return ;;
  esac
  echo "🔨 (re)building libbinding.a for $arch"
  ( cd "$LLAMA_DIR" && make clean libbinding.a NO_CUDA=1 CC=$cc CXX=$cxx )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# erwartete magische Strings laut `file`
for spec in "amd64:Intel 80386" "arm64:AArch64"; do
  IFS=: read -r arch magic <<<"$spec"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if needs_rebuild "$lib" "$magic"; then
    build_one "$arch"
  else
    echo "✅ $arch‑library already up‑to‑date"
  fi
done
