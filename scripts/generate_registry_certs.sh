#!/bin/bash
set -e

# Configuration
CERT_DIR="certs"
CA_KEY="${CERT_DIR}/ca.key"
CA_CERT="${CERT_DIR}/ca.crt"
REGISTRY_KEY="${CERT_DIR}/registry.key"
REGISTRY_CSR="${CERT_DIR}/registry.csr"
REGISTRY_CERT="${CERT_DIR}/registry.crt"
REGISTRY_EXT="${CERT_DIR}/registry.ext"

# Registry Details
REGISTRY_DOMAIN="registry.fluxibri.lan"
REGISTRY_IP="192.168.1.12"

# Ensure cert directory exists
mkdir -p "${CERT_DIR}"

echo "Generating Registry TLS Certificates..."

# 1. Generate Registry Private Key
if [ ! -f "${REGISTRY_KEY}" ]; then
    echo "Generating registry private key..."
    openssl genrsa -out "${REGISTRY_KEY}" 2048
else
    echo "Registry private key already exists."
fi

# 2. Create Extension File for SANs
echo "Creating extension file..."
cat > "${REGISTRY_EXT}" <<EOF
authorityKeyIdentifier=keyid,issuer
basicConstraints=CA:FALSE
keyUsage = digitalSignature, nonRepudiation, keyEncipherment, dataEncipherment
subjectAltName = @alt_names

[alt_names]
DNS.1 = ${REGISTRY_DOMAIN}
DNS.2 = localhost
IP.1 = ${REGISTRY_IP}
IP.2 = 127.0.0.1
EOF

# 3. Generate CSR
echo "Generating CSR..."
openssl req -new -key "${REGISTRY_KEY}" -out "${REGISTRY_CSR}" \
    -subj "/CN=${REGISTRY_DOMAIN}/O=Fluxibri/C=DE"

# 4. Sign Certificate with CA
if [ -f "${CA_KEY}" ] && [ -f "${CA_CERT}" ]; then
    echo "Signing certificate with CA..."
    openssl x509 -req -in "${REGISTRY_CSR}" \
        -CA "${CA_CERT}" -CAkey "${CA_KEY}" -CAcreateserial \
        -out "${REGISTRY_CERT}" -days 3650 -sha256 \
        -extfile "${REGISTRY_EXT}"
    
    echo "✅ Registry certificate generated: ${REGISTRY_CERT}"
    
    # Verify
    openssl x509 -in "${REGISTRY_CERT}" -text -noout | grep -A 1 "Subject Alternative Name"
else
    echo "❌ CA files not found in ${CERT_DIR}. Please ensure ca.key and ca.crt exist."
    exit 1
fi

# 5. Instructions for K3s
echo ""
echo "Next Steps:"
echo "1. Copy ${REGISTRY_CERT} and ${REGISTRY_KEY} to the registry node."
echo "2. Update the registry deployment to use these secrets."
echo "3. Ensure all nodes trust ${CA_CERT}."
