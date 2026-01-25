---
title: "n8n Integration"
summary: Low-code workflow automation platform for AI-powered business processes
updated: 2025-11-28
---

# n8n Integration

**Purpose**: No-code/low-code workflow automation connecting Fluxibri AI to 400+ services

## Overview

n8n is a fair-code workflow automation platform that enables non-technical users to create complex AI-powered workflows without writing code. It connects Fluxibri's AI capabilities to business tools like Slack, Jira, Google Sheets, databases, and more.

**Key Features**:
- 🔄 **400+ Integrations** - Pre-built connectors for popular services
- 🤖 **AI-Native** - First-class support for LLM chains and agents
- 🎨 **Visual Workflow Builder** - Drag-and-drop node-based editor
- 🔐 **Self-Hosted** - Complete control over data and workflows
- ⚡ **Event-Driven** - Webhooks, schedules, triggers from external systems
- 📊 **Execution Logging** - Full audit trail of workflow runs

## Quick Start (< 5 Minutes)

### Prerequisites

- Fluxibri stack running (`./fluxibri up`)
- PostgreSQL database (included in docker-compose)
- Port 5678 available

### Installation

**Docker Compose** (Recommended):

```bash
# Enable n8n profile
docker-compose --profile automation -f deploy/compose/docker-compose.yml up -d n8n

# Wait for initialization
docker logs n8n-1 --follow
# Look for: "Editor is now accessible via: http://localhost:5678"
```

**Kubernetes**:

```bash
kubectl apply -f deploy/k3s/apps/n8n/
```

### First-Time Setup

1. **Open browser**: http://localhost:5678
2. **Create owner account**: Email + password
3. **Skip templates** (or explore later)
4. **You're ready!**

## Configuration

### Environment Variables

```yaml
# deploy/compose/docker-compose.n8n.yml
environment:
  N8N_HOST: localhost
  N8N_PORT: 5678
  N8N_PROTOCOL: http

  # Database (persistence)
  DB_TYPE: postgresdb
  DB_POSTGRESDB_HOST: postgres
  DB_POSTGRESDB_PORT: 5432
  DB_POSTGRESDB_DATABASE: n8n
  DB_POSTGRESDB_USER: n8n
  DB_POSTGRESDB_PASSWORD: ${N8N_DB_PASSWORD}  # Set in .env.local

  # Security
  N8N_BASIC_AUTH_ACTIVE: true
  N8N_BASIC_AUTH_USER: admin
  N8N_BASIC_AUTH_PASSWORD: ${N8N_BASIC_AUTH_PASSWORD}  # Set in .env.local
  N8N_ENCRYPTION_KEY: ${N8N_ENCRYPTION_KEY}            # Set in .env.local (generate with openssl rand -hex 32)

  # Fluxibri Integration
  GENERIC_TIMEZONE: Europe/Berlin
  EXECUTIONS_DATA_SAVE_ON_ERROR: all
  EXECUTIONS_DATA_SAVE_ON_SUCCESS: all
```

### Required Secrets

Add to `.env.local`:

```bash
# Generate encryption key
N8N_ENCRYPTION_KEY=$(openssl rand -hex 32)

# Set passwords
N8N_BASIC_AUTH_PASSWORD=your-secure-password
N8N_DB_PASSWORD=your-secure-db-password
```

## Connecting to Fluxibri

### Method 1: HTTP Request Node (Simple)

1. **Add "HTTP Request" node**
2. **Configure**:
   - **Method**: POST
   - **URL**: `http://api_server:8100/v1/chat/completions`
   - **Authentication**: None (local network)
   - **Body**:
     ```json
     {
       "model": "llmd-small",
       "messages": [
         {"role": "user", "content": "{{ $json.query }}"}
       ]
     }
     ```
3. **Extract response**: `{{ $json.choices[0].message.content }}`

### Method 2: OpenAI Node (Advanced)

n8n has a native OpenAI node that works with Fluxibri:

1. **Add "OpenAI" node**
2. **Create Credential**:
   - **Type**: OpenAI API
   - **API Key**: `sk-fluxibri-local-key` (dummy key)
   - **Base URL**: `http://api_server:8100/v1` (custom endpoint)
3. **Configure Operation**:
   - **Resource**: Chat
   - **Operation**: Message a Model
   - **Model**: `llmd-small` (or any Fluxibri model)
   - **Prompt**: `{{ $json.userInput }}`

## Example Workflows

### 1. Email Summarizer (Business Automation)

**Use Case**: Automatically summarize long emails and send to Slack

**Workflow**:
```
Gmail Trigger → Extract Email Body → Fluxibri (llmd-small) → Slack Message
```

**Setup**:
1. **Gmail Trigger**: On new email in inbox
2. **Fluxibri Node**: "Summarize this email in 3 bullet points: {{ $json.body }}"
3. **Slack Node**: Post summary to #email-summaries channel

### 2. Customer Support Triage (AI Agent)

**Use Case**: Classify support tickets and auto-respond to common questions

**Workflow**:
```
Webhook → Fluxibri Classification → If Simple Question → Fluxibri Answer → Send Email
                                  → If Complex → Create Jira Ticket
```

**Setup**:
1. **Webhook Trigger**: Zendesk/Freshdesk webhook on new ticket
2. **Fluxibri Node 1**: "Classify this support request: {{ $json.description }}" → returns "simple" or "complex"
3. **IF Node**: Branch based on classification
4. **Simple Path**: Fluxibri generates answer → Email to customer
5. **Complex Path**: Create Jira ticket → Assign to team

### 3. Meeting Notes to Action Items (Knowledge Work)

**Use Case**: Convert meeting transcripts into structured tasks

**Workflow**:
```
Webhook → Fluxibri (llmd-big) → Parse JSON → Create Asana Tasks
```

**Setup**:
1. **Webhook**: Receives transcript from Zoom/Teams
2. **Fluxibri Node**: "Extract action items as JSON array with {task, assignee, deadline}: {{ $json.transcript }}"
3. **Item Lists Node**: Split JSON array
4. **Asana Node**: Create task for each item

### 4. Document Chat API (RAG as a Service)

**Use Case**: Expose Warp-Core document chat via REST API

**Workflow**:
```
Webhook → Warp-Core Embedding → Warp-Core Search → Fluxibri Context → Return JSON
```

**Setup**:
1. **Webhook**: POST with `{"query": "question about docs"}`
2. **HTTP Request**: Call `/v1/embeddings` to embed query
3. **HTTP Request**: Call Warp-Core search endpoint with embedding
4. **Fluxibri Node**: Answer question with retrieved context
5. **Respond to Webhook**: Return structured JSON

## Advanced Features

### AI Agent Chains

n8n supports multi-step AI reasoning:

```
User Input → Fluxibri (Plan) → Execute Tools → Fluxibri (Synthesize) → Response
```

**Example - Research Agent**:
1. **Fluxibri Planning**: "What steps are needed to research this topic?"
2. **Loop**: For each step:
   - **SearXNG Search**: Find sources
   - **Fluxibri Summarize**: Extract key points
3. **Fluxibri Synthesis**: "Combine these summaries into a report"

### Function Calling

Use `llmd-coding` model for structured outputs:

```json
{
  "model": "llmd-coding",
  "messages": [...],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "Get current weather for a location",
        "parameters": {
          "type": "object",
          "properties": {
            "location": {"type": "string"}
          }
        }
      }
    }
  ]
}
```

n8n can parse function calls and execute corresponding HTTP/database nodes.

### Scheduled Batch Jobs

Perfect for energy-aware scheduling:

1. **Schedule Trigger**: Run at 12:00 PM (solar peak)
2. **Fluxibri Node**: Heavy batch processing (e.g., document indexing)
3. **Email Node**: Send completion report

**Energy Optimization**:
- Configure n8n schedules to align with solar production hours
- Use Fluxibri's energy-aware scheduler to defer non-critical workflows

## Troubleshooting

### Connection to Fluxibri Fails

**Symptom**: HTTP Request node returns timeout or connection refused

**Diagnosis**:
```bash
# Test from n8n container
docker exec n8n-1 curl -v http://api_server:8100/v1/models

# Check Docker network
docker inspect n8n-1 | grep NetworkMode
# Should be on same network as Fluxibri services
```

**Solution**:
```yaml
# Ensure n8n is on Fluxibri network in docker-compose.yml
services:
  n8n:
    networks:
      - fluxibri-network
```

### Workflows Don't Save

**Symptom**: Workflows disappear after container restart

**Cause**: Missing PostgreSQL persistence or encryption key changed

**Solution**:
```bash
# Ensure database is running
docker ps | grep postgres

# Verify N8N_ENCRYPTION_KEY is in .env.local and hasn't changed
grep N8N_ENCRYPTION_KEY .env.local

# Check database connection
docker logs n8n-1 | grep "Database"
# Should show: "Successfully connected to database"
```

### Slow Execution

**Symptom**: Workflows take too long to complete

**Optimization**:
1. **Use smaller models**: `llmd-micro` for simple tasks
2. **Parallel execution**: Enable "Execute Once" mode on nodes
3. **Caching**: Store LLM responses in n8n's database
4. **Webhook timeouts**: Increase timeout for long-running workflows

### Credentials Not Working

**Symptom**: Can't save Fluxibri API credentials

**Solution**:
```bash
# Regenerate encryption key (WARNING: loses existing credentials)
openssl rand -hex 32 > .env.local  # Add as N8N_ENCRYPTION_KEY
docker restart n8n-1

# Or migrate credentials
docker exec n8n-1 n8n export:credentials --all --output=/tmp/creds.json
# Update encryption key, restart, reimport
```

## Production Deployment (Kubernetes)

### StatefulSet with Persistence

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: n8n
spec:
  serviceName: n8n
  replicas: 1  # n8n doesn't support horizontal scaling
  volumeClaimTemplates:
  - metadata:
      name: data
    spec:
      accessModes: ["ReadWriteOnce"]
      resources:
        requests:
          storage: 10Gi
```

### Ingress with HTTPS

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: n8n
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
    nginx.ingress.kubernetes.io/proxy-body-size: "100m"  # Large workflow uploads
spec:
  rules:
  - host: automation.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: n8n
            port:
              number: 5678
  tls:
  - hosts:
    - automation.fluxibri.lan
    secretName: n8n-tls
```

### High Availability

n8n doesn't support active-active clustering. For HA:

1. **Database HA**: Use PostgreSQL with replication
2. **Backups**: Automated database backups + workflow exports
3. **Monitoring**: Prometheus + Grafana for uptime tracking

## Security Best Practices

### Authentication

```yaml
# ALWAYS enable basic auth in production
N8N_BASIC_AUTH_ACTIVE: true
N8N_BASIC_AUTH_USER: admin
N8N_BASIC_AUTH_PASSWORD: ${N8N_BASIC_AUTH_PASSWORD}

# Or use advanced auth (SSO, LDAP)
N8N_AUTH_MODE: ldap
```

### Webhook Security

**Webhook URLs** can be public - secure them:

```yaml
# Require authentication on webhook nodes
WEBHOOK_URL: https://automation.fluxibri.lan/webhook/<random-uuid>

# Or use basic auth
Authorization: Basic <base64(user:pass)>
```

### Credential Encryption

```yaml
# NEVER change N8N_ENCRYPTION_KEY after first use
# Store in secrets manager (Vault, Kubernetes Secrets)
N8N_ENCRYPTION_KEY: ${N8N_ENCRYPTION_KEY}
```

## Workflow Versioning & GitOps

### Export Workflows

```bash
# Export all workflows to JSON
docker exec n8n-1 n8n export:workflow --all --output=/tmp/workflows.json

# Copy to git repo
docker cp n8n-1:/tmp/workflows.json ./infra/n8n/workflows/
git add infra/n8n/workflows/
git commit -m "feat(n8n): Export workflows for versioning"
```

### Import Workflows

```bash
# Import from version control
docker cp ./infra/n8n/workflows/workflows.json n8n-1:/tmp/
docker exec n8n-1 n8n import:workflow --input=/tmp/workflows.json
```

## Monitoring & Observability

### Prometheus Metrics

n8n exposes metrics at `/metrics`:

```yaml
# prometheus.yml
scrape_configs:
  - job_name: 'n8n'
    static_configs:
      - targets: ['n8n:5678']
```

**Key Metrics**:
- `n8n_workflow_executions_total` - Total workflow runs
- `n8n_workflow_execution_duration_seconds` - Execution time
- `n8n_workflow_execution_errors_total` - Failed executions

### Grafana Dashboard

Import n8n dashboard from Grafana.com (ID: 15544):

```bash
kubectl apply -f deploy/k3s/apps/n8n/grafana-dashboard.yaml
```

## Integration with Fluxibri Ecosystem

### KubeAI Model Selection

Use different models based on task complexity:

```
Simple Task (FAQ) → llmd-micro (fast, cheap)
Standard Task → llmd-small (balanced)
Complex Analysis → llmd-big (high quality)
Code Generation → llmd-coding (function calling)
```

### Energy-aware Scheduling

Schedule workflows during solar production peaks:

1. **Schedule Trigger**: Daily at 12:00 PM
2. **HTTP Request**: Check `/api/energy/status`
3. **IF Node**: If solar > 70% → proceed, else defer
4. **Heavy LLM Processing**: Document summarization, indexing, etc.

### SearXNG Integration

Add web search to AI workflows:

1. **HTTP Request Node**:
   - **URL**: `http://searxng:8080/search`
   - **Query Params**: `q={{ $json.query }}&format=json`
2. **Fluxibri Node**: Summarize search results

## Community & Resources

- **Official Docs**: https://docs.n8n.io
- **Community Forum**: https://community.n8n.io
- **Workflow Templates**: https://n8n.io/workflows
- **Fluxibri Examples**: `infra/n8n/workflows/` (in this repo)
- **Discord**: https://discord.gg/fluxibri

## License

n8n is fair-code licensed (Apache 2.0 with Commons Clause).
Fluxibri integration configs are licensed under Apache 2.0.

---

**Quick Links**:
- [Fluxibri Docs Hub](../../../docs/index.md)
- [Open WebUI Integration](../open-webui/README.md)
- [KubeAI Integration](../../backends/kubeai/README.md)
- [Workflow Examples](../../../infra/n8n/workflows/)
