---
title: "n8n Frontend Integration Plan"
summary: Phased roadmap to deploy n8n as a frontend for Fluxibri and KubeAI endpoints
updated: 2025-11-04
---

## Vision

n8n will provide a low-code workflow layer in front of the Fluxibri API (`/v1/chat/completions`) and the KubeAI OpenAI-compatible endpoint. Operators and downstream tools trigger requests from n8n, receive structured results, and automate follow-up actions (notifications, storage, reporting). The plan follows n8n’s official self-hosting guidance (see [n8n Hosting Docs](https://docs.n8n.io/hosting/)) with Fluxibri-specific security and observability requirements.

## Phase 1 — Core Deployment

- **Infrastructure**
  - `deploy/compose/docker-compose.yml` now includes the `automation` profile with `postgres-n8n` and `n8n` services.
  - Persistent volumes: `n8n_postgres_data`, `n8n_data`.
  - Configure `.env` entries: `N8N_HOST`, `N8N_PORT`, `N8N_PROTOCOL`, `N8N_BASIC_AUTH_ACTIVE`, `N8N_BASIC_AUTH_USER`, `N8N_BASIC_AUTH_PASSWORD`, `WEBHOOK_URL`.
  - Route n8n through the existing reverse proxy (e.g., Traefik) with TLS certificates covered by `scripts/setup_tls.sh`.
- **Security**
  - Enable Basic Auth initially; evaluate OIDC/SAML once the identity provider is finalized.
  - Restrict inbound Webhook URLs to the internal network until authentication/validation nodes are in place.
- **Observability**
  - Add a Prometheus target:
    - n8n exposes health via `/healthz`. For metrics, evaluate the community `n8n-prometheus` plugin or poll `/rest/executions`.
  - Update `deploy/configs/prometheus.yml` when the metrics endpoint is finalized.
- **Documentation & Runbooks**
  - `docs/how-to/n8n_Setup.md` captures installation and hardening steps. Update AGENTS instructions to mention n8n when relevant.
  - CHANGELOG entry under `[Unreleased]` describing the n8n deployment support.

## Phase 2 — Fluxibri Workflow Library

- **Credentials**
  - Add reusable HTTP Request credentials for Fluxibri (API key or dummy key).
  - Store runtime secrets in n8n’s credential vault (encrypted by default).
- **Workflows**
  - `Fluxibri Ask (Webhook)`:
    1. Webhook trigger receives prompt + model.
    2. Function node validates payload.
    3. HTTP Request node calls Fluxibri API (`POST /v1/chat/completions`).
    4. Set node normalizes response.
    5. Respond to Webhook with Markdown or JSON.
  - `Fluxibri Batch Prompt (Scheduler)`:
    - Cron trigger → iterate CSV/Google Sheet entries → call Fluxibri → append results to Airtable/Notion.
- **Resilience**
  - Wrap HTTP requests with n8n retry logic (backoff, max retries) to respect rate limits.
  - Use `Error Workflow` to alert on failures (Slack, email).
- **Version Control**
  - Export workflows with `n8n export:workflow` into `infra/n8n/workflows/` and document export procedure in the setup guide.

## Phase 3 — KubeAI Frontend

- **Credential Setup**
  - Follow `docs/how-to/n8n_KubeAI_Workflow.md` to expose KubeAI secrets (`N8N_KUBEAI_BASE_URL`, `N8N_KUBEAI_API_KEY`) and create the header-auth credential.
- **Workflows**
  - `KubeAI Prompt Router`:
    1. Manual trigger form collects text plus desired model tier.
    2. Switch node selects the matching KubeAI model.
    3. HTTP Request node performs the API call.
    4. Response is enriched (e.g., extract usage tokens) for downstream dashboards.
  - `KubeAI Eval Loop`:
    - Scheduled or file-triggered evaluation across prompt lists with logging to a database.
- **State Management**
  - For long-running jobs, use queue mode (`EXECUTIONS_MODE=queue`, Redis) and workflow state in Postgres.
  - Implement `Wait` + `Webhook` pairing when asynchronous callbacks are required.

## Phase 4 — Automation, Ops, and Governance

- **CI/CD**
  - Automate workflow exports through a nightly job (GitHub Actions or cron) to keep `infra/n8n/workflows/` current.
  - Validate workflow JSON with `n8n export:workflow --all` in CI to catch schema changes.
- **Backups**
  - Schedule `pg_dump` backups for the n8n Postgres database and publish retention policy in `docs/how-to/n8n_Setup.md`.
- **Observability Enhancements**
  - Extend the Grafana Fluxibri Cluster dashboard with n8n KPIs (executions/hour, failures, queue depth).
  - Publish Prometheus alerts for execution failure spikes.
- **Policy**
  - Define naming conventions, tagging, and access control for workflows.
  - Update AGENTS instructions with guidelines for contributing n8n workflows (review process, testing expectations).

## Risks & Mitigations

- **Authentication Gaps**: Basic Auth is considered temporary; prioritize OIDC integration to align with corporate SSO policies.
- **Webhook Exposure**: Until request signing or OAuth is in place, limit Webhook nodes to trusted networks or require hidden tokens.
- **Rate Limits & Quotas**: Implement per-workflow throttling using `Wait` nodes and n8n rate limit settings to avoid overwhelming Fluxibri/KubeAI.
- **Monitoring Blind Spots**: If Prometheus integration is delayed, run scheduled health checks via Fluxibri CLI and log to Grafana until native metrics are ready.

## References

- n8n Self-Hosting Documentation (Docker, Helm, environment variables): <https://docs.n8n.io/hosting/>
- n8n HTTP Request Node documentation: <https://docs.n8n.io/integrations/builtin/core-nodes/n8n-nodes-base.httpRequest/>
- n8n Workflow Export/Import CLI: <https://docs.n8n.io/hosting/advanced-config/cli-commands/>
