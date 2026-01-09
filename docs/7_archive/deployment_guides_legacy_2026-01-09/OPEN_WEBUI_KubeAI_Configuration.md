---
title: "Open WebUI Configuration Guide (KubeAI Gateway)"
summary: Configure Open WebUI to point at the Fluxibri KubeAI OpenAI-compatible endpoint.
updated: 2025-11-17
---

This guide explains how to configure and access the Open WebUI frontend when it is
deployed as part of the `kubeai` stack in Fluxibri. The gateway powering Open
WebUI is the **KubeAI OpenAI-compatible endpoint**
(`https://kubeai.<domain>/openai/v1`). Legacy llm-d references remain in the
archives only for historical context.

## 1. Accessing the Frontend

The Open WebUI service is exposed via a `NodePort` in Kubernetes. This provides
a stable port that you can use to access the UI from outside the cluster.

- **URL**: `http://<your-node-ip>:<NodePort>`
- **Current NodePort**: `30080`

To access the UI, navigate to `http://<your-k3s-node-ip>:30080` in your browser.

## 2. Configuration Strategy

Configuration for Open WebUI is managed via environment variables defined in the
Helm chart. These settings are applied during the `helm upgrade` process.

### 2.1 Model Catalog & Power Modes

The `/v1/models` endpoint that Open WebUI queries is now populated directly from
the KubeAI `Model` Custom Resources. Each entry exposes a `metadata` block that
includes the fields below:

- `metadata.power_mode`: `active` models stay hot, while `on-request` models
    scale from zero.
- `metadata.idle_timeout_seconds`: grace period before the orchestrator triggers
    a scale-down.
- `metadata.ready_replicas` / `metadata.total_replicas`: live readiness data
    pulled straight from the cluster.

If the API server cannot reach Kubernetes directly, set the catalog environment
variables (documented in `.env.example`):

```bash
MODEL_CATALOG_KUBECONFIG=/path/to/kubeconfig
MODEL_CATALOG_NAMESPACES=kubeai-system
MODEL_CATALOG_CACHE_TTL=30s
```

These settings keep Open WebUI dropdowns aligned with KubeAI without hand-editing
YAML manifests.

### Key Configuration Settings

Here are the primary settings we configure along with their rationale. Keep each
line under 80 characters by using continuation bullets where needed.

- `WEBUI_NAME`: `Fluxibri KubeAI`
  - Makes the UI clearly tied to the production gateway.
- `OPENAI_API_BASE_URL`: `https://kubeai.fluxibri.lan/openai/v1`
  - Guarantees every request flows through the KubeAI ingress.
- `OPENAI_API_KEY`: *(optional)*
  - Only required when the gateway enforces `KUBEAI_API_KEY` auth.
- `DEFAULT_MODELS`: `llmd-micro,llmd-small,llmd-big,llmd-coding`
  - Pre-populates the dropdown with the standard tiers/tags.
- `DEFAULT_LOCALE`: `de`
  - Provides a German-first experience for our users.
- `WEB_SEARCH_ENABLED`: `true`
  - Allows agents to pull fresh context via the web search integration.
- `SEARCH_ENGINE`: `searxng`
  - Routes lookups through the in-cluster SearxNG instance.
- `SEARCH_MAX_RESULTS`: `5`
  - Keeps retrieved snippets manageable for the context window.
- `PROMPT_SUGGESTIONS_ENABLED`: `true`
  - Surfaces curated prompt starters on the landing page.
- `PROMPT_SUGGESTIONS`: JSON array (see Helm values)
  - Supplies localized prompt suggestions tailored to expected use cases.

### The `PersistentConfig` Challenge (Avoiding "Hardcoded" Values)

A critical aspect of Open WebUI is its **persistent configuration** mechanism.

- **How it works**: On the very first launch, Open WebUI reads all `OPENAI_*`,
  `WEBUI_*`, and similar environment variables and saves them inside
  `webui.db`, which lives on a Persistent Volume Claim (PVC).
- **The problem**: On subsequent launches it **ignores** most environment
  variables and keeps using the values stored in the database. Changes to Helm
  values or `.env` files appear to be "hardcoded" unless the PVC is reset.

### How to Properly Update Configuration

If you need to change a setting after the first launch, you have two options:

1. **Use the Admin Panel (Recommended)**
     Log in with an admin account, open **Settings → General**, and edit the
     values directly inside the UI. Most configuration drifts can be corrected in
     seconds without touching Helm values.

1. **Reset the Persistent Volume (Advanced)**
     This destructive option wipes **all** settings, users, and chat histories.
     Use it only when automation updates fail or when you need a fully clean
     redeploy. Apply the steps below in order:

     - `kubectl scale statefulset -n kubeai-system open-webui --replicas=0`
         – releases the lock on the PVC.
     - `kubectl delete pvc -n kubeai-system open-webui`
         – removes the stale database/config.
     - `helm upgrade kubeai kubeai/kubeai -n kubeai-system --reuse-values -f \
         /tmp/open-webui-values.yaml` – recreates the PVC with the desired
         settings.

Understanding this lifecycle prevents surprises when values appear "stuck".
After the first startup the PVC database, not the environment, becomes the
source of truth for most Open WebUI settings.

## 3. SearXNG Web Search (Default-On)

Open WebUI ships with a native web-search integration. In Fluxibri we default
to SearXNG so every chat can reach out to the privacy-preserving metasearch
stack that already lives in the cluster.

### 3.1 Hardening SearXNG before exposing it to users

Upstream SearXNG guidance recommends running the app behind a reverse proxy,
terminating TLS there, and enabling the built-in rate limiter and image proxy to
shield your outbound engines from abuse.\* Our production deployment follows
these patterns:

- **Ingress + TLS**: Publish `https://searxng.<domain>` through Traefik.
  Terminate TLS at the ingress and forward to the service on port `8080`.
- **Limiter & image proxy**: Set `server.limiter: true` and
  `server.image_proxy: true` in `settings.yml` (or via matching env vars) so
  each user request stays within provider quotas.
- **Valkey/Redis cache**: Point `valkey.url` (a.k.a. `SEARXNG_VALKEY_URL`) at
  the shared Redis/Valkey instance for result caching and throttling state.
- **Secret rotation**: Keep `server.secret_key` (mapped from `SEARXNG_SECRET`)
  out of git. Rotate it whenever the public endpoint changes.
- **Health checks**: Expose `GET /search?q=test&format=json` through Traefik's
  middleware so `make check-prereqs` and `tests/api_integration_test.sh` keep an
  eye on latency and quota failures.

\* Reference: [SearXNG admin / architecture docs](https://docs.searxng.org/admin/architecture.html)

### 3.2 Wiring Open WebUI to SearXNG

With the service hardened you can flip the Open WebUI flags (these map directly
onto the Helm snippet in `deploy/k3s/kubeai-values-open-webui-enhanced.yaml`):

| Variable | Recommended Value | Purpose |
| --- | --- | --- |
| `ENABLE_RAG_WEB_SEARCH` | `true` | Turns on the search toggle globally |
| `RAG_WEB_SEARCH_ENGINE` | `searxng` | Selects the SearXNG connector |
| `SEARXNG_QUERY_URL` | `https://searxng.<domain>/search?q=<query>` | Public JSON endpoint used by Open WebUI |
| `RAG_WEB_SEARCH_RESULT_COUNT` | `3`–`5` | Limits snippets to preserve context window |
| `RAG_WEB_SEARCH_CONCURRENT_REQUESTS` | `10` | Keeps fan-out high enough for mixed categories |
| `SEARCH_MAX_RESULTS` | `5` | Mirrors the WebUI knob so UX stays predictable |

Set the variables either in `.env.local` or in the Helm `commonEnvVars` block,
then redeploy Open WebUI. Because of the PersistentConfig behavior, verify (and
if needed override) the same values inside **Settings → Integrations → Web
Search** on the first boot.

### 3.3 Validation checklist

1. `curl -sf "https://searxng.<domain>/search?q=test&format=json" | jq '.results
   | length'` should return a non-zero count.
2. `./tests/api_integration_test.sh` should report "SearxNG JSON Format" and
   "Open WebUI SearxNG Configured" as PASS.
3. In Open WebUI, open a chat → toggle **Web Search** → run a query. The
   transcript should now show "SearxNG" among the citation sources.

## 4. Exposing a Single User-Facing Model (Others On-Request)

Open WebUI draws its model list from `/v1/models`. Each entry includes live
metadata from the KubeAI `Model` Custom Resource, and the UI renders the green
status dot whenever `ready_replicas > 0`. Use this backchannel to make exactly
one model "always-on" while keeping the heavier tiers on-demand.

### 4.1 Tag models in KubeAI

For the model you want permanently exposed (e.g. `qwen2-5-3b-instruct`):

```yaml
apiVersion: kubeai.org/v1alpha1
kind: Model
metadata:
  name: qwen2-5-3b-instruct
  annotations:
    fluxibri.power_mode: active
    fluxibri.visibility: user-facing
spec:
  autoscaling:
    minReplicas: 1   # keep at least one pod warm
    maxReplicas: 2
  idleTimeoutSeconds: 0  # never scale to zero
```

For every other tier (coding, big-context, OCR, etc.) use
`fluxibri.power_mode: on-request`, set `minReplicas: 0`, and give them a
realistic `idleTimeoutSeconds` (e.g. 600). The orchestrator will spin them up
when invoked, and Open WebUI will show a grey/empty dot until the pods report
ready.

### 4.2 Pin Open WebUI defaults to the single model

Keep the dropdown tidy by limiting the defaults:

- `DEFAULT_MODEL`, `DEFAULT_MODELS`, and `TASK_MODEL` → the always-on model ID.
- `MODELS_CACHE_TTL` → `300` so the UI refreshes `/v1/models` every five
  minutes (matching the Model catalog cache in the API server).
- Optional: set `OPENAI_DEFAULT_MODEL_TAGS=llmd-micro` so requests that omit a
  model name automatically hit the "green-dot" entry.

Open WebUI persists these settings the first time it boots, so use the Admin UI
to verify that only the curated model appears under **Defaults**.

### 4.3 Smoke test the backchannel

1. Run `curl -s https://kubeai.<domain>/openai/v1/models | jq '.data[] | {
   id, ready_replicas, power_mode:.metadata.power_mode}'`.
2. Confirm the user-facing model shows `ready_replicas: 1` and the rest return
   `0` while keeping `metadata.power_mode: "on-request"`.
3. Reload Open WebUI. The green dot should appear only next to the warm model.
   Selecting an on-request model will flip the dot to green as soon as
   `ready_replicas` updates, making the activation path obvious to users.

This approach keeps latency low for the primary experience while still giving
power-users access to larger models whenever they explicitly request them.
