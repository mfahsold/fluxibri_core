---
title: "Fluxibri Platform - Deployment Status"
updated: 2025-11-05
---

## ✅ Deployment Complete!

All core services are deployed and configured via Infrastructure as Code.

---

## 🌐 Services & Access URLs

| Service | URL | Status | Description |
|---------|-----|--------|-------------|
| **Landing Page** | http://fluxibri.lan | ✅ Running | Main splash screen with service selector |
| **Open WebUI** | http://openwebui.fluxibri.lan | ✅ Running | AI Chat Interface |
| **n8n** | http://n8n.fluxibri.lan | ✅ Running | Workflow Automation |
| **SearXNG** | http://searxng.fluxibri.lan | ✅ Running | Privacy Search Engine |
| **Grafana** | http://grafana.fluxibri.lan | ✅ Running | Monitoring Dashboards |
| **mcpo** | http://mcpo.fluxibri.lan | ✅ Running | MCP-to-OpenAPI Proxy |

---

## 🤖 AI Models Deployed

### Always-On (Small & Fast)
- ✅ **qwen2.5:0.5b** - Ultra-fast for simple questions
- ✅ **tinyllama:1.1b** - Very lightweight for tests

### On-Demand (Medium)
- ✅ **llama3.2:3b** - **Recommended for general chat**

### On-Demand (Large - General Purpose)
- ✅ **qwen2.5:7b** - Complex questions, high quality

### On-Demand (Large - Coding)
- ✅ **qwen2.5-coder:7b** - Best for code generation
- ✅ **deepseek-coder:6.7b** - Alternative for coding tasks

```bash
# Check model status
kubectl get models -n kubeai-system
```

---

## 🔧 Infrastructure as Code Files

### Core Deployments
- `deploy/k3s/splash-screen.yaml` - Landing page
- `deploy/k3s/n8n.yaml` - n8n + PostgreSQL
- `deploy/k3s/mcpo.yaml` - MCP proxy server
- `deploy/k3s/kubeai-models-extended.yaml` - AI models
- `deploy/k3s/comfyui-gpu.yaml` - Image generation (deploy when GPU arrives)

### Ingress Configuration
- `deploy/k3s/ingress-openwebui.yaml` - Open WebUI ingress
- `deploy/k3s/ingress-searxng.yaml` - SearXNG ingress
- `deploy/k3s/ingress-grafana.yaml` - Grafana ingress

### Helm Values
- `deploy/k3s/kubeai-values-open-webui-enhanced.yaml` - Complete OpenWebUI config with:
  - ✅ RAG Web Search (SearXNG)
  - ✅ Model configuration
  - ✅ Memory & Tools
  - ✅ Evaluation Arena
  - ✅ ComfyUI image generation (ready for GPU)

### Configuration
- `deploy/k3s/searxng/values.yaml` - SearXNG Helm values
- `scripts/update-openwebui-config.sh` - Configuration guide

---

## 📋 Manual Configuration Required (PersistentConfig)

**OpenWebUI uses PersistentConfig** - values are stored in the database after first deployment.

### Run the configuration guide:
```bash
./scripts/update-openwebui-config.sh
```

### Or follow the steps:

#### 1. Create Admin Account
- Go to: http://openwebui.fluxibri.lan
- Click "Sign Up"
- First user becomes admin automatically!
- Then disable signup in Admin Panel

#### 2. Configure SearXNG
**Admin Panel → Settings → Web Search**
```
✅ Enable Web Search
Search Engine: searxng
SearXNG Query URL: http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>
Result Count: 3
Concurrent Requests: 10
```

#### 3. Configure MCP Servers
**Admin Panel → External Tools → + Add Server**

Add these servers:
- **Fetch Tool**: `http://mcpo.kubeai-system.svc.cluster.local:3000/fetch`
- **Time Tool**: `http://mcpo.kubeai-system.svc.cluster.local:3000/time`
- **Filesystem**: `http://mcpo.kubeai-system.svc.cluster.local:3000/filesystem`

Type: "MCP (Streamable HTTP)"
Auth: None

#### 4. Configure RAG
**Admin Panel → Settings → Documents**
```
Embedding Engine: Ollama
Embedding Model: nomic-embed-text
Top K: 5
Chunk Size: 1500
Chunk Overlap: 100
```

---

## 🔐 Default Credentials

### n8n
- URL: http://n8n.fluxibri.lan
- Username: `fluxibri`
- Password: `Ham2025c0deA1` ⚠️ **CHANGE THIS!**

### Grafana
- URL: http://grafana.fluxibri.lan
- Username: `admin`
- Password: `Ham2025c0deA1` (or check `.env`)

### Open WebUI
- First user to register becomes admin
- No default credentials

---

## 🧪 Testing

### Test DNS
```bash
ping fluxibri.lan
ping openwebui.fluxibri.lan
```

### Test Services
```bash
# Splash screen
curl http://fluxibri.lan

# OpenWebUI
curl http://openwebui.fluxibri.lan

# SearXNG
curl "http://searxng.fluxibri.lan/search?q=test&format=json"

# mcpo
curl http://mcpo.fluxibri.lan/docs
```

### Test AI Models
```bash
kubectl get pods -n kubeai-system | grep model
```

---

## 📊 Monitoring

### Grafana
http://grafana.fluxibri.lan

Dashboards available:
- Kubernetes cluster metrics
- Pod resource usage
- KubeAI model performance

### Logs
```bash
# Open WebUI
kubectl logs -f open-webui-0 -n kubeai-system

# n8n
kubectl logs -f -l app=n8n -n kubeai-system

# SearXNG
kubectl logs -f -l app.kubernetes.io/name=searxng -n kubeai-system

# mcpo
kubectl logs -f -l app=mcpo -n kubeai-system

# Models
kubectl logs -f -l model=llama3-2-3b -n kubeai-system
```

---

## 🚀 Next Steps

### When GPU arrives:

1. **Install ROCm/Vulkan drivers**
2. **Deploy GPU device plugin**
3. **Deploy ComfyUI**:
   ```bash
   kubectl apply -f deploy/k3s/comfyui-gpu.yaml
   ```
4. **Enable image generation in Open WebUI**:
   - Admin Panel → Settings → Images
   - Enable Image Generation
   - Engine: ComfyUI
   - URL: http://comfyui.kubeai-system.svc.cluster.local:8188

5. **Update models to use GPU**:
   ```bash
   kubectl edit model llama3-2-3b -n kubeai-system
   # Change: resourceProfile: cpu:2 → gpu:1
   ```

### Expand Platform:

- Install Open WebUI Tools: https://openwebui.com/tools
- Create n8n workflows: http://n8n.fluxibri.lan
- Add custom MCP servers (see `docs/how-to/Open_WebUI_IaC_Configuration.md`)
- Set up automated backups

---

## 📚 Documentation

- **Complete IaC Config**: `docs/how-to/Open_WebUI_IaC_Configuration.md`
- **Post-Setup Guide**: `docs/how-to/Open_WebUI_Configuration_After_Setup.md`
- **Unifi DNS Setup**: `docs/how-to/deploy/Unifi_Simple_DNS_Setup.md`
- **Platform Overview**: `docs/how-to/deploy/Fluxibri_Platform_Services_Overview.md`

---

## ✅ Status: Production Ready!

All services are running and accessible. Manual configuration in OpenWebUI Admin Panel required for SearXNG and MCP servers due to PersistentConfig.

**Happy AI-ing! 🎉**
