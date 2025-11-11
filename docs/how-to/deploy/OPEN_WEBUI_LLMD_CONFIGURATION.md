---
title: "Open WebUI Configuration Guide (KubeAI Gateway)"
summary: Configure Open WebUI to point at the Fluxibri KubeAI OpenAI-compatible endpoint.
updated: 2025-11-11
---

# Open WebUI Configuration Guide (KubeAI)

This guide explains how to configure and access the Open WebUI frontend when deployed as part of the `kubeai` stack in Fluxibri. The gateway powering Open WebUI is now the **KubeAI OpenAI-compatible endpoint** (`https://kubeai.<domain>/openai/v1`). Legacy llm-d references remain in the archives only for historical context.

## 1. Accessing the Frontend

The Open WebUI service is exposed via a `NodePort` in Kubernetes. This provides a stable port that you can use to access the UI from outside the cluster.

- **URL**: `http://<your-node-ip>:<NodePort>`
- **Current NodePort**: `30080`

To access the UI, navigate to `http://<your-k3s-node-ip>:30080` in your browser.

## 2. Configuration Strategy

Configuration for Open WebUI is managed via environment variables set in the Helm chart. These settings are applied during the `helm upgrade` process.

### Key Configuration Settings

Here are the settings we have configured and the reasoning for each:

| Environment Variable         | Value                                             | Reason                                                                                                  |
| ---------------------------- | ------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `WEBUI_NAME`                 | `Fluxibri KubeAI`                                 | Makes it obvious that this instance is wired to the production gateway.                                 |
| `OPENAI_API_BASE_URL`        | `https://kubeai.fluxibri.lan/openai/v1`           | Ensures every request goes through the KubeAI ingress.                                                  |
| `OPENAI_API_KEY`             | *(optional)*                                      | Only required when the gateway enforces auth (`KUBEAI_API_KEY`).                                        |
| `DEFAULT_MODELS`             | `llmd-micro,llmd-small,llmd-big,llmd-coding`      | Pre-populates the model list with the available KubeAI tiers/tags.                                      |
| `DEFAULT_LOCALE`             | `de`                                              | Sets the default user interface language to German for a better user experience.                        |
| `WEB_SEARCH_ENABLED`         | `true`                                            | Enables the web search functionality, allowing the LLM to access external information.                  |
| `SEARCH_ENGINE`              | `searxng`                                         | Specifies `SearxNG` as the backend for web searches, utilizing the instance running within the cluster. |
| `SEARCH_MAX_RESULTS`         | `5`                                               | Limits the number of search results to a reasonable number to avoid overwhelming the context.           |
| `PROMPT_SUGGESTIONS_ENABLED` | `true`                                            | Enables prompt suggestions on the home page, helping guide users.                                       |
| `PROMPT_SUGGESTIONS`         | `[{"title":"Schreibe...", "content":"..."}, ...]` | Provides custom, German-language prompt suggestions tailored to the expected use cases.                 |

### The `PersistentConfig` Challenge (Avoiding "Hardcoded" Values)

A critical aspect of Open WebUI is its **persistent configuration** mechanism.

-   **How it works**: On its very first launch, Open WebUI reads all `OPENAI_*`, `WEBUI_*`, and related environment variables and saves them to its internal database (`webui.db`), which is stored on a Persistent Volume Claim (PVC).
-   **The problem**: On all subsequent launches, it **ignores** most environment variables and uses the values from the database instead. This can make it seem like values are "hardcoded" because changing them in your Helm values or `.env` file has no effect.

### How to Properly Update Configuration

If you need to change a setting after the first launch, you have two primary options:

1.  **Use the Admin Panel (Recommended)**:
    - Log in to the Open WebUI with an admin account.
    - Navigate to "Settings" -> "General".
    - Most of the environment variables can be modified here directly. This is the safest method.

2.  **Reset the Persistent Volume (Advanced)**:
    - This is a destructive option that will reset **all** settings, users, and chat histories.
    - This was the procedure we followed to apply the new UX settings.
    - The steps are:
        1.  `kubectl scale statefulset -n kubeai-system open-webui --replicas=0` (to release the lock on the PVC)
        2.  `kubectl delete pvc -n kubeai-system open-webui` (to delete the old config)
        3.  `helm upgrade kubeai kubeai/kubeai -n kubeai-system --reuse-values -f /tmp/open-webui-values.yaml` (to re-apply settings and recreate the PVC)

By understanding this behavior, you can manage the configuration effectively without being surprised by seemingly "stuck" values. The source of truth for configuration shifts from the environment variables to the database after the first startup.
