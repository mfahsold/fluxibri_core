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
export CGO_CFLAGS="-I${inc} -I${inc}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS kommt arch-spezifisch vom Build-Script
EOF
  exit 0
fi

# ------------------------------- Clone sources --------------------------------
LLAMA_REPO="https://github.com/mfahsold/go-llama.cpp.git"
# Phi-3 support lives on the upstream branch gg/add-phi-3-support
LLAMA_REF="master"
# commit including Phi-3 support. The old 1902-cuda patch is no longer applied
# see docs/guides/Troubleshooting.md for details
LLAMA_CPP_COMMIT="ac43576124a75c2de6e333ac31a3444ff9eb9458"

download_archive() {
  local dst=$1 repo=$2 ref=$3
  local base=${repo%.git}
  local url=${base/https:\/\/github.com/https:\/\/codeload.github.com}/zip/$ref
  echo "ℹ️  downloading $url" >&2
  local tmp
  tmp=$(mktemp -d)
  if curl -L "$url" -o "$tmp/archive.zip"; then
    unzip -q "$tmp/archive.zip" -d "$tmp"
    local inner
    inner=$(find "$tmp" -mindepth 1 -maxdepth 1 -type d | head -n1)
    mkdir -p "$(dirname "$dst")"
    mv "$inner" "$dst"
    rm -rf "$tmp"
    return 0
  fi
  rm -rf "$tmp"
  return 1
}

clone_if_missing() {
  local dst=$1 repo=$2 ref=$3
  if [[ ! -d $dst/.git ]]; then
    (( DRY )) && { echo "+ git clone --depth=1 --branch $ref $repo $dst"; return; }
    rm -rf "$dst"
    local git_err=""
    if ! git_err=$(git clone --depth=1 --branch "$ref" "$repo" "$dst" 2>&1); then
      local base=${repo%.git}
      local url=${base/https:\/\/github.com/https:\/\/codeload.github.com}/zip/$ref
      msg="⚠️  git clone failed: $git_err"
      echo "$msg" >&2
      [[ -n $LOG_FILE ]] && echo "$msg" >> "$LOG_FILE"
      msg="ℹ️  falling back to archive: $url"
      echo "$msg" >&2
      [[ -n $LOG_FILE ]] && echo "$msg" >> "$LOG_FILE"
      if ! download_archive "$dst" "$repo" "$ref"; then
        msg="‼️  unable to fetch $repo"
        hint="   inspect network access or provide a local mirror path"
        echo "$msg" >&2
        echo "$hint" >&2
        [[ -n $LOG_FILE ]] && { echo "$msg" >> "$LOG_FILE"; echo "$hint" >> "$LOG_FILE"; }
        return 1
      fi
    fi
  fi
}

ensure_submodule() {
  local path=$1 sub=$2
  # (re)fetch submodule if directory missing or not a git repo
  if [[ ! -d $path/$sub/.git ]]; then
    (( DRY )) && { echo "+ git -C $path submodule update --init --depth=1 $sub"; return; }
    if ! git -C "$path" submodule update --init --depth=1 "$sub"; then
      local repo
      if [[ -f "$path/.gitmodules" ]]; then
        repo=$(grep -A2 "\[submodule \"$sub\"\]" "$path/.gitmodules" | awk '/url/ {print $3}')
      fi
      echo "⚠️  submodule fetch failed, trying archive" >&2
      rm -rf "$path/$sub"
      download_archive "$path/$sub" "$repo" "$LLAMA_CPP_COMMIT"
    fi
  fi
}

if [[ -n $LOCAL_SRC ]]; then
  log_step "▶ copying local go-llama.cpp from $LOCAL_SRC"
  if (( DRY )); then
    echo "+ rm -rf $LLAMA_DIR"
    echo "+ cp -a $LOCAL_SRC $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    cp -a "$LOCAL_SRC" "$LLAMA_DIR"
  fi
else
  log_step "▶ cloning go-llama.cpp sources"
  clone_if_missing "$LLAMA_DIR" "$LLAMA_REPO" "$LLAMA_REF"
  log_step "✅ clone complete"
fi
ensure_submodule "$LLAMA_DIR" llama.cpp
if [[ ! -d $LLAMA_DIR/llama.cpp ]]; then
  echo "❌ $LLAMA_DIR/llama.cpp missing after clone" >&2
  echo "   verify network access and submodule configuration" >&2
  exit 1
fi
current=""
if [[ -d $LLAMA_DIR/llama.cpp/.git ]]; then
  current=$(git -C "$LLAMA_DIR/llama.cpp" rev-parse HEAD 2>/dev/null || true)
  if [[ -n $current && $current != "$LLAMA_CPP_COMMIT" ]]; then
    echo "❌ $LLAMA_DIR/llama.cpp at $current, expected $LLAMA_CPP_COMMIT" >&2
    echo "   run: git -C $LLAMA_DIR/llama.cpp checkout $LLAMA_CPP_COMMIT" >&2
    exit 1
  fi
fi
if (( DRY )); then
  echo "+ git -C $LLAMA_DIR/llama.cpp fetch --depth=1 origin $LLAMA_CPP_COMMIT"
  echo "+ git -C $LLAMA_DIR/llama.cpp checkout -q $LLAMA_CPP_COMMIT"
  echo "+ git -C $LLAMA_DIR/llama.cpp rev-parse --short HEAD"
else
  git -C "$LLAMA_DIR/llama.cpp" fetch --depth=1 origin "$LLAMA_CPP_COMMIT"
  git -C "$LLAMA_DIR/llama.cpp" checkout -q "$LLAMA_CPP_COMMIT"
  head=$(git -C "$LLAMA_DIR/llama.cpp" rev-parse --short HEAD)
  want=${LLAMA_CPP_COMMIT:0:${#head}}
  if [[ $head != $want ]]; then
    echo "❌ expected $LLAMA_CPP_COMMIT but found $head in $LLAMA_DIR/llama.cpp" >&2
    echo "   try: git -C $LLAMA_DIR/llama.cpp fetch --depth=1 origin $LLAMA_CPP_COMMIT && git -C $LLAMA_DIR/llama.cpp checkout -q $LLAMA_CPP_COMMIT" >&2
    exit 1
  fi
fi
# always clean the submodule before updating to avoid leftover files
git -C "$LLAMA_DIR/llama.cpp" reset --hard -q >/dev/null 2>&1 || true
git -C "$LLAMA_DIR/llama.cpp" clean -xfd -q >/dev/null 2>&1 || true
# Ensure the submodule matches the pinned commit
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"
apply_cuda_patch() {
  log_step "▶ skipping CUDA patch"
  touch "$LLAMA_DIR/prepare"
  return 0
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
