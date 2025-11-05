---
title: "n8n Workflow: KubeAI Chat Frontend"
summary: Build an n8n workflow that proxies chat completions to the KubeAI OpenAI-compatible endpoint
updated: 2025-11-05
---

This guide extends the n8n automation stack to call the KubeAI endpoint (`https://kubeai.<domain>/api`) using the OpenAI-compatible API.

## 1. Configure Secrets

Quickstart automatically generates database, basic-auth, and encryption secrets (`N8N_DB_PASSWORD`, `N8N_BASIC_AUTH_PASSWORD`, `N8N_ENCRYPTION_KEY`) in `.env.local` on the first run. Add the workflow-specific values below alongside those generated secrets:

```ini
# n8n credentials for KubeAI
N8N_KUBEAI_BASE_URL=https://kubeai.your-domain/api
N8N_KUBEAI_API_KEY=<kubeai-api-key>
```

Restart the automation stack (Postgres + n8n) with:

```bash
./scripts/quickstart.sh --start-stack
```

Need a quicker refresh without rebuilding assets?

```bash
./fluxibri install stack --mode docker --build=false --compose
```

The installer now auto-enables the `automation` profile when the required `N8N_*` secrets are present, so n8n starts alongside the main stack without extra compose commands.

## 2. Create Generic HTTP Credential

In n8n:

1. Settings → Credentials → New → *HTTP Basic Auth / Header Auth*.
2. Set **Name** to `kubeai-api`.
3. Under **Header Auth**, add:
   - Name: `Authorization`
   - Value: `Bearer {{$env.N8N_KUBEAI_API_KEY}}`
4. Save.

## 3. Workflow Structure

| Node | Purpose |
|------|---------|
| Manual Trigger / Webhook | Start the workflow via UI or external POST. |
| Function (Validate Input) | Ensure `prompt`, `model`, `temperature`, `maxTokens` fields exist and set defaults. |
| HTTP Request (Call KubeAI) | POST to `/v1/chat/completions` with OpenAI schema. |
| Set (Format Output) | Extract assistant reply, usage stats. |
| Respond to Webhook / Return Data | Send response back to caller. |

### HTTP Node Configuration

- **Method**: POST  
- **URL**: `{{$env.N8N_KUBEAI_BASE_URL}}/v1/chat/completions`  
- **Authentication**: select `kubeai-api` credential  
- **Headers**:
  - `Content-Type: application/json`
- **Body (JSON)**:

```json
{
  "model": "{{ $json.model || 'llmd-coding' }}",
  "messages": [
    { "role": "user", "content": "{{ $json.prompt }}" }
  ],
  "temperature": {{ $json.temperature || 0.7 }},
  "max_tokens": {{ $json.maxTokens || 1024 }}
}
```

- **Response**: JSON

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

1. Use the n8n canvas “Execute Workflow” with sample data:

```json
{
  "prompt": "Explain Fluxibri architecture in two sentences.",
  "model": "llmd-coding",
  "temperature": 0.4,
  "maxTokens": 256
}
```

2. Verify HTTP node returns a `choices[0].message.content`.
3. Check n8n execution log for success.
4. Confirm usage recorded in KubeAI metrics.

## 6. Export for Version Control

```bash
npx -y n8n@latest export:workflow --id=<workflowId> --output=infra/n8n/workflows/kubeai-chat.json
```

Commit the exported JSON and update documentation when the workflow changes.

## 7. Next Steps

- Add authentication to the trigger (Webhook node → basic auth or token parameter).
- Schedule regression tests via another n8n workflow or the Fluxibri CLI.
- Integrate the output with downstream services (Notion, Slack, Airtable) as needed.
