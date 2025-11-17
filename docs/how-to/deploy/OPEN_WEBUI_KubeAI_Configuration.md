---
title: "Open WebUI Configuration Guide (KubeAI Gateway)"
summary: Configure Open WebUI to point at the Fluxibri KubeAI OpenAI-compatible endpoint.
updated: 2025-11-14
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
