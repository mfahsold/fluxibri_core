#!/usr/bin/env bash
# See AGENTS.md for repository guidelines
# ---------------------------------------------------------------------------
#  build libbinding.a for the selected architecture(s)
# ---------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
_is_sourced=0; [[ ${BASH_SOURCE[0]} != "$0" ]] && _is_sourced=1
trap 'rc=$?;
      [[ $rc -ne 0 ]] && echo "❌ setup_llama_cpp.sh failed at $LINENO (rc=$rc)" >&2;
      [[ $_is_sourced -eq 1 ]] && return $rc || exit $rc' ERR

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Options:
  --arch <list>   comma separated target architectures
  --export        print CGO environment variables and exit
  --verbose       show executed commands
  --dry-run       print actions without executing them
  --local-src <path>  copy local go-llama.cpp instead of cloning
  -h, --help      display this help and exit
EOF
}


DRY=0 VERBOSE=0 EXPORT=0 ARCHES="" LOCAL_SRC=""
LOG_FILE=${LOG_FILE:-}

log_step() {
  local msg="$1"
  echo "$msg"
  if [[ -n $LOG_FILE ]]; then
    echo "$msg" >> "$LOG_FILE"
  fi
}

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help) usage; exit 0 ;;
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    --export)  EXPORT=1 ;;
    --arch)    ARCHES=$2; shift ;;
    --local-src)
      LOCAL_SRC=$2
      shift
      ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac; shift
done
ARCHES="${ARCHES//,/ }"

if [[ -z $ARCHES ]]; then
  case $(uname -m) in
    x86_64) ARCHES="amd64" ;;
    aarch64|arm64) ARCHES="arm64" ;;
    *) ARCHES="amd64" ;;
  esac
fi

[[ $VERBOSE -eq 1 ]] && set -x

LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

if [[ -n $LOCAL_SRC ]]; then
  if [[ ! -d $LOCAL_SRC ]]; then
    echo "‼️ provided --local-src directory '$LOCAL_SRC' not found" >&2
    exit 1
  fi
  LOCAL_SRC=$(cd "$LOCAL_SRC" && pwd)
fi

# ----------------------------- EXPORT-Modus ----------------------------------
if (( EXPORT )); then
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  inc="$root/$LLAMA_DIR/llama.cpp"
  cat <<EOF
# CGO headers for all targets
export CGO_CFLAGS="-I${inc} -I${inc}/include -I${inc}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS kommt arch-spezifisch vom Build-Script
EOF
  exit 0
fi


if [[ -n $LOCAL_SRC ]]; then
  log_step "▶ copying local go-llama.cpp from $LOCAL_SRC"
  if (( DRY )); then
    echo "+ rm -rf $LLAMA_DIR"
    echo "+ cp -a $LOCAL_SRC $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    cp -a "$LOCAL_SRC" "$LLAMA_DIR"
  fi
fi

# fetch go-llama.cpp when missing so fluxi up works without manual steps
if [[ ! -f $LLAMA_DIR/go.mod ]]; then
  log_step "▶ fetching go-llama.cpp"
  if (( DRY )); then
    echo "+ git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"
  fi
fi
git -C "$LLAMA_DIR" submodule update --init --depth=1

# ensure the llama.cpp sources exist; fetch submodule on first run
if [[ ! -f $LLAMA_DIR/llama.cpp/CMakeLists.txt ]]; then
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  if [[ ! -f $root/third_party/llama.cpp/CMakeLists.txt ]]; then
    log_step "▶ fetching third_party/llama.cpp submodule"
    if ! git submodule update --init --depth=1 third_party/llama.cpp; then
      echo "❌ failed to update submodule third_party/llama.cpp" >&2
      exit 1
    fi
  fi
  log_step "▶ linking $root/third_party/llama.cpp into $LLAMA_DIR"
  if (( DRY )); then
    echo "+ ln -s $root/third_party/llama.cpp $LLAMA_DIR/llama.cpp || cp -a $root/third_party/llama.cpp $LLAMA_DIR/llama.cpp"
  else
    ln -s "$root/third_party/llama.cpp" "$LLAMA_DIR/llama.cpp" 2>/dev/null || cp -a "$root/third_party/llama.cpp" "$LLAMA_DIR/llama.cpp"
  fi
fi

git -C "$LLAMA_DIR/llama.cpp" reset --hard -q >/dev/null 2>&1 || true
git -C "$LLAMA_DIR/llama.cpp" clean -xfd -q >/dev/null 2>&1 || true
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"
apply_cuda_patch() {
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  patch_file="$root/patches/1902-cuda.patch"
  log_step "▶ applying CUDA patch"
  if (( DRY )); then
    echo "+ git -C $LLAMA_DIR/llama.cpp apply -p1 $patch_file || true"
  else
    git -C "$LLAMA_DIR/llama.cpp" apply -p1 "$patch_file" || true
  fi
  touch "$LLAMA_DIR/prepare"
}


need_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] && return 0
  if command -v file >/dev/null 2>&1; then
    if file "$lib" | grep -q "$magic" >/dev/null 2>&1; then
      return 1
    else
      return 0
    fi
  else
    # without the 'file' utility we cannot verify the architecture
    # assume up-to-date when the library exists
    return 1
  fi
}
build_arch() {
  local arch=$1
  local CC CXX EXTRA
  case $arch in
    amd64) CC=cc; CXX=g++; EXTRA=() ;;
    arm64)
      CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++
      EXTRA=(
        LLAMA_NO_SIMD=1
        CMAKE_ARGS="-DLLAMA_NO_SIMD=ON -DLLAMA_NATIVE=OFF -DLLAMA_AVX=OFF \
                    -DLLAMA_FMA=OFF  -DLLAMA_AVX2=OFF -DLLAMA_F16C=OFF"
      ) ;;
    *) echo "‼️  unsupported arch $arch" >&2; return 1 ;;
  esac
  log_step "▶ building libbinding.a for $arch"
  echo "🔨 building libbinding.a for $arch"
  apply_cuda_patch || return 1
  (( DRY )) && return
  (
    cd "$LLAMA_DIR"
    make clean NO_CUDA=1 CC="$CC" CXX="$CXX" "${EXTRA[@]}" || true
    make libbinding.a NO_CUDA=1 CC="$CC" CXX="$CXX" "${EXTRA[@]}"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
  log_step "✅ finished $arch build"
}

declare -A MAGIC=( [amd64]="Intel 80386" [arm64]="aarch64" )
for arch in $ARCHES; do
  magic=${MAGIC[$arch]}
  lib="$BUILD_DIR/$arch/libbinding.a"
  if need_rebuild "$lib" "$magic"; then
    build_arch "$arch"
  else
    echo "✅ $arch library up-to-date"
  fi
done

echo "🎉 libbinding.a ready  (paths: $BUILD_DIR/{${ARCHES// /,}})"
