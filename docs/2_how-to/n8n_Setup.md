---
title: "n8n Setup"
summary: Deploy n8n with Postgres via Docker Compose and harden authentication for Fluxibri workflows
updated: 2025-11-18
---

## Topology at a Glance

- **Runtime surfaces**: Docker Compose `automation` profile for edge boxes; K3s deployment driven by `deploy/k3s/n8n-config.yaml` for long-lived clusters.
- **Stateful services**: `postgres-n8n` for workflow metadata + credentials, `redis` (shared) for queue mode and rate-limiting, S3-compatible object store optional for binary data.
- **Network flow**: Users ↔ Traefik → `n8n` (port `5678`) → Postgres/Redis → downstream APIs (KubeAI, Slack, etc.).
- **Secrets**: Auth + encryption keys live in `.env.local` for Compose and in `n8n-secret` for K3s; never re-enter secrets through the UI.

## Prerequisites

- `docker compose` v2.23+ and Fluxibri repository cloned.
- TLS certificates managed through `scripts/setup_tls.sh` (reverse proxy terminates HTTPS).
- Secrets stored in `.env.local` (tracked in `.gitignore`).

## Environment Variable Reference

| Variable                                                                  | Source                                | Purpose                                                                                             |
| ------------------------------------------------------------------------- | ------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `N8N_HOST`, `N8N_PROTOCOL`, `N8N_HOST_PORT`                               | `.env.local`                          | Defines the external URL exposed via Traefik or direct port mapping.                                |
| `N8N_BASIC_AUTH_ACTIVE`, `N8N_BASIC_AUTH_USER`, `N8N_BASIC_AUTH_PASSWORD` | `.env.local` or `n8n-secret`          | Enforces HTTP auth in front of the editor and webhook endpoints.                                    |
| `N8N_ENCRYPTION_KEY`                                                      | `.env.local` or `n8n-secret`          | Encrypts credential payloads at rest; must be 32+ chars.                                            |
| `N8N_DB_PASSWORD` + `N8N_DB_USER`                                         | `.env.local` or `n8n-postgres-secret` | Authenticates n8n against Postgres when bringing up the automation profile.                         |
| `N8N_WEBHOOK_URL`                                                         | `.env.local`                          | Public webhook base used in email/SaaS callbacks (ensure it matches Traefik route).                 |
| `N8N_EXECUTIONS_MODE`                                                     | `.env.local` and ConfigMap            | `regular` for single-host labs, `queue` for HA deployments (see "Queue Mode & Horizontal Scaling"). |
| `QUEUE_BULL_REDIS_*`                                                      | `.env.local` / ConfigMap              | Redis coordinates for queue mode and rate-limit state.                                              |

> ⚙️ The Compose services consume these variables directly (see `deploy/compose/docker-compose.yml`). The same keys are mirrored into the K3s ConfigMap/Secrets so both runtimes stay idempotent.

## Configuration Surfaces

1. **Local development** – append variables to `.env.local`, then rerun `./scripts/quickstart.sh` so docker compose picks up the new values.
2. **Cluster** – edit `deploy/k3s/n8n-config.yaml` (ConfigMap + Secrets) and apply with `kubectl apply -f deploy/k3s/n8n-config.yaml`; this keeps credentials/version info under git.
3. **Credentials/Workflows** – export workflows to `infra/n8n/workflows/*.json` and manage via git like any other IaC artifact.

## 1. Configure Environment

Append the following to `.env.local`:

```ini
# n8n compose profile
N8N_HOST=fluxibri.local
N8N_PROTOCOL=https
N8N_HOST_PORT=5678
N8N_BASIC_AUTH_ACTIVE=true
N8N_BASIC_AUTH_USER=fluxibri-admin
N8N_BASIC_AUTH_PASSWORD="<choose-strong-password>"
N8N_ENCRYPTION_KEY="<32+ character randomly generated string>"
N8N_DB_PASSWORD="<postgres-password>"
N8N_WEBHOOK_URL="https://fluxibri.local/n8n/"
```

Recommended tools:

- `openssl rand -hex 32` for `N8N_ENCRYPTION_KEY`
- `python -c 'import secrets; print(secrets.token_urlsafe(24))'` for passwords

## 2. Start Services

```bash
cd deploy/compose
docker compose --profile automation up -d n8n
```

The profile brings up:

- `postgres-n8n` (Postgres 15-alpine)
- `n8n` (latest stable image)

Check status:

```bash
docker compose --profile automation ps
docker logs n8n -f
```

## 3. Reverse Proxy (optional)

Expose n8n through Traefik or Caddy:

```yaml
# traefik dynamic config snippet
http:
  routers:
    n8n:
      rule: Host(`fluxibri.local`) && PathPrefix(`/n8n`)
      service: n8n
      entryPoints: ["websecure"]
      middlewares: ["strip-n8n-prefix", "auth-basic"]
  services:
    n8n:
      loadBalancer:
        servers:
          - url: http://n8n:5678
  middlewares:
    strip-n8n-prefix:
      stripPrefix:
        prefixes: ["/n8n"]
```

Ensure Basic Auth middleware matches credentials defined for n8n.

### K3s / IaC Deployments

Use the ConfigMap + Secret bundle in `deploy/k3s/n8n-config.yaml` to keep hostname, metrics, and credential overrides idempotent:

```bash
kubectl apply -f deploy/k3s/n8n-config.yaml
kubectl rollout restart deployment/n8n -n kubeai-system
```

Secrets inside the bundle (`n8n-secret`, `n8n-postgres-secret`) are still tracked as templates—rotate values locally before committing.

## 4. Initial Login & Hardening

1. Navigate to `https://fluxibri.local/n8n`.
2. Log in with Basic Auth → n8n credentials.
3. Create an owner account if prompted.
4. Immediately:
   - Enable two-factor auth (Settings → Personal).
   - Restrict new user registration (Settings → Security → disable invite links).
   - Add additional admins via trusted SSO once OIDC/SAML is available.

## 5. Workflow Export & Versioning

Export workflows to Git after significant changes:

```bash
npx -y n8n@latest export:workflow --backup --output=infra/n8n/workflows
git add infra/n8n/workflows/*.json
```

Document each workflow in the repository with purpose, owners, and triggers.

## 6. Queue Mode & Horizontal Scaling

For bursty workloads move from the default in-process execution engine to n8n's BullMQ queue mode:

1. Add to `.env.local` (and the ConfigMap if you deploy on K3s):

  ```ini
  N8N_EXECUTIONS_MODE=queue
  QUEUE_BULL_REDIS_HOST=redis
  QUEUE_BULL_REDIS_PORT=6379
  QUEUE_BULL_REDIS_PASSWORD=${REDIS_PASSWORD:-change-me}
  QUEUE_BULL_REDIS_DB=0
  QUEUE_HEALTH_CHECK_ACTIVE=true
  ```

1. Clone the `n8n` service in `deploy/compose/docker-compose.yml` with `command: worker` (or add a Helm replica on K3s) so a dedicated worker processes queued jobs.
1. Route all webhooks through the main `n8n` pod (still runs the UI + webhook receiver) and allow any number of workers to scale independently.
1. Use Redis' existing high-availability plan (see `docs/2_how-to/guides/Redis_Configuration.md`) so queue depth survives host restarts.

This pattern lets you pin automation UI/editor on the edge box while flooding execution workers onto the GPU/CPU nodes without race-conditions.

## 6. Backups

Create a nightly Postgres dump:

```bash
docker exec postgres-n8n sh -c \
  'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' \
  > backups/n8n_$(date +%F).sql
```

Automate via cron or the Fluxibri automation stack.

For K3s clusters, push dumps to the shared `backups/` PVC and mirror to off-site storage. Treat exported workflows (`infra/n8n/workflows/*.json`) as part of the same retention policy.

## 7. Observability

- If `N8N_METRICS=true`, n8n exposes Prometheus metrics on `/metrics`.
- Add to `deploy/configs/prometheus.yml` once metrics are enabled:

```yaml
- job_name: "n8n"
  static_configs:
    - targets: ["n8n:5678"]
      labels:
        service: "n8n"
        component: "automation"
```

Monitor execution throughput via Grafana and set alerts for failure spikes.

- Enable structured logs by sending `N8N_LOG_OUTPUT=json` and pipe them into Loki if you need long-term retention.
- Expose `/metrics` through the cluster-internal service and hook alerts (e.g., "queue waiting > 20" or "failed executions > 5 in 10m").

## 8. Validation Checklist

- `docker compose --profile automation ps` (Compose) or `kubectl get pods -n kubeai-system -l app=n8n` (K3s) reports all pods healthy.
- `curl -u <basic-auth> https://<host>/n8n/healthz` returns `ok`.
- `kubectl logs deployment/n8n -n kubeai-system | grep "Credential overwrites loaded"` confirms ConfigMap ingestion.
- Queue mode: `redis-cli -a $REDIS_PASSWORD llen bull:jobs:waiting` stays near zero under nominal load.
- Workflow exports exist in `infra/n8n/workflows/` and pass code review before promotion.
