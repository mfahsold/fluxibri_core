#!/usr/bin/env bash
# Install cross compiler for building arm64 binaries on Debian/Ubuntu.
set -euo pipefail
sudo apt-get update
sudo apt-get install -y gcc-aarch64-linux-gnu
