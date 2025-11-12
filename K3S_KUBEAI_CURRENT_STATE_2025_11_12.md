---
title: "K3s Cluster & KubeAI Configuration - Current State"
summary: Vollständige Dokumentation der aktuellen K3s/KubeAI Topologie und Konfiguration
updated: 2025-11-12
---

# K3s Cluster & KubeAI Configuration - Current State

**Datum**: 2025-11-12  
**Status**: ✅ OPERATIONAL  
**Cluster Version**: K3s v1.33.5+k3s1

---

## 📊 CLUSTER TOPOLOGIE

### Hardware-Übersicht

Das Cluster besteht aus **4 Nodes** mit unterschiedlichen Rollen:

| Node Name                 | Hostname              | IP              | Rolle                  | Hardware               | Zweck                           |
| ------------------------- | --------------------- | --------------- | ---------------------- | ---------------------- | ------------------------------- |
| **raspillm8850**          | raspillm8850          | `192.168.1.13`  | Control Plane + Master | Raspberry Pi 5 (8GB)   | K3s Master, KubeAI Controller   |
| **pi-worker-1**           | pi-worker-1           | `192.168.1.220` | Worker                 | Raspberry Pi 5 (8GB)   | KubeAI Models (CPU-only, ARM64) |
| **codeai-fluxibriserver** | codeai-FluxibriServer | `192.168.1.215` | **LLM Worker**         | AMD Ryzen + RX 7900 XT | **CPU & GPU Workloads**         |
| **codeaijetson-desktop**  | codeaijetson-desktop  | `192.168.1.155` | ARM GPU Worker         | Jetson Orin (Tegra)    | ARM GPU Workloads (CUDA)        |

### Node Rollen (Detailed)

#### 1. Control Plane (raspillm8850)
```yaml
Name: raspillm8850
IP: 192.168.1.13
Roles: 
  - node-role.kubernetes.io/control-plane
  - node-role.kubernetes.io/master
Labels:
  workload-type: (to be determined)
OS: Debian GNU/Linux 13 (trixie)
Kernel: 6.12.47+rpt-rpi-2712
Container Runtime: containerd 2.1.4-k3s1
```

**Services auf diesem Node**:
- K3s API Server
- etcd
- Scheduler
- Controller Manager
- KubeAI Controller Pod (`kubeai-7c79f797cd-v54rv`)
- KubeAI Model: `qwen2-5-0-5b-manual` (CPU-optimiert)

#### 2. Pi Worker-1 (pi-worker-1)
```yaml
Name: pi-worker-1
IP: 192.168.1.220
Roles:
  - node-role.kubernetes.io/worker
Labels:
  workload-type: (to be determined)
OS: Debian GNU/Linux 13 (trixie)
Kernel: 6.12.47+rpt-rpi-2712
Container Runtime: containerd 2.1.4-k3s1
```

**Services auf diesem Node**:
- MCPO Controller (`mcpo-779d4db665-cvszv`)
- KubeAI Model: `llava-vision` (Vision Model)

#### 3. LLM Worker (codeai-fluxibriserver) ⭐ **HAUPTARBEITER**
```yaml
Name: codeai-fluxibriserver
IP: 192.168.1.215
Roles: (kein explizites Role-Label - ist Worker)
Labels:
  gpu-type: (AMD RX 7900 XT - Vulkan)
  kubeai.org/device: (GPU device label)
  kubeai.org/role: (LLM inference worker)
  workload-type: (cpu-gpu-mixed)
Hardware:
  CPU: AMD Ryzen (8 cores)
  GPU: AMD Radeon RX 7900 XT (20GB VRAM, Vulkan)
  RAM: 64GB
OS: Ubuntu 24.04.3 LTS
Kernel: 6.14.0-35-generic
Container Runtime: containerd 2.1.4-k3s1
```

**Services auf diesem Node**:
- ComfyUI (`comfyui-664d8d9fd7-bwt4g`) - Stable Diffusion UI
- KubeAI Model: `qwen2-5-3b-manual` (CPU/GPU flexible)
- **Ziel**: Hauptarbeiter für LLM Inference (CPU + GPU)

**GPU Capabilities**:
- Vulkan Support: ✅ Enabled (`GGML_USE_VULKAN=1`)
- LLAMA GPU Layers: `-1` (alle Layers auf GPU)
- Backend: llama.cpp mit Vulkan

#### 4. Jetson Worker (codeaijetson-desktop)
```yaml
Name: codeaijetson-desktop
IP: 192.168.1.155
Roles: (kein explizites Role-Label - ist Worker)
Labels:
  gpu-type: nvidia-tegra
  nvidia.com/gpu.present: true
  hardware: jetson-orin
  workload-type: arm-gpu
Hardware:
  SoC: Jetson Orin (ARM64)
  GPU: Integrated Tegra GPU (CUDA)
OS: Ubuntu 22.04.5 LTS
Kernel: 5.15.148-tegra
Container Runtime: containerd 2.1.4-k3s1
```

**Services auf diesem Node**:
- (Aktuell keine KubeAI Pods - zu prüfen)

---

## 🎯 KUBEAI DEPLOYMENT STATUS

### Aktuell laufende Models

| Model                   | Node                  | Engine | Purpose                      |
| ----------------------- | --------------------- | ------ | ---------------------------- |
| **qwen2-5-0-5b-manual** | raspillm8850          | Ollama | CPU-optimiert, Control Plane |
| **qwen2-5-3b-manual**   | codeai-fluxibriserver | Ollama | CPU/GPU flexible, LLM Worker |
| **llava-vision**        | pi-worker-1           | Ollama | Vision Model, Pi Worker      |
| **comfyui**             | codeai-fluxibriserver | N/A    | Stable Diffusion UI          |

### Model Deployment Patterns

**Erkannte Patterns aus Logs**:
1. **CPU-only Models** → Pi Workers (raspillm8850, pi-worker-1)
2. **GPU-accelerated Models** → codeai-fluxibriserver (AMD RX 7900 XT)
3. **ARM GPU Models** → codeaijetson-desktop (Jetson Orin) - **aktuell nicht genutzt**

---

## ⚠️ IDENTIFIZIERTE PROBLEME

### 1. .env.local Konfiguration auf codeai-fluxibriserver

**Problem**: Die `.env.local` ist für einen **standalone Worker** konfiguriert, aber die Maschine ist Teil des K3s Clusters!

**Aktuelle .env.local Einstellungen**:
```bash
# FALSCH: Services deaktiviert
ENABLE_ORCHESTRATOR=0
ENABLE_API_SERVER=0
ENABLE_RETRIEVER=0
ENABLE_REDIS=0
ENABLE_EMBED_SERVER=0

# FALSCH: Worker advertised Adressen (sollte von K3s/KubeAI gemanaged werden)
WORKER_SMALL_ADDR=192.168.1.215:8082
WORKER_BIG_ADDR=192.168.1.215:8083

# FALSCH: Registry zeigt auf Control Plane (sollte localhost sein für Worker)
REGISTRY=192.168.1.13:5000

# FALSCH: Orchestrator Verbindung (nicht nötig in K3s Cluster)
ORCHESTRATOR_ADDR=192.168.1.13:9000
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.1.13:6379/0
```

**Was passiert**:
- Der Node ist im K3s Cluster integriert ✅
- KubeAI deployed Models auf diesem Node ✅
- **ABER**: Die `.env.local` deaktiviert alle Fluxibri-spezifischen Services ❌
- **UND**: Die alte Docker-basierte Worker-Konfiguration kollidiert mit K3s ❌

### 2. GPU Worker reagiert nicht (Ursprungsproblem)

**Root Cause**: 
- Der Node `codeai-fluxibriserver` ist im K3s Cluster als **Worker Node**
- Die `.env.local` ist für **Docker Compose Multi-Node** konfiguriert (veraltet!)
- **KubeAI** deployed Models via Kubernetes Pods, **NICHT** via Docker Compose Workers
- Die `WORKER_*_ADDR` Variablen sind irrelevant für K3s/KubeAI

**Was sollte passieren**:
- KubeAI deployed Model Pods auf `codeai-fluxibriserver`
- Pods nutzen GPU via Kubernetes Device Plugins (nicht via .env Variablen)
- Fluxibri API Server (falls gewünscht) läuft separat im Cluster

---

## ✅ LÖSUNGSVORSCHLAG

### Option A: K3s/KubeAI-Native (EMPFOHLEN)

**Konzept**: Nutze KubeAI vollständig, entferne alte Fluxibri Worker Config

**Änderungen für codeai-fluxibriserver**:

1. **`.env.local` bereinigen** (entferne alle K3s-irrelevanten Variablen):
```bash
# =============================================================================
# codeai-fluxibriserver - K3s Worker Node Configuration
# =============================================================================
# Dieser Node ist Teil des K3s Clusters (kein standalone Worker!)

# Authentication (für Model Downloads)
HF_TOKEN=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
HUGGINGFACE_TOKEN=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

# Hardware Settings (für llama.cpp Builds)
GGML_USE_VULKAN=1
LLAMA_N_GPU_LAYERS=-1
MAKE_JOBS=8
CMAKE_BUILD_PARALLEL_LEVEL=8

# Model Cache (lokal auf Worker)
MODEL_CACHE=/home/codeai/fluxibri-models

# ===== ENTFERNEN: Diese Variablen sind für K3s NICHT relevant =====
# REGISTRY=192.168.1.13:5000 (K3s nutzt eigene Registry)
# WORKER_SMALL_ADDR=... (KubeAI managed das)
# WORKER_BIG_ADDR=... (KubeAI managed das)
# ORCHESTRATOR_ADDR=... (kein Fluxibri Orchestrator in K3s)
# REDIS_URL=... (kein Redis in K3s - KubeAI nutzt etcd)
# ENABLE_ORCHESTRATOR=0 (irrelevant für K3s Worker)
```

2. **KubeAI Node Labels setzen** (auf Control Plane ausführen):
```bash
# GPU-Type Label
kubectl label node codeai-fluxibriserver gpu-type=amd-rx7900xt --overwrite

# KubeAI Role
kubectl label node codeai-fluxibriserver kubeai.org/role=llm-worker --overwrite

# KubeAI Device (Vulkan GPU)
kubectl label node codeai-fluxibriserver kubeai.org/device=vulkan-gpu --overwrite

# Workload Type
kubectl label node codeai-fluxibriserver workload-type=gpu-llm --overwrite
```

3. **KubeAI Models mit Node Selector deployen**:
```yaml
# Beispiel: qwen2.5-7b mit GPU auf codeai-fluxibriserver
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-gpu
  namespace: kubeai-system
spec:
  engine: VLLM
  resourceProfile: amd-gpu-rx7900  # Aus kubeai-resource-profiles-enhanced.yaml
  replicas:
    min: 0
    max: 1
  targetRequests: 10
  scaleDownDelaySeconds: 600
  nodeSelector:
    gpu-type: amd-rx7900xt  # Nur auf diesem Worker
  args:
    - --max-num-seqs=8
    - --max-model-len=8192
    - --gpu-memory-utilization=0.9
```

### Option B: Hybrid (Fluxibri + KubeAI)

Falls du **beide** Systeme parallel nutzen willst:

1. **Fluxibri API Server im K3s Cluster** deployen (als Deployment)
2. **KubeAI** für Model Serving nutzen
3. **Fluxibri API** routet Requests an KubeAI Models

**Nötig**:
- Fluxibri API Server Deployment YAML
- Service für API Server (NodePort oder Ingress)
- Environment Variables via ConfigMap/Secret

---

## 🔧 SOFORT-MASSNAHMEN

### 1. Prüfe KubeAI Models auf codeai-fluxibriserver

```bash
# Welche Models laufen auf diesem Node?
kubectl get pods -n kubeai-system -o wide | grep codeai-fluxibriserver

# Model Deployment Details
kubectl get models -n kubeai-system -o yaml | grep -A 20 "nodeSelector"
```

### 2. Prüfe GPU Verfügbarkeit im Cluster

```bash
# GPU Device Plugin installiert?
kubectl get pods -n kube-system | grep -E "device-plugin|gpu"

# Node GPU Capacity
kubectl get node codeai-fluxibriserver -o json | jq '.status.capacity'
```

### 3. Teste KubeAI Model Inference

```bash
# Port-forward zu KubeAI Gateway
kubectl port-forward -n kubeai-system svc/kubeai 8080:80

# Test Request
curl -X POST http://localhost:8080/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-3b-manual",
    "messages": [{"role": "user", "content": "Hello GPU worker!"}]
  }'
```

---

## 📋 NÄCHSTE SCHRITTE

### Priorität 1: Cluster Consistency (HEUTE)

1. ✅ **Dokumentation erstellt** (dieses Dokument)
2. ⏳ **Node Labels setzen** (GPU-Type, KubeAI Role)
3. ⏳ **.env.local bereinigen** (K3s-irrelevante Variablen entfernen)
4. ⏳ **KubeAI Models testen** (GPU Inference validieren)

### Priorität 2: Model Deployment (DIESE WOCHE)

1. **GPU Models deployen**:
   - `qwen2.5-7b` auf `codeai-fluxibriserver` (AMD GPU)
   - `qwen2.5-coder-7b` auf `codeai-fluxibriserver` (AMD GPU)
   - `deepseek-coder-6.7b` auf `codeai-fluxibriserver` (AMD GPU)

2. **CPU Models auf Pis**:
   - `qwen2.5-0.5b` auf `raspillm8850` (Control Plane, keep-warm)
   - `tinyllama-1.1b` auf `pi-worker-1` (scale-to-zero)

3. **ARM GPU Models** (Jetson):
   - `llava-7b` auf `codeaijetson-desktop` (Vision + CUDA)

### Priorität 3: Infrastructure as Code (NÄCHSTE WOCHE)

1. **Exportiere aktuelle KubeAI Config**:
```bash
kubectl get models -n kubeai-system -o yaml > deploy/k3s/kubeai-models-current-state.yaml
```

2. **Node Labels als IaC**:
```yaml
# deploy/k3s/node-labels.yaml
apiVersion: v1
kind: Node
metadata:
  name: codeai-fluxibriserver
  labels:
    gpu-type: amd-rx7900xt
    kubeai.org/role: llm-worker
    kubeai.org/device: vulkan-gpu
    workload-type: gpu-llm
```

3. **Drift Detection**:
- Script: `scripts/check_k3s_drift.sh`
- Prüft: Node Labels, Model Deployments, Resource Profiles

---

## 🔗 REFERENZEN

### Cluster Zugriff

- **K3s Master**: `ssh codeai@192.168.1.13` (raspillm8850)
- **LLM Worker**: `ssh codeai@192.168.1.215` (codeai-fluxibriserver) - **AKTUELLER STANDORT**
- **Pi Worker**: `ssh codeai@192.168.1.220` (pi-worker-1)
- **Jetson Worker**: `ssh codeai@192.168.1.155` (codeaijetson-desktop)

### KubeAI Endpoints

- **Gateway (Ingress)**: https://kubeai.fluxibri.lan
- **Gateway (Direct)**: `kubectl port-forward -n kubeai-system svc/kubeai 8080:80`

### Dokumentation

- **KubeAI Optimization**: `docs/how-to/deploy/KUBEAI_OPTIMIZATION_*.md` (5 Dateien)
- **Infrastructure Audit**: `INFRASTRUCTURE_AUDIT_2025_11_09.md`
- **Multi-Node Patterns**: `AGENTS.md` (K3s Multi-Node Deployment)

---

## 📝 CHANGELOG

**2025-11-12**: Initial Documentation
- Erfasst aktuelle K3s Cluster Topologie (4 Nodes)
- Identifiziert Rolle-Mismatch: codeai-fluxibriserver ist K3s Worker, nicht standalone
- Erkannt: .env.local enthält veraltete Docker Compose Config
- Empfohlen: .env.local bereinigen, KubeAI-native nutzen
- Dokumentiert: KubeAI Models laufen auf Control Plane + LLM Worker

---

**Status**: 🟡 **KONFIGURATION BENÖTIGT CLEANUP** - System läuft, aber .env.local muss angepasst werden

**Nächster Schritt**: .env.local auf codeai-fluxibriserver für K3s Worker-Rolle anpassen
