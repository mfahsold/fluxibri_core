# Secret Management for Fluxibri

## ⚠️ Security Notice

**Hardcoded secrets in manifests are a security risk!**

Following Anti-Addition-Bias and security best practices, we externalize all secrets.

## Current State (2026-03-05)

**Files with hardcoded secrets (MUST be migrated)**:
- `n8n/n8n-config.yaml` - 4 hardcoded passwords/keys
- `search/searxng.yaml` - 1 hardcoded secret_key
- `open-webui/deployment.yaml` - API keys (if any)
- `llama-box/litellm.yaml` - Master key (if any)

## Migration Strategy

### Option 1: External Secret Management (Recommended)

**Using Bitnami Sealed Secrets**:
```bash
# 1. Install sealed-secrets controller
kubectl apply -f https://github.com/bitnami-labs/sealed-secrets/releases/download/v0.24.0/controller.yaml

# 2. Create secret locally
kubectl create secret generic n8n-secrets \
  --from-literal=N8N_BASIC_AUTH_PASSWORD="$(openssl rand -base64 32)" \
  --from-literal=N8N_ENCRYPTION_KEY="$(openssl rand -base64 32)" \
  --from-literal=DB_POSTGRESDB_PASSWORD="$(openssl rand -base64 32)" \
  --dry-run=client -o yaml > n8n-secrets-unsealed.yaml

# 3. Seal it (safe to commit)
kubeseal -f n8n-secrets-unsealed.yaml -w n8n-secrets-sealed.yaml

# 4. Apply sealed secret (can be in git)
kubectl apply -f n8n-secrets-sealed.yaml

# 5. Delete unsealed file (NEVER commit this)
rm n8n-secrets-unsealed.yaml
```

### Option 2: Template Pattern (Simple, gitignored)

**Using `.template.yaml` + gitignore**:
```bash
# 1. Create template (committed to git)
cp n8n-config.yaml n8n-config.yaml.template

# 2. Replace secrets with placeholders
sed 's/Ham2025c0deA1/__N8N_BASIC_AUTH_PASSWORD__/g' -i n8n-config.yaml.template
sed 's/fluxibri-n8n-encryption-key-change-me/__N8N_ENCRYPTION_KEY__/g' -i n8n-config.yaml.template

# 3. Add actual secrets file to .gitignore
echo "deploy/k3s/apps/n8n/n8n-config.yaml" >> .gitignore

# 4. Generate actual secrets from template
cp n8n-config.yaml.template n8n-config.yaml
sed "s/__N8N_BASIC_AUTH_PASSWORD__/$(openssl rand -base64 32)/g" -i n8n-config.yaml
sed "s/__N8N_ENCRYPTION_KEY__/$(openssl rand -base64 32)/g" -i n8n-config.yaml
```

### Option 3: External Secrets Operator (Enterprise)

**For integration with HashiCorp Vault, AWS Secrets Manager, etc.**
See: https://external-secrets.io/

## Template Files Created (2026-03-05)

The following `.template.yaml` files are committed to git:
- `n8n/n8n-config.yaml.template` - n8n secrets template
- `search/searxng.yaml.template` - SearXNG secret template

**To generate actual secrets**:
```bash
cd deploy/k3s/apps/
bash ../scripts/ops/generate-secrets-from-templates.sh
```

## Verification

**Check for hardcoded secrets before committing**:
```bash
# Audit GDPR compliance (includes secret scanning)
bash scripts/ops/audit_gdpr.sh

# Manual grep for common patterns
grep -r "password:" deploy/k3s/apps/ --exclude="*.template.yaml"
grep -r "secret_key:" deploy/k3s/apps/ --exclude="*.template.yaml"
grep -r "CHANGE_THIS" deploy/k3s/apps/ --exclude="*.template.yaml"
```

## Next Steps

1. ✅ Template files created with placeholders
2. ⏳ Generate actual secrets from templates (local only)
3. ⏳ Add actual secret files to `.gitignore`
4. ⏳ Migrate to Sealed Secrets or External Secrets (production hardening)

## Related Documentation

- Security Policy: `SECURITY.md`
- GDPR Audit: `scripts/ops/audit_gdpr.sh`
- Secret Rotation: `docs/2_how-to/ops/Secret_Rotation.md` (to be created)
