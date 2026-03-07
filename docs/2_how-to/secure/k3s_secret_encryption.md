---
title: "Enabling K3s Secret Encryption"
summary: Guide to enabling encryption-at-rest for Kubernetes secrets in Fluxibri.
updated: 2026-03-07
---

# Enabling K3s Secret Encryption

This guide details how to enable encryption-at-rest for Kubernetes secrets. This ensures that even if the etcd data store is compromised, sensitive data (API keys, passwords) remains unreadable.

## ⚠️ Critical Warnings

1.  **Backup First:** Always backup your K3s data (`/var/lib/rancher/k3s/server/token` and etcd snapshot) before proceeding.
2.  **Downtime:** Enabling encryption requires a K3s service restart. For single-master clusters, the API will be briefly unavailable.
3.  **Key Management:** If you lose the encryption key, you lose access to all secrets. Store it securely (e.g., Bitwarden, Vault).

## 1. Generate Encryption Key

Generate a 32-byte random key and base64 encode it:

```bash
head -c 32 /dev/urandom | base64
```

## 2. Create Encryption Configuration

Create the file `/etc/rancher/k3s/encryption-config.yaml` on the control plane node (`control-plane`):

```yaml
apiVersion: apiserver.config.k8s.io/v1
kind: EncryptionConfiguration
resources:
  - resources:
      - secrets
    providers:
      - aescbc:
          keys:
            - name: key1
              secret: <BASE64_ENCODED_KEY>
      - identity: {}
```

*   Replace `<BASE64_ENCODED_KEY>` with the key generated in Step 1.
*   The `identity` provider allows reading unencrypted data (useful during migration).

## 3. Enable Encryption in K3s

Edit the K3s systemd service or config file (`/etc/systemd/system/k3s.service` or `/etc/rancher/k3s/config.yaml`).

**Option A: config.yaml (Recommended)**

Add the following line to `/etc/rancher/k3s/config.yaml`:

```yaml
secrets-encryption: true
```

**Option B: Systemd Flag**

Add `--secrets-encryption` to the `ExecStart` command.

## 4. Restart K3s

Restart the K3s service to apply changes:

```bash
sudo systemctl restart k3s
```

Verify the API server is up:

```bash
sudo k3s kubectl get nodes
```

## 5. Re-encrypt Existing Secrets

Enabling encryption only encrypts *new* writes. To encrypt existing secrets, you must rewrite them:

```bash
sudo k3s kubectl get secrets --all-namespaces -o json | sudo k3s kubectl replace -f -
```

## 6. Verification

Create a test secret:

```bash
kubectl create secret generic test-secret --from-literal=key=supersecret
```

Verify it is encrypted in etcd (run on master node):

```bash
sudo k3s etcdctl get /registry/secrets/default/test-secret | hexdump -C
```

You should see the prefix `k8s:enc:aescbc:v1:key1`, indicating encryption.
