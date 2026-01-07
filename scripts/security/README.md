---
title: "Security Scripts"
summary: "Tools for secrets management, password generation, and security auditing"
updated: 2026-01-08
---

# Security Scripts

**Purpose:** Secure, auditable tools for managing secrets and credentials in Fluxibri.

---

## 🔐 Available Scripts

### 1. generate-secure-password.sh

Generate cryptographically secure passwords using OpenSSL.

**Usage:**
```bash
# Default (32-char base64)
./generate-secure-password.sh

# Custom length (64 chars)
./generate-secure-password.sh --length 64

# Hex format (for API keys)
./generate-secure-password.sh --type hex

# Alphanumeric only
./generate-secure-password.sh --type alnum --length 24
```

**Features:**
- ✅ Uses OpenSSL for cryptographic randomness
- ✅ Multiple formats: base64, hex, alphanumeric
- ✅ Strength validation (warns if < 16 chars)
- ✅ Output to stdout (can be captured in variables)

**Security Best Practices:**
- Never commit generated passwords to git
- Store in secure secrets management (Vault, ESO)
- Use `.env.local` (gitignored) for local development
- Rotate secrets quarterly or after exposure

---

### 2. rotate-secrets.sh

Interactive script to rotate all Fluxibri secrets with cluster integration.

**Usage:**
```bash
# Dry-run (no changes)
./rotate-secrets.sh --dry-run

# Full rotation (interactive confirmation)
./rotate-secrets.sh
```

**Features:**
- ✅ **HF_TOKEN:** Manual instructions (requires Hugging Face UI)
- ✅ **REDIS_PASSWORD:** Automated (updates secret + restarts pod)
- ✅ **N8N_DB_PASSWORD:** Automated (updates PostgreSQL + n8n)
- ✅ **N8N_BASIC_AUTH_PASSWORD:** Automated (updates n8n UI auth)

**Prerequisites:**
- kubectl configured for cluster access
- OpenSSL installed
- Cluster admin permissions

**What It Does:**
1. Checks cluster connectivity
2. Generates secure passwords (32-char base64)
3. Updates Kubernetes secrets
4. Restarts affected deployments
5. Provides rollout status
6. Outputs passwords for secure storage

**Safety Features:**
- Interactive confirmation for each secret
- Dry-run mode for testing
- Rollback-friendly (shows passwords for manual revert)
- Non-destructive (old secrets preserved in Kubernetes history)

---

## 🎯 Common Workflows

### First-Time Secrets Setup

```bash
# 1. Generate all passwords
HF_TOKEN="<manual from huggingface.co>"
REDIS_PASS=$(./generate-secure-password.sh)
N8N_DB_PASS=$(./generate-secure-password.sh)
N8N_AUTH=$(./generate-secure-password.sh)

# 2. Store securely (1Password, pass, Vault)
echo "HF_TOKEN=$HF_TOKEN"
echo "REDIS_PASSWORD=$REDIS_PASS"
echo "N8N_DB_PASSWORD=$N8N_DB_PASS"
echo "N8N_BASIC_AUTH_PASSWORD=$N8N_AUTH"

# 3. Deploy to cluster (via ESO, Vault, or manual secrets)
kubectl create secret generic hf-token --from-literal=token="$HF_TOKEN"
kubectl create secret generic redis-credentials --from-literal=password="$REDIS_PASS"
# etc...
```

### Quarterly Rotation (Scheduled)

```bash
# Run interactive rotation
./rotate-secrets.sh

# Follow prompts, save passwords securely
# Update documentation afterward
```

### Emergency Rotation (After Exposure)

```bash
# 1. Run rotation immediately
./rotate-secrets.sh

# 2. Clean git history (if exposed)
cd /path/to/repo
bfg --delete-files '.env.local.backup*'
git reflog expire --expire=now --all
git gc --prune=now --aggressive
git push --force

# 3. Notify team to re-clone repo
```

---

## 📚 Related Documentation

- **[SECRETS_CLEANUP_ACTION_PLAN.md](../../SECRETS_CLEANUP_ACTION_PLAN.md)** - Comprehensive action plan
- **[Repository_Secrets_Cleanup.md](../../docs/2_how-to/secure/Repository_Secrets_Cleanup.md)** - Cleanup guide
- **[AGENTS_V2.md](../../AGENTS_V2.md)** - Security best practices

---

## 🛡️ Security Best Practices

### DO ✅

- **Use these scripts** for all password generation
- **Store secrets** in Vault, ESO, or 1Password
- **Rotate quarterly** (or after exposure)
- **Use .env.local** for local development (gitignored)
- **Verify cluster access** before rotation
- **Save passwords securely** before applying changes
- **Test services** after rotation (kubectl get pods)

### DON'T ❌

- **Never commit** `.env*` files with real values
- **Never hardcode** secrets in source code
- **Never share** secrets via email or chat
- **Never delay** rotation after exposure
- **Never use** weak passwords (< 16 chars)
- **Never skip** backup before git history cleanup

---

## 🔧 Troubleshooting

### Script Won't Execute

```bash
# Make executable
chmod +x scripts/security/*.sh

# Check syntax
bash -n scripts/security/rotate-secrets.sh
```

### Cluster Connection Failed

```bash
# Verify kubectl access
kubectl cluster-info
kubectl get nodes

# Update kubeconfig (see DX_Quick_Reference.md)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config
```

### Deployment Restart Failed

```bash
# Check deployment status
kubectl get deployments

# View pod logs
kubectl logs -l app=redis
kubectl logs -l app=n8n

# Manual restart if needed
kubectl rollout restart deployment/redis
kubectl rollout status deployment/redis
```

---

## 📝 For AI Agents

These scripts provide:
- **Automation:** Reduce manual steps, prevent copy-paste errors
- **Auditability:** Clear logging, confirmation prompts
- **Best Practices:** Secure generation, proper storage guidance
- **Safety:** Dry-run mode, interactive confirmation, rollback info

Use `./rotate-secrets.sh --dry-run` to test before production execution.

---

**Maintainer:** Fluxibri Core Team  
**Last Updated:** 2026-01-08  
**Status:** ✅ Production-ready
