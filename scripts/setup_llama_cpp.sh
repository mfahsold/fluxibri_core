### scripts/setup_llama_cpp.sh
```bash
#!/usr/bin/env bash
# Build go-llama.cpp bindings for Fluxibri
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# Defaults
dry=0; verbose=0; export_only=0
arches=(); local_src=""
LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

usage(){
  cat <<EOF
Usage: $(basename "$0") [--arch list] [--export] [--verbose] [--dry-run] [--local-src path]
EOF
}

# Parse args
while (( $# )); do
  case $1 in
    --dry-run) dry=1 ;;  --verbose) verbose=1 ;;  --export) export_only=1 ;;  
    --arch) IFS=, read -r -a arches <<< "$2"; shift ;;  --local-src) local_src="$2"; shift ;;  
    -h|--help) usage; exit 0 ;;  * ) echo "Unknown $1"; usage; exit 1 ;;
  esac; shift
done

(( verbose )) && set -x

# Default arches if none
if (( ${#arches[@]} == 0 )); then
  case $(uname -m) in
    x86_64) arches=(amd64) ;; aarch64|arm64) arches=(arm64) ;; *) arches=(amd64) ;;
  esac
fi

# Export mode
if (( export_only )); then
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  inc="$root/$LLAMA_DIR/llama.cpp"
  cat <<EOF
export CGO_CFLAGS="-I${inc} -I${inc}/include -I${inc}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS set by build script
EOF
  exit 0
fi

# Ensure llama.cpp submodule present
if [[ ! -d "$LLAMA_DIR/llama.cpp" || ! -f "$LLAMA_DIR/llama.cpp/CMakeLists.txt" ]]; then
  echo "❌ Missing llama.cpp in $LLAMA_DIR" >&2; exit 1
fi

# Local source override
if [[ -n "$local_src" ]]; then
  (( dry )) && echo "+ rm -rf $LLAMA_DIR; cp -a $local_src $LLAMA_DIR" || {
    rm -rf "$LLAMA_DIR"; cp -a "$local_src" "$LLAMA_DIR"
  }
fi

# Clone go-llama.cpp
if [[ ! -f "$LLAMA_DIR/go.mod" ]]; then
  echo "▶ Cloning go-llama.cpp..."
  (( dry )) && echo "+ git clone ... $LLAMA_DIR" || {
    rm -rf "$LLAMA_DIR"; git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"
  }
fi
# Update llama.cpp submodule
git -C "$LLAMA_DIR" submodule update --init --depth=1

apply_patch(){
  patch="patches/1902-cuda.patch"
  echo "▶ applying CUDA patch"
  (( dry )) && echo "+ git -C $LLAMA_DIR/llama.cpp apply --ignore-whitespace -p1 $patch" ||
    git -C "$LLAMA_DIR/llama.cpp" apply --ignore-whitespace -p1 "$patch" || true
}

need_rebuild(){
  [[ ! -f "$1" ]] && return 0
  command -v file &>/dev/null && file "$1" | grep -q "$2" && return 1
  return 0
}

build_arch(){
  local arch=$1 CC CXX extras=()
  case "$arch" in
    amd64) CC=cc; CXX=g++;;
    arm64) CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++; extras=(LLAMA_NO_SIMD=1 CMAKE_ARGS='-DLLAMA_NO_SIMD=ON');;
    *) echo "Unsupported arch $arch" >&2; exit 1;;
  esac
  echo "▶ building libbinding.a for $arch"
  (( dry )) && return
  apply_patch
  mkdir -p "$BUILD_DIR/$arch"
  pushd "$LLAMA_DIR" &>/dev/null
  make clean NO_CUDA=1 CC="$CC" CXX="$CXX" "${extras[@]}" || true
  make libbinding.a NO_CUDA=1 CC="$CC" CXX="$CXX" "${extras[@]}"
  mv -f libbinding.a "$BUILD_DIR/$arch/"
  popd &>/dev/null
}

for arch in "${arches[@]}"; do
  magic=${arch/amd64/Intel 80386}; magic=${magic/arm64/aarch64}
  lib="$BUILD_DIR/$arch/libbinding.a"
  need_rebuild "$lib" "$magic" && build_arch "$arch"
done

echo "🎉 libbinding.a ready for: ${arches[*]}"
```  