#!/usr/bin/env bash
# Cross-compile static bare-metal Linux ARM64 (aarch64-unknown-linux-musl)
# worker and control binaries for edge nodes (Jetson, Pi 5, T14s).
#
# Output binaries are staged in build/linux-arm64/:
#   - fluxibri-on-demand  (standby worker proxy)
#   - fluxibri-ax-vision  (Axera AX650/AX8850 NPU vision worker)
#   - fluxibri-control    (local status and MCP stdio client)
#
# Static musl binaries carry zero dynamic library dependencies, so one build
# runs identically across Ubuntu 22.04 (Jetson), Debian 13 (Pi 5), and Ubuntu
# ARM64 (T14s) without installing a Rust compiler on edge appliances.

set -euo pipefail

if_available=0
quiet=0
while [ $# -gt 0 ]; do
  case "$1" in
    --if-available) if_available=1; shift ;;
    --quiet) quiet=1; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

repo=$(cd "$(dirname "$0")/.." && pwd)
out_dir="$repo/build/linux-arm64"
target="aarch64-unknown-linux-musl"

log() {
  [ "$quiet" = 1 ] || printf '%s\n' "$*"
}

skip_or_fail() {
  if [ "$if_available" = 1 ]; then
    log "note: $1 (skipping static Linux ARM64 cross-build)"
    exit 77
  fi
  printf 'error: %s\n' "$1" >&2
  exit 1
}

cargo_cmd=()
linker_env=()

host_os=$(uname -s)
host_arch=$(uname -m)

# Prefer a rustup toolchain that has the static musl target installed.
rustup_bin=""
if command -v rustup >/dev/null 2>&1; then
  rustup_bin=$(command -v rustup)
elif [ -x /opt/homebrew/opt/rustup/bin/rustup ]; then
  rustup_bin=/opt/homebrew/opt/rustup/bin/rustup
elif [ -x "$HOME/.cargo/bin/rustup" ]; then
  rustup_bin="$HOME/.cargo/bin/rustup"
fi

if [ -n "$rustup_bin" ] && "$rustup_bin" target list --installed 2>/dev/null | grep -qx "$target"; then
  tc_cargo=$("$rustup_bin" which cargo)
  tc_rustc=$("$rustup_bin" which rustc)
  tc_bindir=$(dirname "$tc_rustc")
  export PATH="$tc_bindir:$PATH"
  export RUSTC="$tc_rustc"
  cargo_cmd=("$tc_cargo" build --locked --release --target "$target")
  if command -v aarch64-linux-musl-gcc >/dev/null 2>&1; then
    linker_env=(CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER=aarch64-linux-musl-gcc)
  elif [ "$host_os" = "Linux" ] && [ "$host_arch" = "aarch64" ] && command -v musl-gcc >/dev/null 2>&1; then
    linker_env=(CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER=musl-gcc)
  else
    linker_env=(CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER=rust-lld)
  fi
elif [ "$host_os" = "Linux" ] && [ "$host_arch" = "aarch64" ] && command -v cargo >/dev/null 2>&1; then
  target=""
  cargo_cmd=(cargo build --locked --release)
else
  skip_or_fail "install rustup with target '$target' (e.g. brew install rustup && rustup toolchain install stable --profile minimal --target $target)"
fi

mkdir -p "$out_dir"

build_manifest() {
  local manifest="$1"
  shift
  if [ "$quiet" = 1 ]; then
    env "${linker_env[@]+"${linker_env[@]}"}" "${cargo_cmd[@]}" --manifest-path "$repo/$manifest" "$@" >/dev/null
  else
    env "${linker_env[@]+"${linker_env[@]}"}" "${cargo_cmd[@]}" --manifest-path "$repo/$manifest" "$@"
  fi
}

log "== Building bare-metal Linux ARM64 binaries (${target:-native-aarch64})"
# Always pass --target-dir explicitly so callers running from another cwd
# (e.g. a git worktree) never copy a stale binary from $repo/build/cargo.noindex.
build_manifest "workers/on-demand-rust/Cargo.toml" --target-dir "$repo/build/cargo.noindex"
build_manifest "clients/control/Cargo.toml" --target-dir "$repo/build/control-rust"

if [ -n "$target" ]; then
  worker_release="$repo/build/cargo.noindex/$target/release"
  control_release="$repo/build/control-rust/$target/release"
else
  worker_release="$repo/build/cargo.noindex/release"
  control_release="$repo/build/control-rust/release"
fi

for bin in fluxibri-on-demand fluxibri-ax-vision; do
  install -m 0755 "$worker_release/$bin" "$out_dir/$bin"
done
install -m 0755 "$control_release/fluxibri-control" "$out_dir/fluxibri-control"

if [ "$quiet" = 0 ]; then
  ls -lh "$out_dir/fluxibri-on-demand" "$out_dir/fluxibri-ax-vision" "$out_dir/fluxibri-control"
fi
