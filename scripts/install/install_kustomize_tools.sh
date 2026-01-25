#!/usr/bin/env bash
set -euo pipefail

# Ensures kustomize and kubeconform binaries are available. Installs pinned versions
# under $BIN_DIR (defaults to ~/.local/bin) when they are missing or when
# FORCE_INSTALL=1 is provided.

KUSTOMIZE_VERSION=${KUSTOMIZE_VERSION:-5.4.2}
KUBECONFORM_VERSION=${KUBECONFORM_VERSION:-0.6.6}
BIN_DIR=${BIN_DIR:-"$HOME/.local/bin"}
FORCE_INSTALL=${FORCE_INSTALL:-0}

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)

case "$OS" in
  linux|darwin)
    ;;
  *)
    echo "error: unsupported OS '$OS'" >&2
    exit 1
    ;;
esac

case "$ARCH" in
  x86_64|amd64)
    ARCH="amd64"
    ;;
  arm64|aarch64)
    ARCH="arm64"
    ;;
  *)
    echo "error: unsupported architecture '$ARCH'" >&2
    exit 1
    ;;
esac

mkdir -p "$BIN_DIR"

need_install() {
  local binary="$1"
  if [[ "$FORCE_INSTALL" == "1" ]]; then
    return 0
  fi
  ! command -v "$binary" >/dev/null 2>&1
}

install_kustomize() {
  local url="https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv${KUSTOMIZE_VERSION}/kustomize_v${KUSTOMIZE_VERSION}_${OS}_${ARCH}.tar.gz"
  local tmpdir
  tmpdir=$(mktemp -d)
  trap 'rm -rf "$tmpdir"' EXIT
  curl -sSL "$url" -o "$tmpdir/kustomize.tgz"
  tar -xzf "$tmpdir/kustomize.tgz" -C "$tmpdir"
  install "$tmpdir/kustomize" "$BIN_DIR/kustomize"
  echo "✓ Installed kustomize v${KUSTOMIZE_VERSION} to $BIN_DIR"
  trap - EXIT
  rm -rf "$tmpdir"
}

install_kubeconform() {
  local url="https://github.com/yannh/kubeconform/releases/download/v${KUBECONFORM_VERSION}/kubeconform-${OS}-${ARCH}.tar.gz"
  local tmpdir
  tmpdir=$(mktemp -d)
  trap 'rm -rf "$tmpdir"' EXIT
  curl -sSL "$url" -o "$tmpdir/kubeconform.tgz"
  tar -xzf "$tmpdir/kubeconform.tgz" -C "$tmpdir"
  install "$tmpdir/kubeconform" "$BIN_DIR/kubeconform"
  echo "✓ Installed kubeconform v${KUBECONFORM_VERSION} to $BIN_DIR"
  trap - EXIT
  rm -rf "$tmpdir"
}

if need_install kustomize; then
  install_kustomize
fi

if need_install kubeconform; then
  install_kubeconform
fi
