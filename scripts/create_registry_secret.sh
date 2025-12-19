#!/bin/bash
set -e

# Directory containing the certificates
CERT_DIR="certs"
NAMESPACE="montage-ai"
SECRET_NAME="registry-tls"

# Check if certs exist
if [[ ! -f "$CERT_DIR/registry.crt" || ! -f "$CERT_DIR/registry.key" ]]; then
    echo "Error: Certificates not found in $CERT_DIR. Please run scripts/generate_registry_certs.sh first."
    exit 1
fi

# Create namespace if it doesn't exist
kubectl create namespace $NAMESPACE --dry-run=client -o yaml | kubectl apply -f -

# Create or update the secret
kubectl create secret tls $SECRET_NAME \
    --cert="$CERT_DIR/registry.crt" \
    --key="$CERT_DIR/registry.key" \
    --namespace=$NAMESPACE \
    --dry-run=client -o yaml | kubectl apply -f -

echo "Secret $SECRET_NAME created/updated in namespace $NAMESPACE."
