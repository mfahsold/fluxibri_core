#!/usr/bin/env bash
# Install cross compiler for building arm64 binaries on Debian/Ubuntu.
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_require_sudo
sudo apt-get update
sudo apt-get install -y gcc-aarch64-linux-gnu
