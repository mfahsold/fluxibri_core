#!/usr/bin/env bash
# ----------------------------------------------------------------------------
#  build libbinding.a for all requested arches (currently amd64 + arm64)
# ----------------------------------------------------------------------------
set -uo pipefail ; shopt -s inherit_errexit 2>/dev/null || true

# generic trap (funktioniert auch bei 'source')
_src=0; [[ ${BASH_SOURCE[0]} != "$0" ]] && _src=1
trap 'rc=$?;
      [[ $rc -ne 0 ]] && echo "❌ setup_llama_cpp.sh failed at $LINENO (rc=$rc)" >&2;
      [[ $_src -eq 1 ]] && return $rc || exit $rc' ERR

# ---------- Optionen --------------------------------------------------------
DRY=0 VERBOSE=0 EXPORT=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    --export)  EXPORT=1 ;;
    *) echo "Unknown option $1" >&2; exit 2 ;;
  esac; shift
done
[[ $VERBOSE -eq 1 ]] && set -x

LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

# ---------- Export-Modus (nur CGO-Flags) ------------------------------------
if (( EXPORT )); then
  repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  inc="$repo_root/$LLAMA_DIR/llama.cpp"
  lib="$repo_root/$LLAMA_DIR/build/amd64"
  cat <<EOF
export CGO_ENABLED=1
export CGO_CFLAGS="-I$inc"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
#  LDFLAGS werden im Build-Script je Arch gesetzt
EOF
  exit 0
fi

echo "🔧 prepare go-llama.cpp (binding library)"

[[ -d $LLAMA_DIR ]] || git submodule update --init --depth=1 "$LLAMA_DIR"

go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# ---------- Hilfsfunktionen -------------------------------------------------
need_rebuild() { [[ ! -f $1 ]] || ! file "$1" | grep -q "$2"; }

build_arch() {
  arch=$1
  case $arch in
    amd64) CC=cc   ; CXX=g++   ; EXTRA=() ;;
    arm64) CC=aarch64-linux-gnu-gcc ; CXX=aarch64-linux-gnu-g++ \
          ; EXTRA=(LLAMA_NO_SIMD=1) ;;   # alle x86-SIMD Flags aus!
    *) echo "‼️ unsupported arch $arch" >&2; return 1 ;;
  esac

  echo "🔨 build libbinding.a for $arch"
  (( DRY )) && { echo "+ make ${EXTRA[*]} …"; return; }
  ( cd "$LLAMA_DIR"
    make clean NO_CUDA=1 CC=$CC CXX=$CXX "${EXTRA[@]}" || true
    make libbinding.a NO_CUDA=1 CC=$CC CXX=$CXX "${EXTRA[@]}"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

matrix=( "amd64:Intel 80386" "arm64:aarch64" )
for spec in "${matrix[@]}"; do
  IFS=: read -r arch magic <<<"$spec"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if need_rebuild "$lib" "$magic"; then
    build_arch "$arch"
  else
    echo "✅ $arch library up-to-date"
  fi
done

echo -e "🎉 libbinding.a ready.\n   use e.g. CGO_LDFLAGS=\"-L\$PWD/$BUILD_DIR/amd64 -lbinding -pthread\""
