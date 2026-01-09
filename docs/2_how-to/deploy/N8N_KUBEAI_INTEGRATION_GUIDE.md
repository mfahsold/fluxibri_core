---
title: "n8n + KubeAI Integration Guide"
updated: 2026-01-09
---

# n8n + KubeAI Integration Guide

**Status**: ✅ Production-Ready
**Version**: 1.0 (2025-11-09)
**Audience**: Workflow engineers, automation specialists, integrations team

---

## 🎯 Overview

n8n enables **workflow automation** for Fluxibri services, including:

- ✅ Automated LLM inference via KubeAI
- ✅ Scheduled tasks and webhooks
- ✅ Multi-step workflows with conditional logic
- ✅ Integration with 400+ services (Slack, Gmail, databases, etc.)
- ✅ Custom code execution (JavaScript/Python)

---

## 🏗️ Architecture

```
n8n Workflow Execution
  │
  ├─ Webhook Trigger (HTTP POST from external service)
  │     ↓
  ├─ HTTP Request Node (call KubeAI /openai/v1/chat/completions)
  │     ↓ (get response)
  │
  ├─ Conditional Logic (if response contains X, do Y)
  │     ↓
  ├─ Integration Nodes (send to Slack, save to database, etc.)
  │     ↓
  └─ Return Response (to original caller or webhook URL)

Key Components:
  - n8n Server: Orchestration & UI (port 5678)
  - PostgreSQL Database: Workflow persistence
  - KubeAI Gateway: LLM inference API
  - Webhook: HTTP endpoint for triggering workflows
```

---

## 📦 Deployment

### Docker Compose (Already Configured ✅)

n8n is **already in docker-compose.yml** with full configuration:

```bash
# Start n8n with other services
docker compose --profile automation up

# Or run just n8n + dependencies
docker compose up postgres-n8n n8n

# Access at http://localhost:5678
# Credentials (from .env.local):
#   Username: ${N8N_BASIC_AUTH_USER} (usually "fluxibri")
#   Password: ${N8N_BASIC_AUTH_PASSWORD}
```

### Kubernetes (K3s)

n8n is already deployed via:

```bash
# K3s manifest (complete)
kubectl apply -f deploy/k3s/n8n.yaml

# Access via ingress
https://n8n.fluxibri.lan

# or port-forward
kubectl port-forward svc/n8n 5678:5678
```

---

## 🔗 KubeAI Integration

### Step 1: Create HTTP Node for KubeAI

1. **Create New Workflow**
   - n8n UI: "+ Add Node"
   - Select: **HTTP Request**

2. **Configure HTTP Node**

```
Node Name: "Call KubeAI"
Method: POST
URL: https://kubeai.fluxibri.lan/openai/v1/chat/completions
      (or http://kubeai-gateway.kubeai-system:8080 for internal K3s pod access)

Headers:
  Content-Type: application/json

Body (JSON):
{
  "model": "qwen2.5-7b",  // or "qwen2.5-14b", "command-r:35b-instruct"
  "messages": [
    {
      "role": "system",
      "content": "You are a helpful assistant."
    },
    {
      "role": "user",
      "content": "{{ $json.prompt }}"  // Variable reference
    }
  ],
  "temperature": 0.7,
  "max_tokens": 500
}

Send Only Body: true
Ignore SSL Problems: false (unless using self-signed certs)
Response Format: JSON

```

### Step 2: Handle Response

```javascript
// n8n Script Node (JavaScript)
// Parse response from KubeAI

const response = $input.item.json;

return {
  model: response.model,
  usage: response.usage,
  completion: response.choices[0].message.content,
  finish_reason: response.choices[0].finish_reason
};
```

---

## 📋 Example Workflows

### Workflow 1: Simple Chat Completion

**Trigger**: HTTP Request (Webhook)
**Flow**: Webhook → Call KubeAI → Return Response

```json
{
  "name": "Simple KubeAI Query",
  "nodes": [
    {
      "name": "Webhook",
      "type": "n8n-nodes-base.webhook",
      "position": [100, 100],
      "parameters": {
        "httpMethod": "POST"
      }
    },
    {
      "name": "Call KubeAI",
      "type": "n8n-nodes-base.httpRequest",
      "position": [300, 100],
      "parameters": {
        "method": "POST",
        "url": "https://kubeai.fluxibri.lan/openai/v1/chat/completions",
        "requestFormat": "body",
        "body": {
          "model": "qwen2.5-7b",
          "messages": [
            {"role": "user", "content": "{{ $json.prompt }}"}
          ]
        }
      }
    },
    {
      "name": "Respond",
      "type": "n8n-nodes-base.respondToWebhook",
      "position": [500, 100],
      "parameters": {
        "body": {
          "response": "{{ $json.choices[0].message.content }}"
        }
      }
    }
  ],
  "connections": {
    "Webhook": {
      "main": [
        [{"node": "Call KubeAI", "branch": 0, "type": "main"}]
      ]
    },
    "Call KubeAI": {
      "main": [
        [{"node": "Respond", "branch": 0, "type": "main"}]
      ]
    }
  }
}
```

**Test**:
```bash
curl -X POST http://localhost:5678/webhook/abc123 \
  -H "Content-Type: application/json" \
  -d '{"prompt": "What is 7+3?"}'

# Response: {"response": "The answer is 10."}
```

### Workflow 2: Scheduled Daily Summary (Cron)

**Trigger**: Cron (daily at 9 AM)
**Flow**: Cron → Fetch data from database → Call KubeAI → Send Slack message

```json
{
  "name": "Daily Summary via KubeAI",
  "nodes": [
    {
      "name": "Cron Trigger",
      "type": "n8n-nodes-base.cron",
      "parameters": {
        "cronExpression": "0 9 * * *"  // 9 AM daily
      }
    },
    {
      "name": "Get Database Records",
      "type": "n8n-nodes-base.postgres",
      "parameters": {
        "query": "SELECT * FROM logs WHERE created_at > NOW() - INTERVAL 24 HOUR"
      }
    },
    {
      "name": "Generate Summary",
      "type": "n8n-nodes-base.httpRequest",
      "parameters": {
        "url": "https://kubeai.fluxibri.lan/openai/v1/chat/completions",
        "body": {
          "model": "qwen2.5-7b",
          "messages": [
            {
              "role": "user",
              "content": "Summarize these logs in 2 sentences: {{ JSON.stringify($json) }}"
            }
          ]
        }
      }
    },
    {
      "name": "Send Slack",
      "type": "n8n-nodes-base.slack",
      "parameters": {
        "channel": "#daily-reports",
        "text": "Daily Summary:\n{{ $json.choices[0].message.content }}"
      }
    }
  ]
}
```

### Workflow 3: Conditional Logic (Smart Routing)

**Trigger**: Webhook
**Flow**: Webhook → Call KubeAI → If response contains keyword, route to Slack/email

```javascript
// In n8n IF Node:
// Condition: response contains "urgent"

{{ $json.choices[0].message.content.toLowerCase().includes('urgent') }}

// Routes to:
// - True: Send alert via Slack
// - False: Log to database
```

---

## 🔐 Authentication & Security

### KubeAI API Key (Optional)

If KubeAI requires authentication:

```javascript
// In HTTP Request Node Headers:
Headers:
  Content-Type: application/json
  Authorization: Bearer {{ $credentials.kubeai_api_key }}
```

### n8n Credentials

**Store KubeAI endpoint securely**:

1. n8n UI: **Settings** → **Credentials**
2. Create new credential: **Generic Auth API**
3. Fields:
   - Name: `KubeAI Endpoint`
   - URL: `https://kubeai.fluxibri.lan`
   - API Key: (leave blank if no auth required)
4. Use in nodes: `{{ $credentials.kubeai_endpoint }}`

### Environment Variables

```bash
# .env or .env.local
N8N_ENCRYPTION_KEY=<secure-key>  # For credential encryption
N8N_BASIC_AUTH_PASSWORD=<password>  # Web UI auth
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan  # Accessible to n8n pods
```

---

## 📊 Model Selection for Workflows

| Use Case | Model | Rationale |
|----------|-------|-----------|
| **Speed-critical** | qwen2.5:0.5b | Instant responses (~100ms) |
| **Fast Processing** | qwen2.5-7b | Balanced (500ms) |
| **Quality Matters** | qwen2.5-14b | High quality (1-2s) |
| **Function Calling** | command-r:35b | Structured output (1-2s) |
| **Multi-step Reasoning** | qwen2.5-14b | Better at logic chains |

---

## ✅ Testing & Validation

### Test KubeAI Connection

```bash
# From n8n pod (K3s)
kubectl exec -it deployment/n8n -- \
  curl http://kubeai-gateway.kubeai-system:8080/health

# From laptop (port-forward)
kubectl port-forward svc/kubeai-gateway -n kubeai-system 8080:8080
curl http://localhost:8080/health

# Expected response:
# {"status": "ok"}
```

### Test Workflow

```bash
# Get webhook URL (shown in n8n UI after saving)
# Then POST to it:

curl -X POST https://n8n.fluxibri.lan/webhook/abc123def456 \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Tell me a joke about programming"
  }'
```

### Monitor Execution

n8n UI: **Executions** tab shows all workflow runs with:
- Execution time
- Success/failure status
- Input/output data
- Error logs

---

## 🚨 Troubleshooting

### Issue: "Cannot reach KubeAI endpoint"

**Cause**: Endpoint URL incorrect or service not running
**Fix**:
```bash
# Verify service is running
kubectl get svc -n kubeai-system

# Verify endpoint URL in HTTP node
# K3s: https://kubeai.fluxibri.lan
# Docker Compose: http://localhost:8100 (if using API server)

# Test from n8n pod
kubectl exec -it deployment/n8n -- curl https://kubeai.fluxibri.lan/health --insecure
```

### Issue: "Workflow timeout after 60s"

**Cause**: KubeAI response takes too long
**Fix**:
1. In HTTP Request node: Increase timeout (default 60s)
2. Use faster model (qwen2.5-7b instead of 14b)
3. Reduce `max_tokens` parameter
4. Check K3s node resources: `kubectl top nodes`

### Issue: "401 Unauthorized"

**Cause**: Missing/incorrect API key
**Fix**:
```
1. If KubeAI doesn't require auth: remove Authorization header
2. If it does: set Authorization: Bearer {{ $credentials.api_key }}
3. Verify credentials are saved in n8n
```

### Issue: "Connection refused"

**Cause**: Ingress not working or wrong protocol
**Fix**:
```bash
# Check ingress
kubectl get ingress -n kubeai-system
kubectl describe ingress kubeai-ingress -n kubeai-system

# Check Traefik logs
kubectl logs -n kube-system -l app=traefik | grep kubeai

# Try port-forward instead
kubectl port-forward svc/kubeai-gateway -n kubeai-system 8080:8080
# Use http://localhost:8080 in HTTP node
```

---

## 📈 Performance & Optimization

### Workflow Execution Time Breakdown

```
Workflow: Webhook → KubeAI → Slack
         0ms       500ms     100ms
         ├─────────┤         ├──┤
         Request  KubeAI    Slack
                 inference   send

Total: ~600ms

Bottleneck: KubeAI inference (qwen2.5-7b at 2 tokens/sec)
```

### Optimization Strategies

1. **Parallel Execution** (multiple model calls):
   ```javascript
   // Use multiple HTTP nodes with no dependencies
   // n8n executes them in parallel
   ```

2. **Caching**:
   ```javascript
   // Store frequently asked questions in database
   // Query DB first, only call KubeAI if no match
   ```

3. **Batch Processing**:
   ```javascript
   // Collect multiple requests, process as batch
   // Reduces overhead vs individual requests
   ```

4. **Model Selection**:
   ```
   For latency-sensitive: qwen2.5-7b (500ms)
   For throughput: batch size > 1
   For accuracy: qwen2.5-14b (1.5s, usually worth it)
   ```

---

## 📚 Related Documentation

- `UNIFIED_SERVICE_ENDPOINTS_GUIDE.md` - All service URLs
- `INFRASTRUCTURE_INDEX.md` - Complete infrastructure map
- `Prometheus_Stack_Deployment.md` - Monitoring n8n metrics
- n8n Documentation: https://docs.n8n.io/
- n8n Community: https://community.n8n.io/

---

## 🔗 Quick Integration Examples

### Slack Integration

```javascript
// Send LLM response to Slack via n8n
{
  "text": "KubeAI says: {{ $json.choices[0].message.content }}"
}
```

### Database Integration

```javascript
// Save LLM response to database
INSERT INTO ai_responses (prompt, response, model, timestamp)
VALUES (
  '{{ $input.first().json.prompt }}',
  '{{ $json.choices[0].message.content }}',
  'qwen2.5-7b',
  NOW()
);
```

### Email Integration

```javascript
// Send daily digest via email
To: {{ $env.ADMIN_EMAIL }}
Subject: Daily AI Summary
Body: {{ $json.choices[0].message.content }}
```

---

**Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: ✅ Production Ready
