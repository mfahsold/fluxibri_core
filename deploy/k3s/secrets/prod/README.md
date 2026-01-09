---
title: "Prod Secrets (SOPS + age)"
updated: 2026-01-09
---

# Prod Secrets (SOPS + age)

Flow:

- Generate age key (offline/local): `age-keygen -o ~/.config/sops/age/keys.txt`
- Export for SOPS: `export SOPS_AGE_KEY_FILE=~/.config/sops/age/keys.txt`
- Encrypt a secret: `sops -e --input-type yaml --output-type yaml <plain>.yaml > deploy/k3s/secrets/prod/<name>.yaml`
- Apply: `make -C deploy/k3s secrets-apply-prod` (streams `sops -d` into `kubectl apply`)

Notes:

- Keep `SOPS_AGE_KEY_FILE` off-cluster (no upload to nodes/CI). Provide to operators via secure channel.
- `.sops.yaml` contains a placeholder recipient; replace it with your age public key before encrypting.
- CI should only run YAML validation, not decryption.
