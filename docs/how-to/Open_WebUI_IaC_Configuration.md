---
title: "Open WebUI Infrastructure as Code Configuration"
summary: Complete IaC setup for OpenWebUI with SearXNG and MCP Server integration
updated: 2025-11-05
---

## Overview

Open WebUI verwendet **PersistentConfig** - das bedeutet, dass Konfigurationswerte nach dem ersten Start in der Datenbank gespeichert werden. Environment Variables funktionieren nur beim **ersten Deployment**.

## Problem mit PersistentConfig

```yaml
# Diese Env Vars funktionieren NUR beim ersten Start:
- name: ENABLE_RAG_WEB_SEARCH
  value: "true"
```

**Nach dem ersten Start** werden Werte aus der DB geladen, nicht mehr aus den Env Vars!

---

## ✅ Lösung 1: Infrastructure as Code via Helm (Empfohlen)

### Bei NEUEM Deployment (sauberer Zustand)

```bash
# 1. Helm Values vorbereiten
cp deploy/k3s/kubeai-values-open-webui-enhanced.yaml my-values.yaml

# 2. Deploy mit korrekten Werten
helm upgrade --install kubeai kubeai/kubeai \
  -n kubeai-system --create-namespace \
  -f my-values.yaml

# 3. First-time setup im Browser
# - Ersten Admin-User erstellen
# - Signup deaktivieren
# - Fertig! Alle Env Vars sind gesetzt
```

### Bei BESTEHENDEM Deployment (mit Daten)

**Option A: Config im Admin Panel** (keine Daten-Verlust):

```bash
# Zeige Konfigurations-Guide
./scripts/update-openwebui-config.sh
```

Dann manuell im Admin Panel konfigurieren.

**Option B: Reset und Neu-Deploy** (⚠️ Datenverlust!):

```bash
# 1. Backup erstellen (optional)
kubectl exec -n kubeai-system open-webui-0 -- tar czf /tmp/backup.tar.gz /app/backend/data

# 2. PVC löschen
kubectl delete pvc data-open-webui-0 -n kubeai-system

# 3. Pod löschen
kubectl delete pod open-webui-0 -n kubeai-system

# 4. Mit neuen Values deployen
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml

# 5. Warten bis Pod läuft
kubectl wait --for=condition=ready pod/open-webui-0 -n kubeai-system --timeout=300s

# 6. Im Browser: http://openwebui.fluxibri.lan
# - Neuen Admin erstellen
# - Konfiguration ist automatisch gesetzt!
```

---

## 📋 Komplette Environment Variables (IaC)

Die Datei `deploy/k3s/kubeai-values-open-webui-enhanced.yaml` enthält:

### Web Search (SearXNG)

```yaml
- name: ENABLE_RAG_WEB_SEARCH
  value: "true"
- name: RAG_WEB_SEARCH_ENGINE
  value: "searxng"
- name: SEARXNG_QUERY_URL
  value: "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>"
- name: RAG_WEB_SEARCH_RESULT_COUNT
  value: "3"
- name: RAG_WEB_SEARCH_CONCURRENT_REQUESTS
  value: "10"
```

### RAG Configuration

```yaml
- name: RAG_EMBEDDING_ENGINE
  value: "ollama"
- name: RAG_EMBEDDING_MODEL
  value: "nomic-embed-text"
- name: RAG_TOP_K
  value: "5"
- name: CHUNK_SIZE
  value: "1500"
- name: CHUNK_OVERLAP
  value: "100"
```

### Models

```yaml
- name: DEFAULT_MODELS
  value: "qwen2-5-0-5b-ollama,llama3-2-3b,qwen2-5-coder-7b"
- name: DEFAULT_MODEL
  value: "llama3-2-3b"
- name: TASK_MODEL
  value: "qwen2-5-0-5b-ollama"
```

### Features

```yaml
- name: ENABLE_TOOLS
  value: "true"
- name: ENABLE_MEMORY
  value: "true"
- name: MEMORY_MODEL
  value: "qwen2-5-0-5b-ollama"
- name: ENABLE_EVALUATION_ARENA
  value: "true"
- name: ENABLE_RLHF_ANNOTATION
  value: "true"
```

### Image Generation (ComfyUI)

```yaml
- name: ENABLE_IMAGE_GENERATION
  value: "false"  # Enable when GPU available
- name: IMAGE_GENERATION_ENGINE
  value: "comfyui"
- name: COMFYUI_BASE_URL
  value: "http://comfyui.kubeai-system.svc.cluster.local:8188"
```

---

## 🔧 MCP Server Configuration (IaC)

MCP Servers werden **nicht** via Environment Variables konfiguriert, sondern via:

### 1. Deploy mcpo Proxy

```bash
kubectl apply -f deploy/k3s/mcpo.yaml
```

Dies deployed:
- mcpo Proxy Server
- Standard MCP Servers (Fetch, Time, Filesystem)
- Ingress: http://mcpo.fluxibri.lan

### 2. Konfiguration in Open WebUI

**Admin Panel → External Tools → + Add Server**

```
Type: MCP (Streamable HTTP)
Name: Fetch Tool
Server URL: http://mcpo.kubeai-system.svc.cluster.local:3000/fetch
Auth: None
```

Wiederhole für:
- **Time Tool**: `.../3000/time`
- **Filesystem**: `.../3000/filesystem`

### 3. Custom MCP Servers hinzufügen

Edit ConfigMap:

```bash
kubectl edit configmap mcpo-config -n kubeai-system
```

Füge hinzu (z.B. GitHub):

```json
{
  "mcpServers": {
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_TOKEN": "your-token"
      }
    }
  }
}
```

Restart mcpo:

```bash
kubectl rollout restart deployment mcpo -n kubeai-system
```

---

## 🧪 Verification

### Check Applied Environment Variables

```bash
# Check Helm values
helm get values kubeai -n kubeai-system

# Check Pod env vars
kubectl get pod open-webui-0 -n kubeai-system \
  -o jsonpath='{.spec.containers[0].env}' | jq

# Check if SearXNG env vars are set
kubectl exec -n kubeai-system open-webui-0 -- env | grep RAG
```

### Test SearXNG

```bash
# From within Open WebUI pod
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=test&format=json" | jq .results[0]
```

Sollte JSON mit Suchergebnissen zurückgeben.

### Test MCP Server

```bash
# Check mcpo health
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s http://mcpo.kubeai-system.svc.cluster.local:3000/health
```

---

## 📊 Monitoring

### Logs

```bash
# Open WebUI logs
kubectl logs -f open-webui-0 -n kubeai-system

# mcpo logs
kubectl logs -f -l app=mcpo -n kubeai-system

# SearXNG logs
kubectl logs -f -l app.kubernetes.io/name=searxng -n kubeai-system
```

### Status

```bash
# All services
kubectl get pods,svc,ingress -n kubeai-system | grep -E "open-webui|searxng|mcpo"

# Database content (advanced)
kubectl exec -n kubeai-system open-webui-0 -- \
  sqlite3 /app/backend/data/webui.db ".tables"
```

---

## 🔄 GitOps Workflow

Für automatisierte Deployments mit Flux/ArgoCD:

```yaml
# kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
- https://github.com/user/fluxibri_core//deploy/k3s/kubeai-values-open-webui-enhanced.yaml
- https://github.com/user/fluxibri_core//deploy/k3s/mcpo.yaml

helmCharts:
- name: kubeai
  repo: https://www.kubeai.org
  version: 0.22.1
  releaseName: kubeai
  namespace: kubeai-system
  valuesFile: kubeai-values-open-webui-enhanced.yaml
```

---

## ⚠️ Known Issues

### Issue 1: PersistentConfig Override

**Problem**: Environment variables werden nach erstem Start ignoriert.

**Solution**: Siehe "Lösung 1" oben - entweder Admin Panel nutzen oder PVC resetten.

### Issue 2: Helm Upgrade Failures

**Problem**: `helm upgrade` schlägt fehl mit "cannot patch PVC" oder "duplicate env vars"

**Solution**:
```bash
# Force recreate
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml \
  --force
```

### Issue 3: MCP Servers nicht sichtbar

**Problem**: MCP Servers erscheinen nicht in External Tools.

**Solution**:
1. Check mcpo deployment: `kubectl get pod -l app=mcpo -n kubeai-system`
2. Check Open WebUI version: Muss >= v0.6.31 sein
3. Restart Open WebUI: `kubectl delete pod open-webui-0 -n kubeai-system`

---

## 📚 References

- Official OpenWebUI Docs: https://docs.openwebui.com/
- Environment Variables: https://docs.openwebui.com/getting-started/env-configuration/
- SearXNG Integration: https://docs.openwebui.com/tutorials/web-search/searxng/
- MCP Support: https://docs.openwebui.com/features/mcp/
- mcpo GitHub: https://github.com/open-webui/mcpo
