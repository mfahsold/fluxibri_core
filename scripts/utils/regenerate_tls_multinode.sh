#!/usr/bin/env bash
# Regenerate TLS certificates with network IP for multi-node deployment
# Created: 2025-10-19
# Purpose: Add 192.168.2.113 to certificate SANs for network accessibility
set -euo pipefail

COORDINATOR_IP="192.168.2.113"
out_dir="certs"
days=825

echo "🔐 Regenerating TLS certificates with network IP: $COORDINATOR_IP"
echo "📂 Output directory: $out_dir"
echo ""

# Verify CA exists
if [[ ! -f "$out_dir/ca.crt" || ! -f "$out_dir/ca.key" ]]; then
  echo "❌ ERROR: CA certificate not found. Run ./scripts/setup_tls.sh first."
  exit 1
fi

echo "✅ Using existing CA: $out_dir/ca.crt"
echo ""

# Function to generate server certificate with custom SANs
gen_server_cert() {
  local name="$1"
  local cn="$2"
  local san="$3"
  
  echo "📝 Generating $name certificate..."
  echo "   CN: $cn"
  echo "   SAN: $san"
  
  # Generate private key
  openssl genrsa -out "$out_dir/${name}.key" 4096 2>/dev/null
  
  # Create CSR
  openssl req -new -key "$out_dir/${name}.key" \
    -subj "/CN=${cn}" \
    -out "$out_dir/${name}.csr" 2>/dev/null
  
  # Create extension file with SANs
  cat > "$out_dir/${name}.ext" <<EXT
subjectAltName=${san}
extendedKeyUsage=serverAuth
EXT
  
  # Sign certificate
  openssl x509 -req -in "$out_dir/${name}.csr" \
    -CA "$out_dir/ca.crt" \
    -CAkey "$out_dir/ca.key" \
    -CAcreateserial \
    -out "$out_dir/${name}.crt" \
    -days "$days" \
    -sha256 \
    -extfile "$out_dir/${name}.ext" 2>/dev/null
  
  # Cleanup
  rm -f "$out_dir/${name}.csr" "$out_dir/${name}.ext"
  
  echo "✅ $name certificate generated"
  echo ""
}

# Orchestrator certificate (CRITICAL: needs network IP)
# Used for: gRPC server listening on 192.168.2.113:9000
gen_server_cert "orchestrator" "orchestrator.fluxibri.internal" \
  "DNS:localhost,IP:127.0.0.1,DNS:orchestrator,IP:${COORDINATOR_IP}"

# Retriever certificate (needs network IP for remote orchestrator connections)
gen_server_cert "retriever" "retriever.fluxibri.internal" \
  "DNS:localhost,IP:127.0.0.1,DNS:retriever,IP:${COORDINATOR_IP}"

# Embed server certificate (needs network IP for remote context_builder)
gen_server_cert "embed_server" "embed-server.fluxibri.internal" \
  "DNS:localhost,IP:127.0.0.1,DNS:embed_server,IP:${COORDINATOR_IP}"

# Latent reasoner certificate
gen_server_cert "latentreasoner" "latentreasoner.fluxibri.internal" \
  "DNS:localhost,IP:127.0.0.1,DNS:latentreasoner,IP:${COORDINATOR_IP}"

# Worker client certificate (mTLS - needs network IP)
echo "📝 Generating worker client certificate..."
echo "   CN: worker"
echo "   ExtKeyUsage: clientAuth"

openssl genrsa -out "$out_dir/worker.key" 4096 2>/dev/null

openssl req -new -key "$out_dir/worker.key" \
  -subj "/CN=worker" \
  -out "$out_dir/worker.csr" 2>/dev/null

cat > "$out_dir/worker.ext" <<EXT
extendedKeyUsage=clientAuth
subjectAltName=DNS:worker,IP:${COORDINATOR_IP}
EXT

openssl x509 -req -in "$out_dir/worker.csr" \
  -CA "$out_dir/ca.crt" \
  -CAkey "$out_dir/ca.key" \
  -out "$out_dir/worker.crt" \
  -days "$days" \
  -sha256 \
  -extfile "$out_dir/worker.ext" 2>/dev/null

rm -f "$out_dir/worker.csr" "$out_dir/worker.ext"

echo "✅ Worker client certificate generated"
echo ""

# Verify certificates
echo "🔍 Verifying certificates..."
echo ""

echo "=== Orchestrator Certificate SANs ==="
openssl x509 -in "$out_dir/orchestrator.crt" -text -noout | grep -A1 "Subject Alternative Name"
echo ""

echo "=== Worker Certificate SANs ==="
openssl x509 -in "$out_dir/worker.crt" -text -noout | grep -A1 "Subject Alternative Name"
echo ""

echo "=== Certificate Chain Validation ==="
openssl verify -CAfile "$out_dir/ca.crt" "$out_dir/orchestrator.crt" | grep -q "OK" && echo "✅ Orchestrator cert: Valid" || echo "❌ Orchestrator cert: Invalid"
openssl verify -CAfile "$out_dir/ca.crt" "$out_dir/worker.crt" | grep -q "OK" && echo "✅ Worker cert: Valid" || echo "❌ Worker cert: Invalid"
openssl verify -CAfile "$out_dir/ca.crt" "$out_dir/retriever.crt" | grep -q "OK" && echo "✅ Retriever cert: Valid" || echo "❌ Retriever cert: Invalid"
openssl verify -CAfile "$out_dir/ca.crt" "$out_dir/embed_server.crt" | grep -q "OK" && echo "✅ Embed server cert: Valid" || echo "❌ Embed server cert: Invalid"
echo ""

echo "🎉 TLS certificates regenerated successfully!"
echo ""
echo "Network IP $COORDINATOR_IP has been added to all certificate SANs."
echo "These certificates can now be used for multi-node deployment."
echo ""
echo "Next steps:"
echo "  1. Copy ca.crt, worker.crt, worker.key to remote worker nodes"
echo "  2. Start multi-node stack with: source .env.multinode && docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.override.multinode.yml up -d"
