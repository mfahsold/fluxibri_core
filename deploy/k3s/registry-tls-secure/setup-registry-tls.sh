#!/usr/bin/env bash
#
# Generate a registry TLS bundle from deploy/k3s/config-global.yaml.
#
# This script no longer rewrites K3s registries.yaml or injects NAT rules.
# The canonical runtime registry path is:
#   scripts/ops/push-registry-config.sh
#
# Use this helper only when you intentionally want a CA + server certificate
# bundle for the registry pod / external Docker clients.
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
CONFIG_GLOBAL_LIB="${REPO_ROOT}/scripts/ops/lib/config_global.sh"
NODE_SSH_LIB="${REPO_ROOT}/scripts/ops/lib/node_ssh.sh"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

OUTPUT_DIR="${OUTPUT_DIR:-/tmp/registry-tls-new}"
REGISTRY_PORT="${REGISTRY_PORT:-5000}"
REGISTRY_DOMAIN="${REGISTRY_DOMAIN:-registry.fluxibri.lan}"
CERT_VALIDITY_DAYS="${CERT_VALIDITY_DAYS:-365}"
INSTALL_DOCKER_CA_LOCAL=false

REGISTRY_NAMESPACE="registry"
REGISTRY_CLUSTER_IP="${REGISTRY_CLUSTER_IP:-}"
REGISTRY_EXTERNAL_IP="${REGISTRY_EXTERNAL_IP:-}"
REGISTRY_EXTERNAL_PORT="${REGISTRY_EXTERNAL_PORT:-}"
CONTROL_PLANE_HOST="${CONTROL_PLANE_HOST:-}"
K3S_CLUSTER_DOMAIN="${K3S_CLUSTER_DOMAIN:-cluster.local}"

log_info() {
  echo -e "${CYAN}[INFO]${NC} $*"
}

log_success() {
  echo -e "${GREEN}[OK]${NC} $*"
}

log_warn() {
  echo -e "${YELLOW}[WARN]${NC} $*"
}

log_error() {
  echo -e "${RED}[ERROR]${NC} $*" >&2
  exit 1
}

load_config() {
  [[ -f "$CONFIG_GLOBAL_LIB" ]] || log_error "Missing helper: $CONFIG_GLOBAL_LIB"
  [[ -f "$NODE_SSH_LIB" ]] || log_error "Missing helper: $NODE_SSH_LIB"

  # shellcheck source=/dev/null
  source "$CONFIG_GLOBAL_LIB"
  # shellcheck source=/dev/null
  source "$NODE_SSH_LIB"

  eval "$(config_global_export 2>/dev/null || true)"

  if [[ -z "$REGISTRY_CLUSTER_IP" ]]; then
    REGISTRY_CLUSTER_IP="$(kubectl get svc registry -n "${REGISTRY_NAMESPACE}" -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  fi

  if [[ -z "$REGISTRY_EXTERNAL_IP" ]]; then
    REGISTRY_EXTERNAL_IP="${CONTROL_PLANE_IP:-${CONTROL_PLANE_HOST:-}}"
  fi

  if [[ -z "$REGISTRY_EXTERNAL_PORT" ]]; then
    REGISTRY_EXTERNAL_PORT="${REGISTRY_NODEPORT:-30500}"
  fi
}

collect_san_ips() {
  local ip
  declare -A seen=()

  for ip in "127.0.0.1" "$REGISTRY_CLUSTER_IP" "$REGISTRY_EXTERNAL_IP"; do
    [[ -n "$ip" ]] || continue
    if [[ -z "${seen[$ip]:-}" ]]; then
      printf '%s\n' "$ip"
      seen[$ip]=1
    fi
  done

  while IFS= read -r ip; do
    [[ -n "$ip" ]] || continue
    if [[ -z "${seen[$ip]:-}" ]]; then
      printf '%s\n' "$ip"
      seen[$ip]=1
    fi
  done < <(
    while IFS= read -r node_name; do
      node_ssh_ip "$node_name"
    done < <(node_ssh_all_names 2>/dev/null || true)
  )
}

write_openssl_configs() {
  local san_dns_file="$1"
  local san_ip_file="$2"

  cat > "${OUTPUT_DIR}/ca.conf" <<EOF
[req]
default_bits       = 4096
distinguished_name = req_distinguished_name
x509_extensions    = v3_ca

[req_distinguished_name]
countryName            = DE
stateOrProvinceName    = Bavaria
localityName           = Local
organizationName       = Fluxibri
organizationalUnitName = Infrastructure
commonName             = Fluxibri Registry CA

[v3_ca]
basicConstraints = critical,CA:TRUE
keyUsage = critical,keyCertSign,cRLSign
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always,issuer:always
EOF

  {
    echo "[req]"
    echo "default_bits       = 2048"
    echo "distinguished_name = req_distinguished_name"
    echo "req_extensions     = v3_req"
    echo
    echo "[req_distinguished_name]"
    echo "countryName            = DE"
    echo "stateOrProvinceName    = Bavaria"
    echo "localityName           = Local"
    echo "organizationName       = Fluxibri"
    echo "organizationalUnitName = Infrastructure"
    echo "commonName             = ${REGISTRY_DOMAIN}"
    echo
    echo "[v3_req]"
    echo "subjectAltName = @alt_names"
    echo "basicConstraints = CA:FALSE"
    echo "keyUsage = critical,digitalSignature,keyEncipherment"
    echo "extendedKeyUsage = serverAuth,clientAuth"
    echo
    echo "[v3_server]"
    echo "subjectAltName = @alt_names"
    echo "basicConstraints = CA:FALSE"
    echo "keyUsage = critical,digitalSignature,keyEncipherment"
    echo "extendedKeyUsage = serverAuth,clientAuth"
    echo "subjectKeyIdentifier = hash"
    echo "authorityKeyIdentifier = keyid,issuer"
    echo
    echo "[alt_names]"
    awk '{printf "DNS.%d = %s\n", NR, $0}' "$san_dns_file"
    awk '{printf "IP.%d = %s\n", NR, $0}' "$san_ip_file"
  } > "${OUTPUT_DIR}/cert.conf"
}

generate_bundle() {
  local san_dns_file="${OUTPUT_DIR}/san-dns.txt"
  local san_ip_file="${OUTPUT_DIR}/san-ip.txt"

  mkdir -p "$OUTPUT_DIR"

  cat > "$san_dns_file" <<EOF
${REGISTRY_DOMAIN}
registry
registry.${REGISTRY_NAMESPACE}
registry.${REGISTRY_NAMESPACE}.svc
registry.${REGISTRY_NAMESPACE}.svc.${K3S_CLUSTER_DOMAIN}
EOF

  collect_san_ips > "$san_ip_file"
  write_openssl_configs "$san_dns_file" "$san_ip_file"

  openssl genrsa -out "${OUTPUT_DIR}/ca.key" 4096 2>/dev/null
  openssl req -x509 -new -nodes -key "${OUTPUT_DIR}/ca.key" -sha256 -days "${CERT_VALIDITY_DAYS}" \
    -out "${OUTPUT_DIR}/ca.crt" -config "${OUTPUT_DIR}/ca.conf" \
    -subj "/CN=Fluxibri Registry CA/O=Fluxibri/C=DE" 2>/dev/null

  openssl genrsa -out "${OUTPUT_DIR}/registry.key" 2048 2>/dev/null
  openssl req -new -key "${OUTPUT_DIR}/registry.key" -out "${OUTPUT_DIR}/registry.csr" \
    -config "${OUTPUT_DIR}/cert.conf" \
    -subj "/CN=${REGISTRY_DOMAIN}/O=Fluxibri/C=DE" 2>/dev/null
  openssl x509 -req -in "${OUTPUT_DIR}/registry.csr" -CA "${OUTPUT_DIR}/ca.crt" -CAkey "${OUTPUT_DIR}/ca.key" \
    -CAcreateserial -out "${OUTPUT_DIR}/registry.crt" -days "${CERT_VALIDITY_DAYS}" -sha256 \
    -extensions v3_server -extfile "${OUTPUT_DIR}/cert.conf" 2>/dev/null

  chmod 0600 "${OUTPUT_DIR}/ca.key" "${OUTPUT_DIR}/registry.key"
  chmod 0644 "${OUTPUT_DIR}/ca.crt" "${OUTPUT_DIR}/registry.crt"

  openssl x509 -in "${OUTPUT_DIR}/registry.crt" -noout -subject -issuer >/dev/null
}

install_docker_ca_local() {
  local target_dir="/etc/docker/certs.d/${REGISTRY_DOMAIN}:${REGISTRY_PORT}"

  command -v sudo >/dev/null 2>&1 || log_error "sudo required for --install-docker-ca-local"
  sudo mkdir -p "$target_dir"
  sudo install -m 0644 "${OUTPUT_DIR}/ca.crt" "${target_dir}/ca.crt"
  log_success "Installed CA for local Docker client at ${target_dir}/ca.crt"
}

usage() {
  cat <<EOF
Usage: $0 [--output-dir DIR] [--registry-domain HOST] [--install-docker-ca-local]

Generates a CA + server certificate bundle for the Fluxibri registry from
deploy/k3s/config-global.yaml.

Options:
  --output-dir DIR             Bundle output directory (default: ${OUTPUT_DIR})
  --registry-domain HOST       Registry DNS name (default: ${REGISTRY_DOMAIN})
  --install-docker-ca-local    Install generated CA into local Docker certs.d
  --help                       Show this help

Notes:
  - Canonical node runtime registry config remains:
      bash scripts/ops/push-registry-config.sh
  - If you intentionally migrate the registry pod to TLS, generate the bundle
    here first, then use:
      bash deploy/k3s/registry-tls-secure/enable-registry-tls.sh
EOF
}

main() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --output-dir)
        OUTPUT_DIR="$2"
        shift 2
        ;;
      --registry-domain)
        REGISTRY_DOMAIN="$2"
        shift 2
        ;;
      --install-docker-ca-local)
        INSTALL_DOCKER_CA_LOCAL=true
        shift
        ;;
      --help|-h)
        usage
        exit 0
        ;;
      *)
        log_error "Unknown option: $1"
        ;;
    esac
  done

  load_config

  [[ -n "$REGISTRY_CLUSTER_IP" ]] || log_warn "Registry ClusterIP could not be detected; SAN list will rely on node IPs and localhost"

  log_info "Generating registry TLS bundle"
  log_info "  Domain:     ${REGISTRY_DOMAIN}"
  log_info "  Output dir: ${OUTPUT_DIR}"
  log_info "  Namespace:  ${REGISTRY_NAMESPACE}"
  generate_bundle

  if [[ "$INSTALL_DOCKER_CA_LOCAL" == true ]]; then
    install_docker_ca_local
  fi

  log_success "Bundle ready"
  echo
  echo "Files:"
  echo "  ${OUTPUT_DIR}/ca.crt"
  echo "  ${OUTPUT_DIR}/ca.key"
  echo "  ${OUTPUT_DIR}/registry.crt"
  echo "  ${OUTPUT_DIR}/registry.key"
  echo
  echo "Next steps:"
  echo "  1. Keep node runtime registry access aligned with:"
  echo "     bash scripts/ops/push-registry-config.sh --check"
  echo "  2. If you intentionally enable TLS on the registry pod:"
  echo "     bash deploy/k3s/registry-tls-secure/enable-registry-tls.sh"
}

main "$@"
