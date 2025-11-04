# Open WebUI Configuration Guide for llm-d

This guide explains how to configure and access the Open WebUI frontend when deployed as part of the `kubeai` stack in Fluxibri.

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
| `WEBUI_NAME`                 | `Fluxibri llm-d`                                  | Sets a clear, branded name for the UI instance, making it easily identifiable.                          |
| `DEFAULT_MODELS`             | `llmd-micro,llmd-small,llmd-big`                  | Pre-populates the model list with the available llm-d tiers, providing a good starting point for users. |
| `DEFAULT_LOCALE`             | `de`                                              | Sets the default user interface language to German for a better user experience.                        |
| `WEB_SEARCH_ENABLED`         | `true`                                            | Enables the web search functionality, allowing the LLM to access external information.                  |
| `SEARCH_ENGINE`              | `searxng`                                         | Specifies `SearxNG` as the backend for web searches, utilizing the instance running within the cluster. |
| `SEARCH_MAX_RESULTS`         | `5`                                               | Limits the number of search results to a reasonable number to avoid overwhelming the context.           |
| `PROMPT_SUGGESTIONS_ENABLED` | `true`                                            | Enables prompt suggestions on the home page, helping guide users.                                       |
| `PROMPT_SUGGESTIONS`         | `[{"title":"Schreibe...", "content":"..."}, ...]` | Provides custom, German-language prompt suggestions tailored to the expected use cases.                 |

### The `PersistentConfig` Challenge (Avoiding "Hardcoded" Values)

A critical aspect of Open WebUI is its **persistent configuration** mechanism.

-   **How it works**: On its very first launch, Open WebUI reads all `OLLAMA_*` and `WEBUI_*` environment variables and saves them to its internal database (`webui.db`), which is stored on a Persistent Volume Claim (PVC).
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
