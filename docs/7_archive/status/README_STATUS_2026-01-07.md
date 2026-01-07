---
title: "Fluxibri Quick Start (Status Snapshot)"
summary: "Snapshot from 2026-01-06; archived for history"
updated: 2026-01-06
archived: true
replacement: "AGENTS.md + docs/index.md + docs/2_how-to/deploy/Deployment_Modes.md"
---

# Fluxibri — Quick Start (Archived Snapshot)

> Archived on 2026-01-07. See AGENTS.md and docs/index.md for the living sources of truth. Deployment flows now live under docs/2_how-to/deploy/Deployment_Modes.md and docs/2_how-to/deploy/Exo_Deployment_Guide.md.

**What is this?** Local AI inference cluster + search endpoints + MCP tools (built on K3s)

**Current Status (at time of snapshot):**
- ✅ **4 ARM64 nodes:** Exo distributed inference running
- 🔄 **3 AMD64 nodes:** Native build in progress (~10 min remaining)
- ✅ **All 7 nodes:** Healthy, ready to deploy

---

## 🚀 In 60 Seconds

### Test Exo API (Running Now)

```bash
# List models
curl http://192.168.1.237:52415/v1/models | jq '.data[0:3]'

# Chat
curl -X POST http://192.168.1.237:52415/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.2-3b",
    "messages": [{"role": "user", "content": "Hello"}],
    "max_tokens": 50
  }'
```

### Use Web Search in Your Editor

**VSCode:**
```json
// Copy examples/vscode-copilot-mcp-fluxibri-search.json to ~/.config/Code/User/settings.json
```

**Claude/Cline:**
```json
// Copy examples/cline-mcp-fluxibri-search.json to ~/.config/cline/cline_mcp_settings.json
```

Then ask your AI: *"Search for Python async best practices"*

---

## 📊 What's Running?

### Inference
- **Exo v0.3.0:** Distributed P2P inference (4/7 nodes ✅, 3/7 nodes 🔄)
- **73+ models:** Llama, Mistral, DeepSeek, Gemma, Phi, Qwen, etc.
- **Speed:** 50-150 tokens/sec (CPU + GPU on Jetson)

### Search
- **SearXNG:** Local web search (70+ engines)
- **Privacy:** No external API calls
- **Latency:** 2-8 seconds

### Tools (MCP)
- **filesystem:** Read/write/list files
- **fetch:** HTTP requests
- **git:** Clone/status/log/commit
- **searxng:** Web search
- **sqlite:** Database queries

### Monitoring
- **Prometheus:** Metrics + 15-day retention
- **Grafana:** CPU, RAM, disk, energy dashboards
- **Kepler:** Per-pod power tracking

---

## 🔧 Common Tasks

### Check Cluster Health

```bash
kubectl get nodes -o wide
kubectl get pods -A --no-headers | wc -l    # Should see ~60
```

### Monitor AMD64 Build

```bash
ssh codeai@192.168.1.16 "tail -20 /tmp/exo-build-amd64.log"

# Once complete:
kubectl apply -f deploy/k3s/exo/exo.yaml   # Update DaemonSet
kubectl get pods -n kubeai-system -l app=exo  # Should see 7/7 soon
```

### Test Search

```bash
# Direct SearXNG
curl 'http://192.168.1.12:8080/search?q=python+async'

# Via MCP
echo '{"query": "kubernetes best practices"}' | \
  kubectl exec -i deployment/mcp-searxng -- python -m mcp_server_searxng
```

### View Logs

```bash
# Exo
kubectl logs -n kubeai-system exo-node-xxxx --tail=50

# Search
kubectl logs -n search deployment/searxng --tail=50

# MCP
kubectl logs -n default deployment/mcp-searxng --tail=50
```

---

## 📚 Documentation

| Document | For | Time |
|----------|-----|------|
| [ARCHITECTURE.md](../../ARCHITECTURE.md) | Everyone | 10 min |
| [FEATURES.md](../../FEATURES.md) | Feature checklist | 5 min |
| [Search Usage](../../docs/2_how-to/use/Search_Endpoint_Usage_Guide.md) | Developers | 5 min |
| [Exo AMD64 Constraint](../../docs/3_reference/Exo_AMD64_Build_Constraint.md) | Engineers | 10 min |

---

## ⚡ AMD64 Expansion Status

**What's happening?**
Building native Exo image on AMD64 node (no QEMU emulation) to support 3 additional worker nodes.

**Why native?** QEMU emulation crashes during Rust nightly compilation (SIGSEGV). Native avoids this entirely.

**Timeline:**
- Build started: 18:03 UTC
- Expected completion: ~18:20-18:25 UTC
- Deploy to 3 AMD64 nodes: ~5 min after
- Goal: 7/7 Exo nodes online

**Current Step:** Python dependency installation (Step 8/14)

**Check progress:**
```bash
ssh codeai@192.168.1.16 "tail -5 /tmp/exo-build-amd64.log"
```

---

## 🎯 Next Steps

1. **Wait for AMD64 build** (~10-15 min from now)
2. **Update DaemonSet** (apply exo.yaml, remove affinity constraint)
3. **Deploy to 3 AMD64 nodes** (automatic via DaemonSet)
4. **Verify 7/7 nodes running**

**Then:** Cluster has 7/7 nodes for Exo + 100% hardware utilization ✅

---

## 📞 Help

**API not responding?** → Check `kubectl get pods -n kubeai-system`

**Search returning no results?** → Check `kubectl logs deployment/mcp-searxng`

**AMD64 build failing?** → Check `ssh codeai@192.168.1.16 tail -50 /tmp/exo-build-amd64.log`

---

**Last Updated:** 2026-01-06  
**Cluster Status:** 4/7 nodes active (57%), AMD64 expansion underway  
**Next Review:** Upon AMD64 build completion
