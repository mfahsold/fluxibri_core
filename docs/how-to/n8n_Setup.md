---
title: "n8n Setup"
summary: Deploy n8n with Postgres via Docker Compose and harden authentication for Fluxibri workflows
updated: 2025-11-04
---

## Prerequisites

- `docker compose` v2.23+ and Fluxibri repository cloned.
- TLS certificates managed through `scripts/setup_tls.sh` (reverse proxy terminates HTTPS).
- Secrets stored in `.env.local` (tracked in `.gitignore`).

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

## 6. Backups

Create a nightly Postgres dump:

```bash
docker exec postgres-n8n sh -c \
  'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' \
  > backups/n8n_$(date +%F).sql
```

Automate via cron or the Fluxibri automation stack.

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
