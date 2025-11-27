---
title: "n8n Workflow: KubeAI Chat Frontend"
summary: Build an n8n workflow that proxies chat completions to the KubeAI OpenAI-compatible endpoint
updated: 2025-11-13
---

This guide extends the n8n automation stack to call the KubeAI endpoint (`https://kubeai.<domain>/openai/v1`) using n8n's native **OpenAI Chat** node. Credentials are injected via ConfigMap so no manual UI setup is required.

## 1. Configure Secrets (ExternalSecret + Vault)

KubeAI now requires an API key for OpenAI-compatible traffic. Instead of hand-editing `.env.local`, provision the key centrally and let the [External Secrets Operator](https://external-secrets.io/) sync it into the cluster.

1. **Apply the ClusterSecretStore** (placeholder backend lives at `deploy/k3s/secretstores/fluxibri-vault.yaml`):

  ```bash
  kubectl apply -f deploy/k3s/secretstores/fluxibri-vault.yaml
  kubectl get clustersecretstore fluxibri-vault -o yaml
  ```

  The manifest currently uses the chart’s `fake` provider with a randomly generated key (`sk-live-6eae55c410da5085e73de781695942be`) for local testing. Swap it for your real Vault/1Password/SOPS configuration before production.

1. **Change or rotate the key** by editing the same file (or running `kubectl edit clustersecretstore fluxibri-vault`) and updating the `apiKey` field inside the JSON blob. Re-apply the manifest to persist the change:

  ```bash
  sed -i 's/sk-live-[^"\n]*/sk-live-REPLACE_ME/' deploy/k3s/secretstores/fluxibri-vault.yaml
  kubectl apply -f deploy/k3s/secretstores/fluxibri-vault.yaml
  ```

1. **Force dependent secrets to refresh** after a rotation:

  ```bash
  kubectl annotate externalsecret -n kubeai-system n8n-kubeai-api-key force-sync=$(date +%s) --overwrite
  kubectl get secret n8n-kubeai-api-key -n kubeai-system -o yaml
  ```

1. **(Re)apply the ExternalSecret and verify sync**:

  ```bash
  kubectl apply -f deploy/k3s/bases/n8n/n8n-kubeai-api-key-external-secret.yaml
  kubectl get externalsecret n8n-kubeai-api-key -n kubeai-system
  kubectl get secret n8n-kubeai-api-key -n kubeai-system -o yaml
  ```

The Deployment automatically mounts this key into the `KUBEAI_API_KEY` environment variable which the ConfigMap-driven credential reads via the expression `={{ $env.KUBEAI_API_KEY }}`. Rotating the upstream secret causes the ExternalSecret to refresh within ~1 hour.

The standard n8n secrets (`N8N_BASIC_AUTH_*`, `N8N_ENCRYPTION_KEY`, Postgres creds) continue to live in `deploy/k3s/bases/n8n/n8n-config.yaml` and `n8n-secret`. Quickstart still bootstraps those for local development.

## 2. Use the Pre-Provisioned OpenAI Credential

`deploy/k3s/bases/n8n/n8n-config.yaml` ships with a `CREDENTIALS_OVERWRITE_DATA` block that creates an OpenAI credential called **"KubeAI Local Models"** pointing at `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`.

1. Open n8n UI → **Credentials**.
2. Confirm **KubeAI Local Models** exists (type: *OpenAI API*).
3. The credential pulls its base URL and API key from the `KUBEAI_BASE_URL` and `KUBEAI_API_KEY` env vars—update the ExternalSecret or ConfigMap to rotate values instead of editing via the UI.
4. Optional: add additional credentials by extending the JSON in the ConfigMap (keeps IaC parity).

## 3. Workflow Structure

| Node | Purpose |
|------|---------|
| Manual Trigger / Webhook | Start the workflow via UI or external POST. |
| Function (Validate Input) | Ensure `prompt`, `model`, `temperature`, `maxTokens` fields exist and set defaults. |
| **OpenAI Chat (KubeAI)** | Uses n8n's OpenAI node + `KubeAI Local Models` credential. |
| Set (Format Output) | Extract assistant reply, usage stats. |
| Respond to Webhook / Return Data | Send response back to caller. |

### OpenAI Chat Node Configuration

- **Credential**: `KubeAI Local Models`
- **Model**: `={{ $json.model || 'llmd-coding' }}`
- **System Message**: `You are a helpful AI assistant for Fluxibri users...`
- **Messages**:
  - User message content: `={{ $json.prompt }}`
- **Temperature**: `={{ $json.temperature || 0.7 }}`
- **Max Tokens**: `={{ $json.maxTokens || 2048 }}`
- **Response Format**: `JSON (parsed)`

> **Note**: n8n still queries `/v1/models` for dropdown data, which KubeAI does not expose. Continue typing the model names manually.

### Error Handling

Enable retry with exponential backoff:

- **Max Attempts**: 3  
- **Delay**: 2000ms  
- **Backoff**: Exponential

Add a separate “Error Workflow” to send alerts (Slack/email) via the n8n execution error trigger.

## 4. Optional: Dynamic Model Mapping

Add a Set node before the HTTP request to map tier aliases to KubeAI models:

```javascript
const tierMap = {
  'llmd-micro': 'qwen-micro',
  'llmd-small': 'qwen-small',
  'llmd-coding': 'qwen-coder'
};

const selected = $json.model || 'llmd-coding';
$json.model = tierMap[selected] || selected;
return $json;
```

## 5. Testing

Choose one of two testing paths:

### A. Canvas Execution

1. Use the n8n canvas “Execute Workflow” with sample data:

```json
{
  "prompt": "Explain Fluxibri architecture in two sentences.",
  "model": "llmd-coding",
  "temperature": 0.4,
  "maxTokens": 256
}
```

1. Verify the OpenAI node returns a `choices[0].message.content`.
1. Check n8n execution log for success.
1. Confirm usage recorded in KubeAI metrics.

### B. CLI Automation (New)

Use the helper script to copy, import, and optionally execute the workflow directly inside the pod:

```bash
# Copy only
scripts/install_n8n_router.sh

# Copy + import into the live instance
scripts/install_n8n_router.sh --auto-import

# Copy, import, and execute with sample payload
scripts/install_n8n_router.sh --execute --input='{"query":"Explain Fluxibri architecture","model":"llmd-coding"}'
```

The `--execute` flag runs `n8n execute --file ... --raw` inside the pod, so you can tail pod logs to inspect responses without opening the UI.

### C. Schema Guard

Run the CLI smoke test to ensure the exported workflow still references the OpenAI node:

```bash
scripts/test/test_n8n_workflow_quick.sh infra/n8n/workflows/smart-llm-router.json
```

The script fails fast if the OpenAI node or credential name drift.

## 6. Export for Version Control

```bash
npx -y n8n@latest export:workflow --id=<workflowId> --output=infra/n8n/workflows/kubeai-chat.json
```

Commit the exported JSON and update documentation when the workflow changes.

## 7. Next Steps

- Add authentication to the trigger (Webhook node → basic auth or token parameter).
- Schedule regression tests via another n8n workflow or the Fluxibri CLI (call `scripts/install_n8n_router.sh --execute` nightly).
- Integrate the output with downstream services (Notion, Slack, Airtable) as needed.
