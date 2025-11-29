---
title: "Open WebUI Integration"
summary: ChatGPT-like web interface for Fluxibri with full OpenAI API compatibility
updated: 2025-11-29
---

# Open WebUI Integration

**Purpose**: User-friendly chat interface for Fluxibri with ChatGPT-like UX

## Overview

Open WebUI is an extensible, feature-rich, and user-friendly self-hosted web interface designed for LLMs. It provides a ChatGPT-style experience while connecting to Fluxibri's OpenAI-compatible API.

**Key Features**:
- 💬 **Intuitive Chat Interface** - Clean, modern UI similar to ChatGPT
- 📚 **Document Upload** - RAG with PDF, TXT, DOCX support (via Warp-Core)
- 🎨 **Markdown & Code Highlighting** - Beautiful rendering of responses
- 👥 **Multi-User Support** - User management, authentication, permissions
- 🔒 **Privacy-First** - All data stays in your infrastructure
- 🌐 **Multi-Language** - Full i18n support

## Quick Start (< 5 Minutes)

### Prerequisites

- Fluxibri stack running (`./fluxibri up`)
- KubeAI endpoint configured (`KUBEAI_ENDPOINT` in `.env`)
- Port 8080 available

### Installation

**Docker Compose** (Local Development):

```bash
cd deploy/compose
docker-compose -f docker-compose.yml up -d open-webui
```

**Kubernetes** (Production):

```bash
kubectl apply -f deploy/k3s/apps/open-webui/
```

### Access

1. **Open browser**: http://localhost:8080
2. **Create account**: First user becomes admin
3. **Start chatting**: Select a model and ask questions!

## Configuration

### Environment Variables

Open WebUI connects to Fluxibri via the API server:

```yaml
# deploy/compose/docker-compose.yml
environment:
  OPENAI_API_BASE_URL: http://api_server:8100/v1  # Fluxibri API endpoint
  OPENAI_API_KEY: sk-fluxibri-local-key            # Dummy key (not validated locally)
  ENABLE_RAG_WEB_SEARCH: true                      # Enable web search via SearXNG
  ENABLE_IMAGE_GENERATION: true                    # Enable ComfyUI integration
  WEBUI_AUTH: true                                 # Require login
```

### Streaming & Performance Configuration (MANDATORY)

**Warum Streaming?** [88% der Nutzer erwarten sofortiges Feedback](https://www.uxtigers.com/post/ai-response-time) – ohne Streaming wirkt das System „kaputt“.

**Enable streaming** (immer aktivieren):

```yaml
environment:
  ENABLE_STREAMING: true        # Tokens sofort streamen
  STREAM_CHUNK_SIZE: 1          # Keine Buffer

  # Performance-Tuning (an GPU-Mix anpassen)
  MAX_CONCURRENT_REQUESTS: 32   # A100: 32, 3090: 16, T4: 4-6
  REQUEST_TIMEOUT: 120          # 2 Minuten
```

**Erwartete Latenz & Kapazität mit gebrauchter/heterogener Hardware** ([2024-2025 benchmarks](https://blog.vllm.ai/2024/09/05/perf-update.html)):

| Hardware/Setup | TTFT | Durchsatz | User Capacity | Hinweis |
|----------------|------|-----------|---------------|---------|
| **T4 16GB (INT4 + Cascade)** | 1-2 s | 10-15 tok/s | 3-5 | Nutze Micro/Small auf T4, Big via Petals/3090 |
| **RTX 3060 12GB (INT4)** | 0.7-1.0 s | 15-25 tok/s | 5-8 | Günstiger Einstieg, ideal im Mix |
| **RTX 3090 24GB** | 0.4-0.8 s | 80-100 tok/s | 8-15 | Bestes Preis/Leistung gebraucht |
| **A100 40GB (gebraucht)** | 0.3-0.5 s | 55-130 tok/s | 10-30 | Stabil für RAG + Teams |
| **2x T4 + 1x 3060 (kombiniert)** | 0.7-1.2 s | 40-60 tok/s | 8-15 | Cascade verteilt Last automatisch |

**Ziel-Latenz (Streaming):**
- P95 **<1s** first token auf 3090/A100; **1-2s** auf T4 akzeptabel mit Streaming
- P95 **<2s** end-to-end für typische 200-Tokens-Queries
- **30-50 tok/s pro aktiven User** anpeilen (über alle GPUs kombiniert)

**Wenn Latenz zu hoch ist:**
1. Cascade aktivieren (80% einfache Queries → micro/small, 20% → big)
2. INT4 nutzen (75% VRAM-Ersparnis, 10-15% Qualitätsverlust)
3. GPU-Auslastung prüfen (`kubectl top pods -n kubeai`)
4. Concurrent Users drosseln oder zweiten gebrauchten GPU-Node hinzufügen

### Model Configuration

Open WebUI automatically discovers models from Fluxibri's `/v1/models` endpoint:

**Available Models** (from Fluxibri):
- `llmd-micro` - Fast responses (Qwen2.5:0.5b)
- `llmd-small` - Balanced (Qwen2.5:7b)
- `llmd-big` - High quality (Qwen2.5:14b)
- `llmd-coding` - Code generation (Command-R:35b with function calling)
- `llmd-ocr` - Vision tasks (LLaVA:7b)

**Model Selection**:
1. Click the model dropdown in chat interface
2. Select desired tier based on task complexity
3. Cascade routing happens automatically (micro → small → big)

### RAG (Document Chat)

Open WebUI integrates with Warp-Core for document retrieval:

1. **Upload Documents**:
   - Click "+ New Chat"
   - Click 📎 attachment icon
   - Upload PDF, TXT, DOCX, MD files

2. **Automatic Indexing**:
   - Files are chunked and embedded via Fluxibri's `/v1/embeddings` endpoint
   - Vectors stored in Warp-Core
   - Retrieval happens automatically during chat

3. **Query Your Documents**:
   - Ask questions about uploaded files
   - Relevant chunks are retrieved and prepended to context
   - Model generates answers based on your documents

### Web Search Integration

Connect to SearXNG for web-augmented responses:

```yaml
ENABLE_RAG_WEB_SEARCH: true
RAG_WEB_SEARCH_ENGINE: searxng
RAG_WEB_SEARCH_RESULT_COUNT: 5
SEARXNG_QUERY_URL: http://searxng:8080/search?q=<query>
```

Usage:
1. Enable "Web Search" toggle in chat settings
2. Ask questions requiring current information
3. Open WebUI queries SearXNG, retrieves results, and includes them in context

## Troubleshooting

### Models Don't Appear

**Symptom**: Empty model dropdown or only one model visible

**Diagnosis**:
```bash
# Test Fluxibri API endpoint
curl -s http://localhost:8100/v1/models | jq '.data | length'
# Expected: 4 or more models

# Check Open WebUI logs
docker logs open-webui-1 --tail=50
```

**Common Causes**:
1. **API Server not running**: Start with `./fluxibri up`
2. **Wrong endpoint URL**: Check `OPENAI_API_BASE_URL` in docker-compose.yml
3. **Network issue**: Ensure `api_server` container is on same Docker network

**Solution**:
```bash
# Verify API server is accessible from Open WebUI container
docker exec open-webui-1 curl -s http://api_server:8100/v1/models

# Restart Open WebUI to refresh model list
docker restart open-webui-1
```

### Slow Responses

**Symptom**: Long wait times for answers

**Diagnosis**:
```bash
# Check which tier is being used
docker logs fluxibri-orchestrator-1 | grep "model_override"

# Check GPU availability
kubectl get pods -n kubeai-system -l app=vllm
```

**Optimization**:
1. **Use smaller models for simple queries**: Select `llmd-micro` or `llmd-small`
2. **Ensure GPU workers are running**: `kubectl get models -n kubeai-system`
3. **Check energy scheduler**: May be deferring workloads (check solar production)

### RAG Not Working

**Symptom**: Document upload works but answers don't reference content

**Diagnosis**:
```bash
# Check Warp-Core index
ls -lh data/warp_core/*.warp

# Test embedding endpoint
curl -X POST http://localhost:8100/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"input":"test","model":"text-embedding-ada-002"}'
```

**Solution**:
```bash
# Rebuild Warp-Core index
./fluxibri rebuild-index

# Restart retriever service
docker restart fluxibri-retriever-1
```

### Authentication Issues

**Symptom**: Can't log in or create account

**Solution**:
```bash
# Reset admin password
docker exec -it open-webui-1 python backend/reset_admin.py

# Check WEBUI_SECRET_KEY is set
docker inspect open-webui-1 --format='{{range .Config.Env}}{{println .}}{{end}}' | grep SECRET
```

## Advanced Features

### Custom Prompts & System Messages

Open WebUI allows setting custom system messages per chat:

1. Click ⚙️ in chat window
2. Edit "System Prompt"
3. Example for coding assistant:
   ```
   You are an expert software engineer. Provide concise,
   production-ready code with error handling. Prefer modern
   best practices and include brief explanations.
   ```

### Function Calling / Tools

Open WebUI supports function calling when using compatible models (`llmd-coding`):

1. **Available Tools**:
   - Web search (SearXNG)
   - Image generation (ComfyUI)
   - Document retrieval (Warp-Core)

2. **Usage**:
   - Simply ask: "Search for latest Kubernetes news"
   - Model automatically calls appropriate tool
   - Results are integrated into response

### Multi-Modal (Vision)

Use `llmd-ocr` model for image understanding:

1. Upload an image (JPG, PNG)
2. Select `llmd-ocr` model
3. Ask questions: "What's in this image?" or "Extract text from this screenshot"

## Kubernetes Production Deployment

### Manifests

```bash
# Base deployment
kubectl apply -f deploy/k3s/apps/open-webui/open-webui.yaml

# Ingress (HTTPS)
kubectl apply -f deploy/k3s/apps/open-webui/ingress.yaml

# Persistent storage (user data)
kubectl apply -f deploy/k3s/apps/open-webui/pvc.yaml
```

### Ingress Configuration

```yaml
# deploy/k3s/apps/open-webui/ingress.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: open-webui
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
    traefik.ingress.kubernetes.io/router.tls: "true"
spec:
  rules:
  - host: chat.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: open-webui
            port:
              number: 8080
  tls:
  - hosts:
    - chat.fluxibri.lan
    secretName: open-webui-tls
```

### Persistence

Open WebUI stores user data in `/app/backend/data`:

```yaml
volumes:
  - name: data
    persistentVolumeClaim:
      claimName: open-webui-data
```

**Backup**:
```bash
# Export user data
kubectl exec -n default deploy/open-webui -- tar czf - /app/backend/data > open-webui-backup.tar.gz

# Restore
kubectl exec -n default deploy/open-webui -- tar xzf - -C / < open-webui-backup.tar.gz
```

## Security Considerations

### Authentication

**Recommended Settings**:
```yaml
WEBUI_AUTH: true              # Require login
ENABLE_SIGNUP: false          # Disable public signup (invite-only)
DEFAULT_USER_ROLE: user       # New users have limited permissions
```

**Admin Actions**:
1. Create admin account (first user)
2. Disable signups: Settings → General → "Enable Signup" OFF
3. Invite users: Settings → Users → "Add User"

### API Keys

Open WebUI requires an API key to connect to Fluxibri:

- **Local deployments**: Use dummy key (e.g., `sk-fluxibri-local-key`)
- **Production**: Set `OPENAI_API_KEY` to match `API_KEY` in Fluxibri's `.env.local`
- **Multi-tenant**: Each organization can have separate keys

### HTTPS / TLS

**Kubernetes**: Use cert-manager + Traefik for automatic HTTPS
**Docker Compose**: Run behind Nginx reverse proxy with Let's Encrypt

## Performance Tuning

### Connection Pooling

```yaml
REQUEST_POOL_SIZE: 10  # Concurrent requests to Fluxibri API
```

### Timeout Settings

```yaml
AIOHTTP_CLIENT_TIMEOUT: 300  # 5 minutes for long-running inference
```

### Caching

Open WebUI caches model lists and embeddings:

```yaml
CACHE_DIR: /app/backend/cache
ENABLE_MODEL_FILTER: true  # Hide irrelevant models
```

## Integration with Other Services

### ComfyUI (Image Generation)

```yaml
IMAGE_GENERATION_ENGINE: comfyui
COMFYUI_BASE_URL: http://comfyui:8188
ENABLE_IMAGE_GENERATION: true
```

Usage: "Generate an image of a sunset over mountains"

### n8n (Workflow Automation)

Open WebUI can trigger n8n workflows via webhooks:

1. Create n8n workflow with webhook trigger
2. Call from Open WebUI chat via function calling
3. Example: "Create a Jira ticket for this bug"

## Community & Support

- **Official Docs**: https://docs.openwebui.com
- **GitHub**: https://github.com/open-webui/open-webui
- **Fluxibri Forum**: https://community.fluxibri.org/open-webui
- **Discord**: https://discord.gg/fluxibri

## License

Open WebUI is licensed under MIT License.
Fluxibri integration configs are licensed under Apache 2.0.

---

**Quick Links**:
- [Fluxibri Docs Hub](../../../docs/index.md)
- [KubeAI Integration](../../backends/kubeai/README.md)
- [Warp-Core RAG Guide](../../../docs/2_how-to/guides/Warp_Core_RAG.md)
- [Troubleshooting Guide](../../../docs/2_how-to/troubleshoot/Open_WebUI_Issues.md)
