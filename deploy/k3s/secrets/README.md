---
title: "Secrets Layout (Dev now, Prod with SOPS+age)"
updated: 2026-01-09
---

# Secrets Layout (Dev now, Prod with SOPS+age)

## Dev Flow (now)

- Location: `deploy/k3s/secrets/dev/`
- State: gitignored, plain YAML.
- Apply: `make -C deploy/k3s secrets-apply-dev`
- Templates: copy `example-secret.yaml.sample` → remove `.sample`, fill `stringData`, apply.

## Prod Flow (SOPS+age planned)

- Location: `deploy/k3s/secrets/prod/`
- Encrypt with SOPS+age (see `deploy/k3s/secrets/prod/README.md`).
- Apply: `make -C deploy/k3s secrets-apply-prod` (expects `sops` + `SOPS_AGE_KEY_FILE`).

## Notes

- Dev secrets never go to git; only samples and this README are tracked.
- Prod secrets live encrypted in git; keys stay off-cluster. Replace the placeholder recipient in `.sops.yaml` before encrypting.
