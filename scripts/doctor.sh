#!/usr/bin/env bash
# Fluxibri Doctor — lightweight, read-only environment checks
set -Eeuo pipefail
IFS=$'\n\t'

trap 'echo "❌ ${BASH_SOURCE[0]}:${LINENO}: ${BASH_COMMAND}" >&2' ERR

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")"/.. && pwd)"
cd "$repo_root"

# Logging helpers (no dependency on other libs to keep this standalone)
info()  { printf 'ℹ️  %s\n' "$*"; }
warn()  { printf '⚠️  %s\n' "$*" >&2; }
error() { printf '❌ %s\n' "$*" >&2; }

need() {
  local cmd="$1"; shift || true
  command -v "$cmd" >/dev/null 2>&1 || { missing+=("$cmd"); return 1; }
}

missing=()
need git
need go
need docker

# Buildx check
if ! docker buildx version >/dev/null 2>&1; then
  warn "docker buildx not found — multi-arch builds will be unavailable"
fi

# QEMU/binfmt hint (Linux hosts only, ignore Docker Desktop/macOS)
if [[ "${OSTYPE:-}" == linux* && -z "${DOCKER_DESKTOP:-}" ]]; then
  if ! ls /proc/sys/fs/binfmt_misc/qemu-* >/dev/null 2>&1; then
    warn "QEMU/binfmt not registered (needed for emulated multi-arch builds)"
    warn "Register via: docker run --privileged --rm tonistiigi/binfmt --install all"
  fi
fi

need cmake || true
need ffmpeg || true

# Prefer using the Go-native check when available
run_cli_check() {
  if [[ -x ./fluxibri ]]; then
    # Redirect stdin so the check stays non-interactive (no install prompt)
    ./fluxibri check --strict -v </dev/null || return 1
  else
    go run ./cmd/fluxibri check --strict -v </dev/null || return 1
  fi
}

info "Running Fluxibri prerequisite check"
if ! run_cli_check; then
  warn "fluxibri check reported issues (see messages above)"
fi

if ((${#missing[@]})); then
  error "Missing base tools: ${missing[*]}"
  exit 1
fi

info "✅ Doctor: environment looks sane"
