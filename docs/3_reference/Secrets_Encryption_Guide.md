---
title: "Kubernetes Secrets Encryption at Rest Guide"
summary: "Verify and configure etcd encryption for secrets - CIS 1.2.35 compliance"
updated: 2026-01-05
---

# Kubernetes Secrets Encryption at Rest

**CIS Kubernetes Benchmark v1.9 - Control 1.2.35**

## Overview

Kubernetes stores all cluster data (including Secrets) in etcd. By default in older versions, secrets are stored as **base64-encoded plaintext**, which is NOT secure if someone gains access to etcd backups or the etcd database itself.

**K3s v1.34+** enables encryption at rest **by default** via the `--secrets-encryption` flag. However, explicit verification is recommended for compliance and security auditing.

---

## Why Encryption at Rest Matters

### Security Threat Model

**Without encryption:**
1. Attacker gains access to etcd backup file (e.g., from cloud storage misconfiguration)
2. Attacker extracts secret values using `etcdctl` or parsing JSON
3. Attacker now has database passwords, API keys, certificates, tokens

**With encryption:**
1. Attacker gains access to etcd backup
2. Attacker sees **encrypted binary blobs** (AES-CBC encrypted)
3. Without encryption key, secrets are unreadable

**Key point:** Encryption key must be stored separately from etcd backups (e.g., HashiCorp Vault, AWS KMS).

---

## K3s Default Encryption (v1.34+)

K3s automatically enables secrets encryption when started with:

```bash
k3s server --secrets-encryption
```

**Verification:**
```bash
ssh <user>@<CONTROL_PLANE_IP> "sudo systemctl cat k3s | grep secrets-encryption"
```

Expected output:
```
ExecStart=/usr/local/bin/k3s server --secrets-encryption ...
```

---

## Explicit Encryption Configuration (Advanced)

For **explicit control** over encryption providers (e.g., using AWS KMS, Azure Key Vault), create an `EncryptionConfiguration` resource.

### Step 1: Generate Encryption Key

```bash
# Generate 32-byte random key (base64-encoded)
head -c 32 /dev/urandom | base64
```

Example output:
```
3xKj8fH2pL9qR7sT1vW5yZ4aB6cD8eF0gH2iJ4kL6mN8oP0qR2sT4uV6wX8yZ0aB
```

**⚠️ CRITICAL:** Store this key securely (Vault, KMS, encrypted file). **Do NOT** commit to Git.

---

### Step 2: Create EncryptionConfiguration

Create `/etc/rancher/k3s/encryption-config.yaml` on control plane node:

```yaml
---
apiVersion: apiserver.config.k8s.io/v1
kind: EncryptionConfiguration
resources:
  - resources:
      - secrets
    providers:
      # Primary encryption provider (AES-CBC)
      - aescbc:
          keys:
            - name: key1
              secret: 3xKj8fH2pL9qR7sT1vW5yZ4aB6cD8eF0gH2iJ4kL6mN8oP0qR2sT4uV6wX8yZ0aB

      # Fallback: identity provider (plaintext, for migration)
      # Remove after all secrets re-encrypted
      - identity: {}
```

**Key rotation example:**
```yaml
providers:
  - aescbc:
      keys:
        - name: key2  # NEW key (primary)
          secret: <new-32-byte-base64-key>
        - name: key1  # OLD key (fallback for reading)
          secret: <old-32-byte-base64-key>
  - identity: {}
```

---

### Step 3: Configure K3s API Server

Edit `/etc/systemd/system/k3s.service` on control plane:

```bash
sudo vi /etc/systemd/system/k3s.service
```

Add flag:
```
ExecStart=/usr/local/bin/k3s server \
  --kube-apiserver-arg=encryption-provider-config=/etc/rancher/k3s/encryption-config.yaml \
  ...
```

Restart K3s:
```bash
sudo systemctl daemon-reload
sudo systemctl restart k3s
```

---

### Step 4: Re-encrypt Existing Secrets

After enabling encryption, **existing secrets are NOT automatically re-encrypted**. You must trigger re-encryption:

```bash
# Re-encrypt all secrets in all namespaces
kubectl get secrets --all-namespaces -o json | \
  kubectl replace -f -
```

**This operation:**
1. Reads each secret (decrypts with old key or plaintext)
2. Writes back to etcd (encrypts with new key)
3. Takes ~1 minute for 100 secrets

---

## Verification Procedure

Run automated verification:

```bash
bash scripts/ops/verify-secrets-encryption.sh
```

**What it checks:**
1. ✅ Encryption config file exists
2. ✅ K3s has encryption flag
3. ✅ Test secret is encrypted in etcd (not plaintext)
4. ✅ K3s version supports encryption

**Manual verification (advanced):**

```bash
# Create test secret
kubectl create secret generic encryption-test --from-literal=value=plaintext123

# Access etcd directly
ssh <user>@<CONTROL_PLANE_IP>
sudo ETCDCTL_API=3 etcdctl \
  --cacert=/var/lib/rancher/k3s/server/tls/etcd/server-ca.crt \
  --cert=/var/lib/rancher/k3s/server/tls/etcd/server-client.crt \
  --key=/var/lib/rancher/k3s/server/tls/etcd/server-client.key \
  --endpoints=https://127.0.0.1:2379 \
  get /registry/secrets/default/encryption-test --print-value-only

# If output contains "plaintext123" → NOT encrypted ❌
# If output is binary/encrypted → encrypted ✅
```

---

## Key Rotation Procedure

**When to rotate:**
- Annually (preventive)
- After suspected compromise
- Employee offboarding (if they had key access)

**Steps:**

1. Generate new key:
   ```bash
   NEW_KEY=$(head -c 32 /dev/urandom | base64)
   echo "New key: ${NEW_KEY}"
   ```

2. Update encryption config (add new key as primary):
   ```yaml
   providers:
     - aescbc:
         keys:
           - name: key2  # NEW key
             secret: <new-key>
           - name: key1  # OLD key (keep for 7 days)
             secret: <old-key>
   ```

3. Restart K3s API server:
   ```bash
   sudo systemctl restart k3s
   ```

4. Re-encrypt all secrets:
   ```bash
   kubectl get secrets --all-namespaces -o json | kubectl replace -f -
   ```

5. After 7 days (grace period), remove old key from config

6. Store old key in archive (disaster recovery for old backups)

---

## Compliance Checklist

### CIS Kubernetes Benchmark v1.9

- [ ] **1.2.35** Ensure encryption at rest is configured (PASS if script succeeds)
- [ ] Key rotation schedule documented (annual minimum)
- [ ] Encryption keys stored in Vault or KMS (NOT in etcd backup)
- [ ] Backup procedure includes encryption key backup
- [ ] Disaster recovery tested with encrypted secrets

### NSA/CISA Hardening Guide

- [ ] Secrets encrypted using AES-CBC or AES-GCM
- [ ] Encryption keys rotated annually
- [ ] Access to encryption config restricted (chmod 600)
- [ ] etcd backups stored separately from encryption keys

---

## Troubleshooting

### Problem: Secrets not encrypted after configuration

**Symptom:** `verify-secrets-encryption.sh` fails, finds plaintext

**Solution:**
1. Verify encryption config exists: `sudo cat /etc/rancher/k3s/encryption-config.yaml`
2. Check K3s flag: `sudo systemctl cat k3s | grep encryption`
3. Re-encrypt secrets: `kubectl get secrets -A -o json | kubectl replace -f -`
4. Restart K3s: `sudo systemctl restart k3s`

---

### Problem: K3s won't start after adding encryption config

**Symptom:** `sudo systemctl status k3s` shows failed

**Solution:**
1. Check logs: `sudo journalctl -u k3s -n 100`
2. Common issue: Invalid base64 key (must be 32 bytes)
3. Common issue: YAML indentation error in encryption-config.yaml
4. Rollback: Remove encryption flag, restart K3s

---

### Problem: Old secrets not decryptable after key rotation

**Symptom:** Pods fail with "secret not found" errors

**Solution:**
1. Add old key back to encryption config (as fallback)
2. Wait for pods to restart and mount secrets
3. Re-encrypt secrets with new key
4. Remove old key after 7 days

---

## Best Practices

1. **Separate key storage:** Never store encryption key in etcd backup
2. **Key rotation:** Rotate annually, even if no breach suspected
3. **Audit trail:** Log all encryption key access (Vault audit logs)
4. **Disaster recovery:** Test restoring encrypted secrets from backup
5. **Multi-layer security:** Encryption + RBAC + Network Policies

---

## References

- [Kubernetes Encryption at Rest](https://kubernetes.io/docs/tasks/administer-cluster/encrypt-data/)
- [K3s Secrets Encryption](https://docs.k3s.io/security/secrets-encryption)
- [CIS Kubernetes Benchmark v1.9](https://www.cisecurity.org/benchmark/kubernetes)
- [NSA/CISA Kubernetes Hardening Guide](https://media.defense.gov/2022/Aug/29/2003066362/-1/-1/0/CTR_KUBERNETES_HARDENING_GUIDANCE_1.2_20220829.PDF)

---

**Next Steps:**
1. Run verification: `bash scripts/ops/verify-secrets-encryption.sh`
2. Document key rotation schedule in `docs/5_development/MAINTENANCE_SCHEDULE.md`
3. Set calendar reminder for annual key rotation
4. Test disaster recovery with encrypted secrets
