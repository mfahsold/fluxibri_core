#!/usr/bin/env bash
# Generate self-signed certificates for local TLS testing.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

usage() {
  echo "Usage: $0 [output_dir]" >&2
  echo "Generate self-signed certificates for local TLS testing." >&2
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

flux_require_command openssl

out_dir="${1:-certs}"
flux_ensure_dir "$out_dir"

days="${DAYS:-365}"

flux_log_info "Creating orchestrator certificate"
openssl req -x509 -newkey rsa:4096 -sha256 -nodes -days "$days" \
  -subj "/CN=orchestrator" \
  -keyout "$out_dir/orchestrator.key" \
  -out "$out_dir/orchestrator.crt"

flux_log_info "Creating worker certificate"
openssl req -x509 -newkey rsa:4096 -sha256 -nodes -days "$days" \
  -subj "/CN=worker" \
  -keyout "$out_dir/worker.key" \
  -out "$out_dir/worker.crt"

flux_log_success "Self-signed certificates stored in $out_dir"
