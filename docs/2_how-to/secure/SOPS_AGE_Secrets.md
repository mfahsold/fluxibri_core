---
title: "Secrets with SOPS + age"
summary: Encrypt Kubernetes secrets with SOPS/age, store keys safely, and apply them in Fluxibri without leaking plaintext.
updated: 2026-03-07
---

## Why SOPS + age
- age: small, modern file encryption (X25519), low attack surface.
- SOPS: encrypts only secret values in YAML/JSON/ENV; structure stays diffable. Works with GitOps and kubectl pipelines.
- Widely used in CNCF GitOps (FluxCD/ArgoCD teams) → predictable tooling and CI support.

## One-time setup
```bash
sudo apt install -y age
age-keygen -o ~/.age/key.txt            # keep private, never commit
grep public ~/.age/key.txt              # shows age1... recipient; put into team vault

# Optional: install sops
sudo apt install -y sops || brew install sops
```

Add to your shell (or CI) so SOPS finds the key:
```bash
export SOPS_AGE_KEY_FILE="$HOME/.age/key.txt"
```

## Repo conventions
- Config file: `.sops.yaml` → any `deploy/k3s/secrets/*.enc.yaml` encrypts `data/stringData` fields.
- Plain secrets are ignored by Git (`deploy/k3s/secrets/*.yaml`), except `*.enc.yaml` and `*.sample.yaml`.
- Sample: `deploy/k3s/secrets/minio-root-credentials.sample.yaml` (not encrypted; placeholder only).

## Encrypt a secret (example: MinIO root)
```bash
cp deploy/k3s/secrets/minio-root-credentials.sample.yaml deploy/k3s/secrets/minio-root-credentials.yaml
sops --encrypt --age "$(grep public ~/.age/key.txt | awk '{print $4}')" \
  deploy/k3s/secrets/minio-root-credentials.yaml \
  > deploy/k3s/secrets/minio-root-credentials.enc.yaml
rm deploy/k3s/secrets/minio-root-credentials.yaml  # remove plaintext
```

## Apply decrypted secret to the cluster
```bash
sops -d deploy/k3s/secrets/minio-root-credentials.enc.yaml | kubectl apply -f -
```

## Rotate the key/password
1. Update the plaintext (temporary copy), re-encrypt with the same recipient(s).
2. Apply with `sops -d ... | kubectl apply -f -`.
3. Roll deployments if needed (e.g., `kubectl -n llama-box-system rollout restart deployment/minio`).

## Team access
- Store the **age private key** securely (Bitwarden/1Password/KMS). Only distribute the age **public** key to allow new contributors to encrypt.
- To grant a new recipient, re-encrypt with multiple `--age <pubkey>` flags; SOPS will embed all recipients.

## CI usage (pattern)
```bash
export SOPS_AGE_KEY_FILE=/run/secrets/age/key.txt   # mounted from CI secret store
sops -d deploy/k3s/secrets/minio-root-credentials.enc.yaml | kubectl apply -f -
```

## Troubleshooting
- "no age identities found": set `SOPS_AGE_KEY_FILE` to your private key.
- "no recipients": pass `--age <pubkey>` when encrypting if `.sops.yaml` has an empty list.
- Ensure `.gitignore` excludes plaintext secrets; only `.enc.yaml` files should be committed.
