#!/usr/bin/env bash
set -euo pipefail

# Build and install the BitNet stub library with CMake and emit a pkg-config file.
# Usage: scripts/setup_bitnet.sh [--arch amd64|arm64] [--prefix install_dir]

arch="$(go env GOARCH)"
prefix="install"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      arch="$2"; shift 2 ;;
    --prefix)
      prefix="$2"; shift 2 ;;
    *)
      echo "unknown flag: $1" >&2; exit 2 ;;
  esac
done

root_dir="$(cd "$(dirname "$0")/.." && pwd)"
src_dir="$root_dir/third_party/bitnet"
build_dir="$src_dir/build/$arch"
install_dir="$build_dir/$prefix"

mkdir -p "$build_dir"
cmake -S "$src_dir" -B "$build_dir" -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$install_dir"
cmake --build "$build_dir" --config Release --parallel
cmake --install "$build_dir" --config Release

pc_dir="$install_dir/lib/pkgconfig"
if [[ -d "$pc_dir" ]]; then
  echo "BitNet pkg-config at: $pc_dir/bitnet.pc"
fi

echo "BitNet stub built for $arch. To use in this shell, export:"
echo "  export PKG_CONFIG_PATH=\"$pc_dir\${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\""

