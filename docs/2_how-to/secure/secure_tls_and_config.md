---
title: "Secure the cluster with TLS and seed Open WebUI default config"
summary: "Guides for enabling TLS for external and internal services and automating persistent Open WebUI config"
updated: 2025-11-18
---

# Secure TLS + Open WebUI seeding (Idempotent)

This page describes a recommended, idempotent workflow to:

- Provision TLS for external and internal services (cert-manager for production + a local self-signed CA script for development).
- Seed Open WebUI config and models in a reproducible, idempotent way, so the UI won't need manual changes each time it restarts.

We take a pragmatic approach:
- Use cert-manager + Let's Encrypt for public/external TLS via Ingress.
- Use a self-signed CA for internal mTLS and signing of control plane certs for local dev.
- Provide a Kubernetes Job and a helper script to seed `open-webui` persistent configuration in-place via the `webui.db` SQLite DB.

---

## TL;DR Recommendation

- For production: install `cert-manager` and use `letsencrypt-prod` ClusterIssuer. Configure the Ingress TLS as `fluxibri-wildcard-tls` as the repo already does.
- For local development: run `scripts/ops/generate_local_certs.sh --hosts "openwebui.fluxibri.lan,open-webui.llama-box-system.svc.cluster.local,open-webui"` to generate a CA and server cert, and create K8s Secrets for the cluster.
- Open WebUI overlays now bundle the config seed ConfigMaps and Job via Kustomize, so `scripts/ops/service_config_apply.sh` automatically keeps them in sync. Use `scripts/ops/seed_openwebui_config.sh` only when you need to re-run the Job manually; it still reads the same JSON at `deploy/k3s/bases/openwebui/openwebui-config-seed.json`.

---

## Why this approach?

- Open WebUI stores configuration in `webui.db` (SQLite) on first startup, and ignores many environment changes after that. This is a source of drift and makes automation difficult if we rely on env var changes only.
- To achieve idempotence and repeatability, we seed the DB in an automated manner with a small, auditable JSON file stored in the repository. This file is applied via `kubectl` and a `Job` that merges the seed data into `webui.db`.
- TLS also needs automation: cert-manager for production and a simple, single-script approach for local dev.

---

## Files we added

- `scripts/ops/generate_local_certs.sh` — Idempotent script to create a CA and server certificate(s) and optionally create Kubernetes TLS secrets. Intended for local/dev.
- `deploy/k3s/bases/openwebui/openwebui-config-seed.json` — Seed config JSON that you can edit to set desired defaults (the example enables a `raptor-mini` model and UI flag).
- `deploy/k3s/bases/openwebui/open-webui-config-seed-job.yaml` — A `Job` resource which mounts the `open-webui` PVC and applies the JSON seed into `webui.db`.
- `scripts/ops/openwebui_db_seeder.py` — Python script run inside the Job that merges JSON into `webui.db` safely.
- `scripts/ops/seed_openwebui_config.sh` — Wrapper to create config maps and kick off the Job.

---

## Cert-manager (Production) - Quick Summary

1. Install `cert-manager` into your cluster if not present:

```bash
# Using Helm (recommended)
helm repo add jetstack https://charts.jetstack.io
helm repo update
helm install cert-manager jetstack/cert-manager --namespace cert-manager --create-namespace --version v1.14.0 --set installCRDs=true
```

2. Create a `ClusterIssuer` using your ACME `letsEncrypt` account (staging > production in final step). See repo docs for example issuer manifests.

3. Make sure `ingress` resources set `cert-manager.io/cluster-issuer: "letsencrypt-prod"` and `tls.secretName` to the shared certificate (defaults to `fluxibri-wildcard-tls` in this repo).

4. Wait and verify:

```bash
kubectl get certificate -n llama-box-system
kubectl describe certificate fluxibri-wildcard-tls -n llama-box-system
```

---

## Local development (Self-signed CA) - Quick Steps

1. Generate CA and server certificate and make them available to the cluster (script is idempotent):

```bash
# Example: generate server cert for 'openwebui.fluxibri.lan' and internal DNS entries
scripts/ops/generate_local_certs.sh --hosts "openwebui.fluxibri.lan,open-webui.llama-box-system.svc.cluster.local,open-webui" --name openwebui
```

This will:
- Create `certs/ca.crt` and `certs/ca.key` if missing.
- Create `certs/openwebui.crt` and `certs/openwebui.key`.
- Create a Kubernetes TLS Secret `openwebui-tls` in `llama-box-system` namespace (idempotent).

2. Repeat for other services (or pass multiple host SANs in `--hosts`): `orchestrator`, `retriever`, `embed`, etc.

3. If you prefer to generate a wildcard cert or have a local CA installed on your machine, adapt the host list accordingly.

---

## Seeding Open WebUI Config (Idempotent, DB-backed)

1. Edit the seed JSON in `deploy/k3s/bases/openwebui/openwebui-config-seed.json` to your desired defaults. Example (already present in the repo):

```json
{
  "ui": {
    "enable_raptor_mini_preview": true,
    "enable_signup": false
  },
  "models": [
    {
      "name": "raptor-mini",
      "meta": { "provider": "openai", "provider_model_id": "raptor-mini", "provider_name": "llama-box" },
      "params": { "context_window": 16384 }
    }
  ]
}
```

2. Apply the seed by running the wrapper script (it creates a ConfigMap with the seed and the seeder script, applies the job, and waits):

```bash
scripts/ops/seed_openwebui_config.sh deploy/k3s/bases/openwebui/openwebui-config-seed.json
```

3. The job will merge the `ui` and `models` settings into `webui.db` in an idempotent manner (it updates or inserts as needed). It also supports re-runs; it only applies when there's a change.

---

## Enabling Raptor mini (Preview) for all Clients

1. Add the `raptor-mini` model entry to the `deploy/k3s/bases/openwebui/openwebui-config-seed.json` file under `models` as shown above.
2. Run the seed script:

```bash
scripts/ops/seed_openwebui_config.sh deploy/k3s/bases/openwebui/openwebui-config-seed.json
```

3. Refresh Open WebUI in the browser. If the entry is invalid or cannot be routed (the provider doesn't have the model), the UI will ignore it and the model will not be visible. Use the llama-box API to verify the model is available first:

```bash
curl -s http://llama-box-api.llama-box-system.svc.cluster.local:8080/v1/models | jq '.data[].id'
```

You can additionally verify the UI picked up the seeded model by running the repository helper:

```bash
scripts/ops/verify_openwebui_raptor_mini.sh
```

---

## Notes and Limitations

- `openwebui-config-seed.json` only merges into top-level `config` JSON and also inserts model records in the `model` table. This is intentionally minimal: it won't wipe your history or users.
- Because Open WebUI stores settings in its DB after the first run, environment variables are ignored. Use the seed method or the Admin UI to make changes.
- For production, prefer cert-manager over self-signed certs for public endpoints. For local dev or internal network, the self-signed approach is simpler and idempotent.

---

## Next steps / Follow-up

- Add CI automation to validate `openwebui-config-seed.json` and run the seeding job in PR pipelines (non-destructive smoke test).
- Add a `kubectl` helper script or Helm post-install hook to automatically run the seeder after upgrades.
- Add tests to `tests/api_integration_test.sh` to ensure the `raptor-mini` model appears in the Open WebUI model list.

---

Read the `scripts/ops` README and the existing `Multinode` docs for more information on how the cluster handles TLS and configuration management.

