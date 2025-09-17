#!/usr/bin/env bash
set -euo pipefail

# Build and install the BitNet stub library with CMake and emit a pkg-config file.
# Usage: scripts/setup_bitnet.sh [--arch amd64|arm64] [--prefix install_dir]

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

GO_BIN=${GO_BINARY:-go}
arch="$($GO_BIN env GOARCH)"
prefix="install"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      arch="$2"; shift 2 ;;
    --prefix)
      prefix="$2"; shift 2 ;;
    -h|--help)
      cat <<'EOF_HELP'
Usage: scripts/setup_bitnet.sh [--arch ARCH] [--prefix DIR]

Builds the BitNet C stub and installs headers/pkg-config files under
third_party/bitnet/build/<arch>/<prefix>.
EOF_HELP
      exit 0 ;;
    *)
      flux_die "Unknown flag: $1" ;;
  esac
done

flux_require_command "$GO_BIN" cmake

root_dir="$(flux_repo_root)"
src_dir="$root_dir/third_party/bitnet"
build_dir="$src_dir/build/$arch"
install_dir="$build_dir/$prefix"

flux_log_info "Building BitNet stub (arch=$arch, prefix=$prefix)"
flux_ensure_dir "$build_dir"

cmake -S "$src_dir" -B "$build_dir" \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_INSTALL_PREFIX="$install_dir"
cmake --build "$build_dir" --config Release --parallel "${MAKE_JOBS:-$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)}"
cmake --install "$build_dir" --config Release

pc_dir="$install_dir/lib/pkgconfig"
if [[ -d "$pc_dir" ]]; then
  flux_log_success "BitNet pkg-config at: $pc_dir/bitnet.pc"
  flux_log_info "export PKG_CONFIG_PATH=\"$pc_dir\${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\""
else
  flux_log_warn "pkg-config directory missing: $pc_dir"
fi
