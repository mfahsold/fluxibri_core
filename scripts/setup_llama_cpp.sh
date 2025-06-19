#!/usr/bin/env bash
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
  -h, --help      display this help and exit
EOF
}


DRY=0 VERBOSE=0 EXPORT=0 ARCHES=""

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help) usage; exit 0 ;;
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    --export)  EXPORT=1 ;;
    --arch)    ARCHES=$2; shift ;;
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
# commit including Phi‑3 support and compatible with our CUDA patch
# commit or branch with Phi-3 support compatible with our CUDA patch
# previous commit hash caused 404 when downloading via codeload on CI.
# use the upstream branch name instead to ensure archive availability
LLAMA_CPP_COMMIT="gg/add-phi-3-support"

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
    if ! git clone --depth=1 --branch "$ref" "$repo" "$dst"; then
      echo "⚠️  git clone failed, falling back to archive" >&2
      if ! download_archive "$dst" "$repo" "$ref"; then
        echo "‼️  failed to fetch $repo" >&2
        echo "   verify network access or use a local mirror" >&2
        echo "   expected commit $LLAMA_CPP_COMMIT" >&2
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

clone_if_missing "$LLAMA_DIR" "$LLAMA_REPO" "$LLAMA_REF"
ensure_submodule "$LLAMA_DIR" llama.cpp
# always clean the submodule before updating to avoid leftover files
git -C "$LLAMA_DIR/llama.cpp" reset --hard -q >/dev/null 2>&1 || true
git -C "$LLAMA_DIR/llama.cpp" clean -xfd -q >/dev/null 2>&1 || true
# Ensure the submodule uses the branch with Phi-3 support
verify_phi3() {
  grep -qri "phi-3" "$LLAMA_DIR/llama.cpp" 2>/dev/null
}

if ! verify_phi3; then
  echo "ℹ️  re-fetching llama.cpp with Phi-3 support" >&2
  rm -rf "$LLAMA_DIR/llama.cpp"
  ensure_submodule "$LLAMA_DIR" llama.cpp
  if [[ -e $LLAMA_DIR/llama.cpp/.git ]]; then
    git -C "$LLAMA_DIR/llama.cpp" fetch --depth=1 origin "refs/heads/$LLAMA_CPP_COMMIT:refs/remotes/origin/$LLAMA_CPP_COMMIT"
    git -C "$LLAMA_DIR/llama.cpp" checkout -q FETCH_HEAD
  fi
fi

if ! verify_phi3; then
  echo "❌ Phi-3 support missing in llama.cpp" >&2
  echo "   See docs/guides/Troubleshooting.md for recovery steps." >&2
  exit 1
fi
patch_src="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/patches/1902-cuda-header.patch"
cp "$patch_src" "$LLAMA_DIR/patches/1902-cuda-header.patch"
# Make build resilient if the CUDA patch no longer applies
if ! grep -q "1902-cuda-header.patch" "$LLAMA_DIR/Makefile"; then
  sed -i 's@patch -p1 < ../patches/1902-cuda.patch@patch -N -p1 < ../patches/1902-cuda.patch >/dev/null || true@' "$LLAMA_DIR/Makefile"
  printf '\tcd llama.cpp && patch -N -p1 < ../patches/1902-cuda-header.patch >/dev/null || true\n' | sed -i '/1902-cuda.patch/r /dev/stdin' "$LLAMA_DIR/Makefile"
fi
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"
apply_cuda_patch() {
  local dir="$LLAMA_DIR/llama.cpp"
  (cd "$dir" && patch -N -p1 < ../patches/1902-cuda-header.patch >/dev/null || true)
  (cd "$dir" && patch -N -p1 < ../patches/1902-cuda.patch >/dev/null || true)
  if (cd "$dir" && find . -name '*.rej' -o -name '*.orig' | grep -q .); then
    echo "⚠️ CUDA patch failed for $(git -C "$dir" rev-parse --short HEAD) – proceeding without GPU tweaks" >&2
    (cd "$dir" && find . -name '*.rej' -o -name '*.orig' -delete)
  fi
}


need_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] && return 0
  if command -v file >/dev/null 2>&1; then
    file "$lib" | grep -q "$magic"
    [[ $? -ne 0 ]]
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
