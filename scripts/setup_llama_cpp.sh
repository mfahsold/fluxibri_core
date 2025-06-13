#!/usr/bin/env bash
# ----------------------------------------------------------------------------
#  Build or prepare the go-llama.cpp binding library (libbinding.a)
#
#  Usage:
#    scripts/setup_llama_cpp.sh            # build library (host)
#    source <(scripts/setup_llama_cpp.sh --export)   # just export CGO flags
#
#  Options:
#    --dry-run   show commands without executing them
#    --verbose   enable set -x
# ----------------------------------------------------------------------------

set -uo pipefail
shopt -s inherit_errexit 2>/dev/null || true

is_sourced=0
[[ "${BASH_SOURCE[0]}" != "$0" ]] && is_sourced=1
trap '_e=$?; [[ $_e -ne 0 ]] && \
      { echo "❌ setup_llama_cpp.sh failed @${LINENO} (exit $_e)" >&2; }; \
      [[ $is_sourced -eq 1 ]] && return $_e || exit $_e' ERR

# --- Optionen ---------------------------------------------------------------
DRY_RUN=0 VERBOSE=0 MODE_EXPORT=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run)  DRY_RUN=1 ;;
    --verbose)  VERBOSE=1 ;;
    --export)   MODE_EXPORT=1 ;;
    *) echo "Unbekannte Option $1" >&2; exit 2 ;;
  esac; shift
done
[[ $VERBOSE -eq 1 ]] && set -x

LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

# ----- reiner Export-Modus ---------------------------------------------------
if [[ $MODE_EXPORT -eq 1 ]]; then
  # absoluter Pfad, damit Aufrufer aus beliebigem Verzeichnis sourcen kann
  if [[ -n ${KO_DATA_PATH:-} ]]; then
    prefix="/ko_app/src/github.com/mfahsold/llm_local"
  else
    prefix="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  fi
  inc="${prefix}/third_party/go-llama.cpp/llama.cpp"
  cat <<EOF
export CGO_ENABLED=1
export CGO_CFLAGS="-I${inc}"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
# CGO_LDFLAGS wird zur Laufzeit pro Architektur gesetzt (siehe build-Scripts)
EOF
  exit 0
fi

echo "🔧 Vorbereitung von go-llama.cpp (Binding-Bibliothek)"

# ----- Submodule sicherstellen ---------------------------------------------
if [[ ! -d "$LLAMA_DIR" ]]; then
  echo "   Initialisiere Git-Submodule …"
  git submodule update --init --depth=1 "$LLAMA_DIR"
fi

go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

needs_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] && return 0
  ! file "$lib" | grep -q "$magic"
}

build_one() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc               ; cxx=g++ ;;
    arm64) cc=aarch64-linux-gnu-gcc ; cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️  unsupported arch $arch" >&2; return 1 ;;
  esac
  echo "🔨 Baue libbinding.a für $arch"
  [[ $DRY_RUN -eq 1 ]] && {
    echo "(cd $LLAMA_DIR && make clean NO_CUDA=1 CC=$cc CXX=$cxx && make libbinding.a …)"
    return 0
  }
  ( cd "$LLAMA_DIR"
    make clean NO_CUDA=1 CC="$cc" CXX="$cxx" || true
    make libbinding.a NO_CUDA=1 CC="$cc" CXX="$cxx"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# -------- Build-Matrix ------------------------------------------------------
build_specs=("amd64:Intel 80386")
for spec in "${build_specs[@]}"; do
  IFS=: read -r arch magic <<<"$spec"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if needs_rebuild "$lib" "$magic"; then
    build_one "$arch"
  else
    echo "✅ $arch-Library bereits aktuell"
  fi
done

echo "🎉 libbinding.a fertig – nutze im Build:"
echo "   CGO_LDFLAGS=\"-L\$(pwd)/$BUILD_DIR/amd64 -lbinding -pthread\""
