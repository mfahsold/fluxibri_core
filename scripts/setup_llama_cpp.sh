#!/usr/bin/env bash
# build static libbinding.a für amd64/arm64 (idempotent)
set -Eeuo pipefail
trap 'echo "❌ llama‑setup failed @ ${BASH_SOURCE[0]}:${LINENO}" >&2' ERR

LLAMA_DIR=third_party/go-llama.cpp
BUILD_DIR="$LLAMA_DIR/build"
ARCHES=(amd64 arm64)

if [[ ${1:-} == --export ]]; then
  # Wird von build_everything.sh inline gesourct
  cat <<'EOF'
export CGO_CFLAGS="-I$(pwd)/third_party/go-llama.cpp/llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS=""   # wird pro Arch im Build‑Loop überschrieben
EOF
  exit 0
fi

echo "🔧 fetching go‑llama.cpp"
git submodule update --init --depth=1 "$LLAMA_DIR"
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

build_one() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc;                     cxx=g++  ;;
    arm64) cc=aarch64-linux-gnu-gcc;  cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️  unsupported arch $arch" >&2; return 1 ;;
  esac

  echo "🔨 building libbinding.a → $arch"
  (
    cd "$LLAMA_DIR"
    make clean libbinding.a NO_CUDA=1 CC="$cc" CXX="$cxx"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

for a in "${ARCHES[@]}"; do
  [[ -f "$BUILD_DIR/$a/libbinding.a" ]] || build_one "$a"
done

echo "✅ llama libs ready in $BUILD_DIR/{${ARCHES[*]}}"
