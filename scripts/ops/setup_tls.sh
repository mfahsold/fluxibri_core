#!/usr/bin/env bash
# Generate self-signed certificates for local TLS testing.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

usage() {
  cat >&2 <<EOF
Usage: $0 [output_dir]

Generates a minimal TLS bundle for local testing under the given directory
(default: certs). Creates a local CA and signs both an orchestrator server
certificate (CN=localhost, SAN=localhost,127.0.0.1) and a worker client
certificate (CN=worker). Suitable for server TLS and optional mTLS.

Environment:
  DAYS=825   Validity of certificates in days (default 825)
EOF
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

flux_require_command openssl

out_dir="${1:-certs}"
flux_ensure_dir "$out_dir"

days="${DAYS:-365}"

# Create local CA if missing
if [[ ! -f "$out_dir/ca.crt" || ! -f "$out_dir/ca.key" ]]; then
  flux_log_info "Creating local development CA"
  openssl genrsa -out "$out_dir/ca.key" 4096
  openssl req -x509 -new -key "$out_dir/ca.key" -sha256 -days "$days" -subj "/CN=fluxibri-local-CA" -out "$out_dir/ca.crt"
fi

# Orchestrator server certificate with SAN
flux_log_info "Creating orchestrator certificate"
openssl genrsa -out "$out_dir/orchestrator.key" 4096
openssl req -new -key "$out_dir/orchestrator.key" -subj "/CN=localhost" -out "$out_dir/orchestrator.csr"
cat > "$out_dir/orchestrator.ext" <<EXT
subjectAltName=DNS:localhost,IP:127.0.0.1
extendedKeyUsage=serverAuth
EXT
openssl x509 -req -in "$out_dir/orchestrator.csr" -CA "$out_dir/ca.crt" -CAkey "$out_dir/ca.key" -CAcreateserial \
  -out "$out_dir/orchestrator.crt" -days "$days" -sha256 -extfile "$out_dir/orchestrator.ext"

# Worker client certificate (mTLS optional)
flux_log_info "Creating worker certificate"
openssl genrsa -out "$out_dir/worker.key" 4096
openssl req -new -key "$out_dir/worker.key" -subj "/CN=worker" -out "$out_dir/worker.csr"
cat > "$out_dir/worker.ext" <<EXT
extendedKeyUsage=clientAuth
EXT
openssl x509 -req -in "$out_dir/worker.csr" -CA "$out_dir/ca.crt" -CAkey "$out_dir/ca.key" \
  -out "$out_dir/worker.crt" -days "$days" -sha256 -extfile "$out_dir/worker.ext"

flux_log_success "TLS bundle stored in $out_dir"
printf "\nNext steps (local dev):\n"
printf "  echo 'GRPC_CERT_FILE=%s/orchestrator.crt' >> .env.local\n" "$out_dir"
printf "  echo 'GRPC_KEY_FILE=%s/orchestrator.key' >> .env.local\n" "$out_dir"
printf "  echo 'GRPC_CA_FILE=%s/ca.crt' >> .env.local  # for clients\n" "$out_dir"
printf "  echo 'TLS_CERT=%s/worker.crt' >> .env.local   # for mTLS\n" "$out_dir"
printf "  echo 'TLS_KEY=%s/worker.key' >> .env.local    # for mTLS\n\n" "$out_dir"
