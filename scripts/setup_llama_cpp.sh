#!/usr/bin/env bash
# ----------------------------------------------------------------------------
#  Build or prepare the go-llama.cpp binding library (libbinding.a)
#
#  Usage:
#    scripts/setup_llama_cpp.sh               # build library (host)
#    source <(scripts/setup_llama_cpp.sh --export)   # just export CGO flags
#
#  Options:
#    --dry-run   show commands without executing them
#    --verbose   enable set -x
# ----------------------------------------------------------------------------

set -uo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# ----- generic error trap (works for sourced + executed) --------------------
_is_sourced=0 ; [[ "${BASH_SOURCE[0]}" != "$0" ]] && _is_sourced=1
trap '_rc=$?;
      [[ $_rc -ne 0 ]] && echo "❌ setup_llama_cpp.sh failed at ${LINENO} (exit $_rc)" >&2;
      [[ $_is_sourced -eq 1 ]] && return $_rc || exit $_rc' ERR

# ----- options --------------------------------------------------------------
DRY_RUN=0 VERBOSE=0 MODE_EXPORT=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run)  DRY_RUN=1 ;;
    --verbose)  VERBOSE=1 ;;
    --export)   MODE_EXPORT=1 ;;
    *) echo "Unknown option $1" >&2; exit 2 ;;
  esac; shift
done
[[ $VERBOSE -eq 1 ]] && set -x

LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

# ----- EXPORT-ONLY mode -----------------------------------------------------
if [[ $MODE_EXPORT -eq 1 ]]; then
  if [[ -n ${KO_DATA_PATH:-} ]]; then
    _prefix="/ko_app/src/github.com/mfahsold/llm_local"
  else
    _prefix="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  fi
  _inc="${_prefix}/third_party/go-llama.cpp/llama.cpp"
  _lib="${_prefix}/third_party/go-llama.cpp/build/amd64"   # default arch
  cat <<EOF
export CGO_ENABLED=1
export CGO_CFLAGS="-I${_inc}"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
export CGO_LDFLAGS="-L${_lib} -lbinding -pthread"
EOF
  exit 0
fi

echo "🔧 preparing go-llama.cpp (binding library)"

# ----- ensure submodule -----------------------------------------------------
if [[ ! -d "$LLAMA_DIR" ]]; then
  echo "   cloning submodule …"
  git submodule update --init --depth=1 "$LLAMA_DIR"
fi

# point go.mod to local checkout
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# utility: determine whether rebuild is needed
_need_rebuild() { [[ ! -f $1 ]] || ! file "$1" | grep -q "$2"; }

_build_one() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc ;               cxx=g++  ;;
    arm64) cc=aarch64-linux-gnu-gcc ; cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️  unsupported arch $arch" >&2; return 1 ;;
  esac
  echo "🔨 building libbinding.a for $arch"
  [[ $DRY_RUN -eq 1 ]] && {
    echo "(cd $LLAMA_DIR && make clean NO_CUDA=1 CC=$cc CXX=$cxx; make libbinding.a …)"
    return 0
  }
  ( cd "$LLAMA_DIR"
    make clean NO_CUDA=1 CC="$cc" CXX="$cxx" || true
    make libbinding.a NO_CUDA=1 CC="$cc" CXX="$cxx"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# ----- build matrix ---------------------------------------------------------
declare -a MATRIX=( "amd64:Intel 80386" )
for spec in "${MATRIX[@]}"; do
  IFS=: read -r arch magic <<<"$spec"
  _lib="$BUILD_DIR/$arch/libbinding.a"
  if _need_rebuild "$_lib" "$magic"; then
    _build_one "$arch"
  else
    echo "✅ $arch library already up-to-date"
  fi
done

echo "🎉 libbinding.a ready – use:"
echo "   CGO_LDFLAGS=\"-L\$(pwd)/$BUILD_DIR/amd64 -lbinding -pthread\""
