#!/usr/bin/env bash
set -euo pipefail
# Simple idempotent certificate generation and k8s secret creation script.
# Generates a local CA if missing, issues server certificates for a list of hosts,
# writes to ./certs/ and creates k8s TLS secrets in namespace kubeai-system.

WORKDIR="$(cd "$(dirname "$0")/../../" && pwd)"
CERT_DIR="$WORKDIR/certs"
NS=${K8S_NS:-kubeai-system}

usage(){
  cat <<EOF
Usage: $0 --hosts "openwebui.fluxibri.lan,open-webui.kubeai-system.svc.cluster.local,open-webui" [--force]

Options:
  --hosts    comma-separated list of SAN hosts to generate a cert for (required)
  --name     certificate name / secret name prefix (default: openwebui)
  --force    regenerate certs and replace k8s secrets
  --help     show this message
EOF
  exit 1
}

HOSTS=""
NAME="openwebui"
FORCE=0
SKIP_K8S=${SKIP_K8S:-0}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --hosts) HOSTS="$2"; shift 2;;
    --name) NAME="$2"; shift 2;;
    --force) FORCE=1; shift 1;;
    --help) usage; shift 1;;
    *) echo "Unknown arg: $1"; usage; exit 1;;
  esac
done

if [ -z "$HOSTS" ]; then
  usage
fi

mkdir -p "$CERT_DIR"

CA_KEY="$CERT_DIR/ca.key"
CA_CRT="$CERT_DIR/ca.crt"

ensure_ca(){
  if [ -f "$CA_KEY" ] && [ -f "$CA_CRT" ] && [ $FORCE -eq 0 ]; then
    echo "Using existing CA: $CA_CRT"
    return
  fi
  echo "Generating CA..."
  openssl genrsa -out "$CA_KEY" 4096
  openssl req -x509 -new -nodes -key "$CA_KEY" -sha256 -days 3650 \
    -subj "/CN=fluxibri-local-ca" -out "$CA_CRT"
  echo "CA generated: $CA_CRT"
}

generate_cert(){
  local host_list="$1"
  local name="$2"
  local cert_key="$CERT_DIR/${name}.key"
  local cert_csr="$CERT_DIR/${name}.csr"
  local cert_crt="$CERT_DIR/${name}.crt"
  local cert_ext="$CERT_DIR/${name}.ext"

  if [ -f "$cert_key" ] && [ -f "$cert_crt" ] && [ $FORCE -eq 0 ]; then
    echo "Certificate exists for $name -> $cert_crt"
    return
  fi

  echo "Generating key for $name..."
  openssl genrsa -out "$cert_key" 2048

  # Create openssl extension file for SANs
  # Build proper v3 ext file with subjectAltName and v3_req header
  echo "[v3_req]" > "$cert_ext"
  IFS=',' read -ra HA <<< "$host_list"
  # Build the single-line subjectAltName entry in the form: subjectAltName = DNS:host1, DNS:host2
  printf "subjectAltName = " >> "$cert_ext"
  first=1
  for h in "${HA[@]}"; do
    if [ $first -eq 1 ]; then
      printf "DNS:%s" "$h" >> "$cert_ext"
      first=0
    else
      printf ", DNS:%s" "$h" >> "$cert_ext"
    fi
  done
  printf "\n" >> "$cert_ext"
  # create CSR
  echo "Generating CSR for $name (hosts: $host_list)..."
  openssl req -new -key "$cert_key" -subj "/CN=${name}" -out "$cert_csr" -config <(cat <<-EOC
[req]
distinguished_name=req_distinguished_name
prompt=no
[req_distinguished_name]
CN=${name}
EOC
)

  # Sign with CA
  echo "Signing certificate with CA (v3_req ext file)..."
  openssl x509 -req -in "$cert_csr" -CA "$CA_CRT" -CAkey "$CA_KEY" -CAcreateserial \
    -out "$cert_crt" -days 825 -sha256 -extfile "$cert_ext" -extensions v3_req

  echo "Certificate written: $cert_crt"
}

apply_k8s_secret(){
  local name="$1"
  local cert="$2"
  local key="$3"

  if kubectl get secret -n "$NS" "$name" >/dev/null 2>&1 && [ $FORCE -eq 0 ]; then
    echo "K8s secret $name exists (namespace: $NS) - skipping"
  else
    echo "Creating k8s secret $name (namespace: $NS)"
    kubectl create secret tls -n "$NS" "$name" --cert="$cert" --key="$key" --dry-run=client -o yaml | kubectl apply -f -
  fi
}

main(){
  ensure_ca
  IFS=',' read -ra HARR <<< "$HOSTS"
  SAN_LIST=""
  for h in "${HARR[@]}"; do
    SAN_LIST+="${h},"
  done
  SAN_LIST=${SAN_LIST%,}

  generate_cert "$SAN_LIST" "$NAME"
  if [ "$SKIP_K8S" -eq 1 ]; then
    echo "SKIP_K8S=1; not applying k8s secret for $NAME"
  else
    apply_k8s_secret "$NAME-tls" "$CERT_DIR/${NAME}.crt" "$CERT_DIR/${NAME}.key"
  fi
}

main "$@"
