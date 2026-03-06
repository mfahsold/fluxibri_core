---
title: "Fluxibri System Overview"
summary: "Abstracted system description for two deployment modes"
updated: 2026-03-05
---

# Fluxibri - Abstrahierte Systemübersicht

**Kernidee:** Lokale KI-Inferenz mit flexiblem Deployment - vom Laptop bis zum Multi-Node-Cluster.


## 👥 User Roles & Personas
Fluxibri unterscheidet drei grundlegende Zielgruppen:
1. **Admins:** Fokus auf Infrastruktur, K3s, Hardware-Ressourcen und Betrieb.
2. **Devs (inkl. AI-Agents):** Fokus auf MCP-Erweiterungen, Architektur und Code.
3. **Fachliche Enduser:** Nutzen das LLM (WebUI, RAG) für operative Aufgaben ohne technisches Vorwissen.

→ Details siehe [User Roles & Personas](docs/4_explanation/USER_ROLES.md)

## 🎯 Was ist Fluxibri?

Ein **zweistufiges Inferenz-System** für LLMs:

1. **Lokal-Zuerst (Docker):** Minimale Entwicklungsumgebung auf einem Rechner
2. **Skaliert zu Cluster (K3s):** Vollständiges verteiltes System auf 8 Nodes

## 🚀 Zwei Betriebsmodi

### Mode 1: Lokal (Docker Compose) - **Lean Baseline** ✅ DEPLOYED 2026-03-05

> Wenn du NICHT im Cluster bist und schnell lokal starten willst.

**Was läuft** (alle Services healthy):
- 1x LiteLLM Proxy (Gateway) ✓
- 1x llama.cpp Server (CPU, Qwen 0.5B) ✓
- 1x Open WebUI (Chat Interface) ✓
- 1x PostgreSQL + pgvector (Vector DB mit RLS) ✓
- 1x MCP Open Brain (FastMCP SSE) ✓
- 1x Docling (Document parsing placeholder) ✓

**Start:**
```bash
cd deploy/compose
docker compose up -d litellm llama-box

# Optional lokal: UI nur bei Bedarf
docker compose --profile ui up -d open-webui
```

**Zugriff:**
```bash
# API verfügbar auf
http://localhost:4000

# Chat-UI (falls Open WebUI aktiv)
http://localhost:3000
```

**Charakteristik:**
- ✅ Schneller Start (< 5 Minuten)
- ✅ Keine Kubernetes-Kenntnisse nötig
- ✅ Funktioniert offline (nach Download)
- ✅ **Bulletproof RLS mit Server-Side Context Injection** (tested & verified)
- ✅ Multi-Tenant RAG (PostgreSQL + pgvector)
- ✅ Full test suite (tests/test_rls_deployment.py passing)
- ❌ Nur 1 Modell (Eco-Tier 0.5B)
- ❌ Keine GPU-Beschleunigung
- ❌ Kein Monitoring (kein Prometheus/Grafana)
- ⏸️ SearXNG web search disabled (non-blocking)

**Wann nutzen:**
- Lokale Entwicklung am Laptop
- Schnelles Testen von Prompts
- Offline-Arbeit
- Learning/Experimentieren
- **Multi-Tenant RAG Testing** (Alice/Bob/Charlie isolation)
- **RLS Security Verification** (database-level enforcement)

---

### Mode 2: Cluster (K3s) - **Full Stack**

> Wenn du im Cluster bist und volle Features brauchst.

**Was läuft:**
- 3x LLM-Tiers (Eco 0.5B, Performance 2B-VL, Distributed 32B)
- 5x Worker DaemonSets (GPU: AMD/NVIDIA/Qualcomm, CPU)
- 4x MCP Servers (Memory/Search/Git/Fetch)
- Observability (Prometheus/Grafana/Kepler)
- Optional: Open WebUI, n8n, ComfyUI

**Start:**
```bash
make -C deploy/k3s deploy-core
make -C deploy/k3s deploy-apps
```

**Zugriff:**
```bash
# API intern (im Cluster)
http://litellm.llama-box-system.svc.cluster.local:4000

# Extern via kubectl port-forward
kubectl port-forward -n llama-box-system svc/litellm 4000:4000
```

**Charakteristik:**
- ✅ 3 Inferenz-Tiers (schnell → mittel → reasoning)
- ✅ GPU-Beschleunigung (AMD/NVIDIA/Qualcomm)
- ✅ Auto-Scaling (KEDA)
- ✅ Energy-Aware Scheduling (Kepler)
- ✅ Eternal Memory (MCP SSE)
- ✅ Monitoring & Alerts
- ❌ Benötigt 8-Node Cluster
- ❌ Komplexeres Setup

**Wann nutzen:**
- Produktions-Workloads
- GPU-beschleunigte Inferenz
- Verteilte 32B-Modelle
- Cross-Repository Memory
- Heavy Apps (Open WebUI, ComfyUI)

---

## 🧩 Kernsysteme (Mode-Unabhängig)

### 1. LiteLLM Proxy
**Funktion:** Unified Gateway für alle Modelle

**Modell-IDs:**
- `eco` → 0.5B CPU (schnell, preiswert)
- `perf` → 2B-VL GPU (medium, vision)
- `heavy` → 32B distributed (langsam, reasoning)

**API:** OpenAI-kompatibel
```bash
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"eco","messages":[{"role":"user","content":"Hello"}]}'
```

### 2. llama.cpp Backends
**Funktion:** Eigentliche Modell-Inferenz

**Lokal:** 1 Container, CPU-only  
**Cluster:** 3 Deployments + 5 Worker DaemonSets

**Modellformate:** GGUF (quantisiert: Q4, Q6, Q8)

### 3. MCP Servers
**Funktion:** Tool-Integration für AI Agents

**Transport:**
- **SSE:** `mcp-open-brain` und `mcp-memory` via LiteLLM (Lokal & Cluster)
- **stdio:** Search/Git/Fetch via `kubectl exec` (Cluster)

**Agents:** GitHub Copilot, Claude, Cline, Cursor

### 4. Open Brain (Hybrid Memory, RAG & Multi-Tenancy)
**Funktion:** Autonome, persistente Wissensdatenbank für alle LLMs ("Eternal Memory"). Verhindert, dass KIs bei Null anfangen.
**Architektur-Profile (`open-brain`):**
- **SOTA Polyglot Architektur:** Klare Trennung durch `services/open-brain/` (Python/AI-Logik) vs `pkg/` (Go-Infrastruktur).
- **Storage:** PostgreSQL + `pgvector` für hybrides RAG (Vektoren + Keyword Search, Reciprocal Rank Fusion).
- **Mandantenfähigkeit (RLS):** Bulletproof Multi-Tenancy. Nutzer ("Alice", "Bob") und Organisationen (z.B. "Acme Corp") sind hermetisch getrennt. Die Sicherheit wird **nicht** dem LLM (System Prompt) überlassen (Gefahr von Prompt-Injection), sondern serverseitig inyectiert.
- **Integration:** 
  - Standard-Tools via LiteLLM (SSE Endpoint).
  - Open WebUI nutzt **Native Python Tools**, um bei jedem RAG-Abruf via `__user__` Dictionary eine absolut fälschungssichere Caller-Identität und Gruppenberechtigung an das PostgreSQL-Backend durchzureichen.

---

## 📊 Entscheidungsmatrix

| Anforderung | Lokal | Cluster |
|-------------|-------|---------|
| Schneller Start | ✅ | ❌ |
| Offline-fähig | ✅ | ⚠️ (nach initial deploy) |
| GPU-Beschleunigung | ❌ | ✅ |
| Multi-Tier Inferenz | ❌ | ✅ |
| Vision Models (2B-VL) | ❌ | ✅ |
| Reasoning (32B) | ❌ | ✅ |
| Eternal Memory (MCP) | ❌ | ✅ |
| Web Search (SearXNG) | ❌ | ✅ |
| Monitoring | ❌ | ✅ |
| Energy Tracking | ❌ | ✅ |
| Open WebUI | ⚠️ (optional) | ✅ |
| Prod-Ready | ❌ | ✅ |

---

## 🔄 Workflow-Muster

### Development Workflow (Lokal → Cluster)

1. **Lokal entwickeln:**
   ```bash
   cd deploy/compose
  docker compose up -d litellm llama-box
   # Test mit curl/Claude CLI
   ```

2. **Im Cluster testen:**
   ```bash
  # Cluster deployment (full feature path)
  fluxibri deployment deploy llama-box
   ```

3. **Produktiv nutzen:**
   ```bash
   # Cluster läuft permanent
   # MCP Memory speichert Kontext
   # Energy Steering optimiert Kosten
   ```

### Claude CLI Switching

**Lokal:**
```bash
# Docker Compose Modus
export ANTHROPIC_BASE_URL=http://localhost:4000
claude
```

**Cluster:**
```bash
# K3s Modus
alias claude-local='ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000 ANTHROPIC_API_KEY=sk-no-key-required claude'
claude-local
```

---

## 🛠️ Quick Reference

### Lokal starten (aktueller Zustand)
```bash
# 1. Modell herunterladen
mkdir -p deploy/compose/models
cd deploy/compose/models
wget https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q8_0.gguf

# 2. Services starten
cd ..
docker compose up -d litellm llama-box

# 3. Health Check
curl http://localhost:4000/health

# 4. Test Inferenz
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"eco","messages":[{"role":"user","content":"Say hi"}]}'
```

### Cluster starten
```bash
# Einmalig: Kubeconfig setup
ssh user@control-plane 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<control-plane-ip>/g' > ~/.kube/config

# Deploy
make -C deploy/k3s deploy-core

# Check
kubectl get pods -A
```

---

## 📚 Weiterführende Docs

- **Lokaler Docker-Start:** `deploy/compose/README.md`
- **Cluster-Deployment:** `DEVELOPER_QUICKSTART.md`
- **Runtime-Details:** `docs/3_reference/Supported_Runtimes.md`
- **Architektur:** `AGENTS.md` (Canonical Reference)

---

**Stand:** März 2026 | **Version:** 1.0 (Abstrahiert)
