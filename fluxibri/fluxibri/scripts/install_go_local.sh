#!/usr/bin/env bash
# Install the Go toolchain from a local tarball.
# Usage: ./scripts/install_go_local.sh [tarball]
set -euo pipefail

GO_TAR="${1:-go1.24.1.linux-amd64.tar.gz}"

if [ ! -f "$GO_TAR" ]; then
    echo "Tarball $GO_TAR not found" >&2
    exit 1
fi

sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "$GO_TAR"
if ! grep -q '/usr/local/go/bin' ~/.profile 2>/dev/null; then
    echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile
fi
export PATH=$PATH:/usr/local/go/bin

go version
