#!/usr/bin/env bash
# Generate self-signed certificates for local TLS testing.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

usage() {
  cat >&2 <<EOF
Usage: $0 [options] [output_dir]

Generates a minimal TLS bundle for local testing under the given directory
(default: certs). Creates a local CA and signs both an orchestrator server
certificate (CN=localhost, SAN=localhost,127.0.0.1) and a worker client
certificate (CN=worker). Suitable for server TLS and optional mTLS.

Environment:
  DAYS=825   Validity of certificates in days (default 825)

Options:
  --hosts <list>    Comma-separated hostnames/IPs to add as SAN entries on the
                    orchestrator certificate (e.g. "orchestrator.local,192.168.2.10")
EOF
}

flux_require_command openssl

# Parse arguments
extra_hosts=""
out_dir="certs"

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --hosts)
      if [[ $# -lt 2 ]]; then
        flux_fatal "missing value for --hosts"
      fi
      extra_hosts="$2"
      shift 2
      ;;
    --)
      shift
      break
      ;;
    -*)
      flux_fatal "unknown option: $1"
      ;;
    *)
      out_dir="$1"
      shift
      ;;
  esac
done

# Allow trailing positional argument for output directory after --
if [[ $# -gt 0 ]]; then
  out_dir="${1:-$out_dir}"
fi

flux_ensure_dir "$out_dir"

days="${DAYS:-365}"

# Create local CA if missing
if [[ ! -f "$out_dir/ca.crt" || ! -f "$out_dir/ca.key" ]]; then
  flux_log_info "Creating local development CA"
  openssl genrsa -out "$out_dir/ca.key" 4096
  openssl req -x509 -new -key "$out_dir/ca.key" -sha256 -days "$days" -subj "/CN=fluxibri-local-CA" -out "$out_dir/ca.crt"
fi

gen_server_cert() {
  local name="$1"
  local cn="$2"
  local san="$3"
  flux_log_info "Creating ${name} certificate"
  openssl genrsa -out "$out_dir/${name}.key" 4096
  openssl req -new -key "$out_dir/${name}.key" -subj "/CN=${cn}" -out "$out_dir/${name}.csr"
  cat > "$out_dir/${name}.ext" <<EXT
subjectAltName=${san}
extendedKeyUsage=serverAuth
EXT
  openssl x509 -req -in "$out_dir/${name}.csr" -CA "$out_dir/ca.crt" -CAkey "$out_dir/ca.key" -CAcreateserial \
    -out "$out_dir/${name}.crt" -days "$days" -sha256 -extfile "$out_dir/${name}.ext"
  rm -f "$out_dir/${name}.csr" "$out_dir/${name}.ext"
}

# Orchestrator server certificate with SAN that covers container DNS names
build_orchestrator_san() {
  local san="DNS:localhost,IP:127.0.0.1,DNS:orchestrator"
  if [[ -n "$extra_hosts" ]]; then
    IFS=',' read -ra host_array <<< "$extra_hosts"
    for raw_host in "${host_array[@]}"; do
      local host
      host="$(printf '%s' "$raw_host" | tr -d '[:space:]')"
      if [[ -z "$host" ]]; then
        continue
      fi
      if [[ "$host" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ || "$host" == *:* ]]; then
        san+=",IP:${host}"
      else
        san+=",DNS:${host}"
      fi
    done
  fi
  printf '%s' "$san"
}

gen_server_cert "orchestrator" "orchestrator.fluxibri.internal" "$(build_orchestrator_san)"

# Retriever gRPC server certificate (reachable as retriever within compose)
gen_server_cert "retriever" "retriever.fluxibri.internal" "DNS:localhost,IP:127.0.0.1,DNS:retriever"

# Embedding gRPC server certificate
gen_server_cert "embed_server" "embed-server.fluxibri.internal" "DNS:localhost,IP:127.0.0.1,DNS:embed_server"

# Latent reasoner gRPC server certificate
gen_server_cert "latentreasoner" "latentreasoner.fluxibri.internal" "DNS:localhost,IP:127.0.0.1,DNS:latentreasoner"

# Worker client certificate (mTLS optional)
flux_log_info "Creating worker certificate"
openssl genrsa -out "$out_dir/worker.key" 4096
openssl req -new -key "$out_dir/worker.key" -subj "/CN=worker" -out "$out_dir/worker.csr"
cat > "$out_dir/worker.ext" <<EXT
extendedKeyUsage=clientAuth
subjectAltName=DNS:worker
EXT
openssl x509 -req -in "$out_dir/worker.csr" -CA "$out_dir/ca.crt" -CAkey "$out_dir/ca.key" \
  -out "$out_dir/worker.crt" -days "$days" -sha256 -extfile "$out_dir/worker.ext"
rm -f "$out_dir/worker.csr" "$out_dir/worker.ext"

flux_log_success "TLS bundle stored in $out_dir"
printf "\nNext steps (local dev):\n"
printf "  echo 'GRPC_CERT_FILE=%s/orchestrator.crt' >> .env.local\n" "$out_dir"
printf "  echo 'GRPC_KEY_FILE=%s/orchestrator.key' >> .env.local\n" "$out_dir"
printf "  echo 'GRPC_CA_FILE=%s/ca.crt' >> .env.local  # for clients\n" "$out_dir"
printf "  echo 'TLS_CERT=%s/worker.crt' >> .env.local   # for mTLS\n" "$out_dir"
printf "  echo 'TLS_KEY=%s/worker.key' >> .env.local    # for mTLS\n\n" "$out_dir"
printf "  # Optional: enable TLS for retriever/embedding/latent reasoner servers\n"
printf "  echo 'EMBED_CA_FILE=%s/ca.crt' >> .env.local\n" "$out_dir"
printf "  echo 'EMBED_TLS_CERT=%s/worker.crt' >> .env.local\n" "$out_dir"
printf "  echo 'EMBED_TLS_KEY=%s/worker.key' >> .env.local\n" "$out_dir"
