#!/usr/bin/env bash
# Install the Go toolchain from a local tarball.
# Usage: ./scripts/install_go_local.sh [tarball]
set -euo pipefail
GO_BIN=${GO_BINARY:-go}
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"
require_sudo
# Silence mise warning about idiomatic version files
mise settings add idiomatic_version_file_enable_tools python >/dev/null

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) go_arch=amd64 ;;
  aarch64|arm64) go_arch=arm64 ;;
  *)
    echo "Unsupported architecture $arch" >&2
    exit 1
    ;;
esac
GO_TAR="${1:-go1.24.3.linux-${go_arch}.tar.gz}"

if [ ! -f "$GO_TAR" ]; then
    echo "Tarball $GO_TAR not found – attempting download" >&2
    url="https://go.dev/dl/$GO_TAR"
    if ! curl -fsSL "$url" -o "$GO_TAR"; then
        echo "Failed to download Go from $url" >&2
        exit 1
    fi
fi

sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "$GO_TAR"
profile="$HOME/.profile"
mkdir -p "$HOME/.go/bin"

if ! grep -q '/usr/local/go/bin' "$profile" 2>/dev/null; then
    echo 'export PATH=$PATH:/usr/local/go/bin' >> "$profile"
fi

if ! grep -q 'export GOPATH' "$profile" 2>/dev/null; then
    cat >> "$profile" <<'EOF'

# Set Go workspace
export GOPATH="$HOME/.go"
export PATH="$GOPATH/bin:$PATH"
EOF
fi

export PATH=$PATH:/usr/local/go/bin

"$GO_BIN" version

# Build llama.cpp and prepare CGO flags
repo_root="$(cd "$script_dir/.." && pwd)"
pushd "$repo_root" >/dev/null
bash "$script_dir/setup_llama_cpp.sh" --arch "$($GO_BIN env GOARCH)"
"$GO_BIN" run ./cmd/loadenv >/dev/null
source local_env/llama_env.sh
CGO_ENABLED=1 "$GO_BIN" test ./...
popd >/dev/null
