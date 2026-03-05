#!/bin/bash
# Generate actual secret files from templates
# Usage: bash generate-secrets-from-templates.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APPS_DIR="$SCRIPT_DIR/../apps"

echo "🔐 Generating secrets from templates..."

# n8n secrets
if [ -f "$APPS_DIR/n8n/n8n-config.yaml.template" ]; then
  echo "  → n8n secrets"
  cp "$APPS_DIR/n8n/n8n-config.yaml.template" "$APPS_DIR/n8n/n8n-config.yaml"
  
  # Generate random secrets
  N8N_PASSWORD=$(openssl rand -base64 32)
  N8N_ENCRYPTION=$(openssl rand -base64 32)
  DB_PASSWORD=$(openssl rand -base64 32)
  AWS_SECRET=$(openssl rand -base64 32)
  
  # Replace placeholders
  sed -i "s|__N8N_BASIC_AUTH_PASSWORD__|$N8N_PASSWORD|g" "$APPS_DIR/n8n/n8n-config.yaml"
  sed -i "s|__N8N_ENCRYPTION_KEY__|$N8N_ENCRYPTION|g" "$APPS_DIR/n8n/n8n-config.yaml"
  sed -i "s|__DB_POSTGRESDB_PASSWORD__|$DB_PASSWORD|g" "$APPS_DIR/n8n/n8n-config.yaml"
  sed -i "s|__N8N_AWS_SECRET_ACCESS_KEY__|$AWS_SECRET|g" "$APPS_DIR/n8n/n8n-config.yaml"
  
  echo "    ✓ Generated n8n-config.yaml"
fi

# SearXNG secret
if [ -f "$APPS_DIR/search/searxng.yaml" ]; then
  echo "  → SearXNG secret"
  SEARXNG_SECRET=$(openssl rand -base64 32)
  sed -i "s|fluxibri-search-secret-key-change-in-production|$SEARXNG_SECRET|g" "$APPS_DIR/search/searxng.yaml"
  echo "    ✓ Updated searxng.yaml secret_key"
fi

echo ""
echo "✅ Secrets generated successfully!"
echo ""
echo "⚠️  IMPORTANT:"
echo "  1. The actual secret files are gitignored (added to .gitignore)"
echo "  2. NEVER commit files containing actual secrets"
echo "  3. Only commit .template.yaml files"
echo ""
echo "Next steps:"
echo "  kubectl apply -f deploy/k3s/apps/n8n/n8n-config.yaml"
echo "  kubectl apply -f deploy/k3s/apps/search/searxng.yaml"
