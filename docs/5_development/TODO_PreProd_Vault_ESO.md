---
title: "Pre-Prod TODO: Vault + External Secrets"
summary: "Hardening checklist before running Vault-backed External Secrets in production."
updated: 2026-01-05
---

## Scope
Local dev/experimentation is running with Vault + ESO. This checklist tracks hardening steps required before production enablement.

## TODO (Pre-Prod)
- Rotate bootstrap material: regenerate Vault root token and unseal keys; store securely (HSM/offline). Do **not** reuse session keys.
- Real secrets: replace placeholder Qdrant TLS/API values in Vault (`secret/fluxibri/qdrant`, `secret/kubeai/qdrant`, `secret/kubeai/rootCA`) with production data.
- Auto-unseal: configure a production unseal mechanism (cloud KMS or HSM) to avoid manual unseal on restart.
- Network policy: restrict access to `vault.vault.svc:8200` to ESO namespace (and operators) only.
- Vault auth role: ensure `token_audiences` is set once Vault >=1.21 supports it; confirm role `fluxibri-external-secrets` aligns with ESO SA name/namespace.
- Backups: enable Vault storage backups and test restore; document recovery steps.
- Monitoring/alerts: add health checks and alerts for ESO sync failures and Vault seal status.
- TLS for Vault: enable TLS for the Vault service and configure `caProvider` accordingly in the ClusterSecretStore.
- Secret paths: standardize on `secret/fluxibri/*` for Fluxibri apps; update ExternalSecrets and policies to match final paths.
- Cleanup dev artifacts: remove dummy secrets and any transient policies after production values are in place.

## Verification (per deploy)
- `kubectl get externalsecret -A` shows `SecretSynced=True` for all expected secrets.
- `kubectl -n fluxibri-data get secret qdrant-api-key qdrant-tls` present with correct timestamps.
- Vault seal status: `vault status` => `Sealed false` in production flow (or auto-unseal enabled).
- NetworkPolicy enforced: only ESO/controller pods can reach Vault 8200.
