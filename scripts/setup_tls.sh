#!/usr/bin/env bash
# -----------------------------------------------------------------------------
# setup_tls.sh - generate self-signed certificates for local TLS testing
# -----------------------------------------------------------------------------
set -euo pipefail

usage() {
  echo "Usage: $0 [output_dir]" >&2
  echo "Generate self-signed certificates for local TLS testing." >&2
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

if ! command -v openssl >/dev/null 2>&1; then
  echo "openssl is required but not installed" >&2
  exit 1
fi

out_dir="${1:-certs}"
mkdir -p "$out_dir"

log(){ echo "[tls-setup] $*"; }

days="${DAYS:-365}"

log "Creating orchestrator certificate"
openssl req -x509 -newkey rsa:4096 -sha256 -nodes -days "$days" \
  -subj "/CN=orchestrator" \
  -keyout "$out_dir/orchestrator.key" \
  -out "$out_dir/orchestrator.crt"

log "Creating worker certificate"
openssl req -x509 -newkey rsa:4096 -sha256 -nodes -days "$days" \
  -subj "/CN=worker" \
  -keyout "$out_dir/worker.key" \
  -out "$out_dir/worker.crt"

log "Self-signed certificates stored in $out_dir"

