---
title: "Infrastructure Audit & Consistency Report"
summary: Umfassende Analyse der aktuellen Infrastruktur und notwendige Updates für idempotenten Zustand
updated: 2025-11-09
---

# Infrastructure Audit & Consistency Report

**Datum**: 2025-11-09  
**Autor**: AI Assistant  
**Status**: 🔴 DRINGENDE UPDATES ERFORDERLICH

---

## 🎯 EXECUTIVE SUMMARY

**Ziel**: Idempotente Infrastructure as Code (IaC) Umgebung mit konsistenter Dokumentation

**Aktuelle Situation**:
- ✅ **KubeAI Optimierungen** vollständig implementiert (Phase 1-3, 8 Models)
- ⚠️ **Dokumentation** enthält veraltete IP-Referenzen (192.168.2.x)
- ⚠️ **Config Files** teilweise inkonsistent zwischen .env und .env.local
- ⚠️ **IaC Manifests** nicht vollständig für reproduzierbare Deployments

**Dringende TODOs**:
1. 🔴 IP-Migration in Dokumentation (192.168.2.x → 192.168.1.x)
2. 🔴 .env/.env.local DRY-Prinzip durchsetzen
3. 🔴 IaC Manifests für KubeAI + Prometheus komplettieren
4. 🟡 Deployment Scripts idempotent machen
5. 🟡 Drift Detection implementieren

---

## 📡 1. AKTUELLE INFRASTRUKTUR (IST-ZUSTAND)

### Hardware Topology

| Node                      | Rolle           | IP              | Hardware               | Services                                |
| ------------------------- | --------------- | --------------- | ---------------------- | --------------------------------------- |
| **codeai-FluxibriServer** | K3s Coordinator | `192.168.1.13`  | Raspberry Pi 5 (8GB)   | K3s Master, KubeAI, Prometheus, Grafana |
| **codeai-laptop**         | K3s Worker      | `192.168.1.215` | AMD Ryzen + RX 7900 XT | KubeAI vLLM Models (GPU)                |

### Service Endpoints

| Service          | URL                         | Port  | Zugriff                        |
| ---------------- | --------------------------- | ----- | ------------------------------ |
| **Grafana**      | http://192.168.1.13:30090   | 30090 | NodePort (admin/Ham2025c0deA1) |
| **Prometheus**   | http://192.168.1.13:30900   | 30900 | NodePort                       |
| **KubeAI API**   | https://kubeai.fluxibri.lan | 443   | Ingress (TLS)                  |
| **Alertmanager** | -                           | 30903 | NodePort                       |

### Deployed Models (KubeAI)

| Model                 | Engine | Replicas | Backend | Optimierung                 |
| --------------------- | ------ | -------- | ------- | --------------------------- |
| qwen2-5-0-5b-cpu      | vLLM   | 0-3      | CPU     | PrefixHash, max-num-seqs=16 |
| tinyllama-1-1b-cpu    | vLLM   | 0-3      | CPU     | PrefixHash, max-num-seqs=32 |
| llama3-2-3b           | Ollama | 1-2      | CPU     | Autoscaling, keep-warm      |
| qwen2-5-coder-7b      | Ollama | 1-2      | CPU     | Autoscaling, keep-warm      |
| deepseek-coder-6-7b   | Ollama | 0-2      | CPU     | Autoscaling, scale-to-zero  |
| qwen2-5-0-5b-ollama   | Ollama | 1-2      | CPU     | Autoscaling, keep-warm      |
| tinyllama-1-1b-ollama | Ollama | 0-2      | CPU     | Autoscaling, scale-to-zero  |
| qwen2-5-7b            | Ollama | 0-1      | GPU     | Autoscaling, GPU-tier       |

---

## 🗂️ 2. KONFIGURATIONSDATEIEN-ANALYSE

### Vorhandene Config Files

```
.env           (66KB)  - Production Defaults (tracked)
.env.example   (66KB)  - Template für Onboarding (tracked)
.env.local     (2.7KB) - Local Overrides (gitignored) ✅
```

### .env.local - Aktuelle Variablen (IST)

```bash
# Hardware-spezifisch (Laptop Worker)
REGISTRY=localhost:5000
HF_TOKEN=hf_***
HUGGINGFACE_TOKEN=hf_***

# K3s Coordinator Connections
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.1.13:6379/0
ORCHESTRATOR_ADDR=192.168.1.13:9000
RETRIEVER_ADDR=192.168.1.13:9001
EMBED_GRPC_ADDR=192.168.1.13:8125

# Worker Advertising (Laptop)
WORKER_SMALL_ADDR=192.168.1.215:8082
WORKER_BIG_ADDR=192.168.1.215:8083

# TLS Certificates
GRPC_CERT_FILE=/home/codeai/fluxibri_core/certs/worker.crt
GRPC_KEY_FILE=/home/codeai/fluxibri_core/certs/worker.key
GRPC_CA_FILE=/home/codeai/fluxibri_core/certs/ca.crt
```

### ⚠️ Probleme & Inkonsistenzen

**Problem 1: Duplicate/Conflicting Variables**
- ❌ `REGISTRY=localhost:5000` (sollte `192.168.1.13:5000` sein für multi-node)
- ❌ `WORKER_SMALL_ENABLED=1` in .env.local (sollte nur in .env sein)
- ❌ TLS Pfade hardcoded (sollten relativ sein: `./certs/`)

**Problem 2: Missing Variables für KubeAI**
- ❌ Keine `KUBEAI_ENDPOINT` Variable
- ❌ Keine `PROMETHEUS_ENDPOINT` Variable
- ❌ Keine `GRAFANA_ENDPOINT` Variable

**Problem 3: Deprecated Variables**
- ⚠️ `OLLAMA_CODING_MODEL` nicht in .env.local (sollte für Cline dokumentiert sein)

---

## 📚 3. DOKUMENTATIONS-INKONSISTENZEN

### IP-Migration erforderlich

**Alte IPs (192.168.2.x) in Dokumentation**: **50+ Vorkommen gefunden!**

**Betroffene Dateien** (Legacy, können archiviert werden):
```
docs/general/archive/legacy/MULTINODE_COMPLETION_STATUS.md
docs/general/archive/legacy/deployment/MULTINODE_LOCAL_NETWORK_GUIDE.md
docs/general/archive/legacy/deployment/MULTINODE_COMPLETION_STATUS.md
```

**Status**: ✅ **Bereits im Archive-Ordner** - keine Aktion nötig (Legacy-Docs)

**Neue IPs (192.168.1.13) in Dokumentation**: **36 Vorkommen gefunden**

**Prüfung erforderlich**:
```bash
# Suche nach neuen IPs in aktiver Dokumentation
grep -r "192\.168\.1\.13" docs/how-to/ docs/technical/ 2>/dev/null
```

### Deployment Guides - Update erforderlich

**Aktive Deployment Guides** (müssen aktualisiert werden):

1. **docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md**
   - Status: ⚠️ Enthält noch alte Konzepte (Docker Compose Multi-Node)
   - Aktion: Update auf K3s Multi-Node Pattern

2. **docs/how-to/deploy/KubeAI_Quick_Reference.md**
   - Status: ✅ Aktuell mit neuen IPs
   - Aktion: Erweitern mit Prometheus/Grafana Endpoints

3. **docs/how-to/deploy/KubeAI_CPU_Worker_Setup.md**
   - Status: ⚠️ Prüfung erforderlich
   - Aktion: Update mit aktuellen Worker-IPs

---

## 🏗️ 4. INFRASTRUCTURE AS CODE - GAPS

### Was ist bereits vorhanden?

✅ **KubeAI Manifests** (deploy/k3s/):
```
kubeai-ollama-models.yaml          - Ollama Models (ARM64)
kubeai-cpu-models.yaml             - vLLM Models (x86_64)
kubeai-resource-profiles-enhanced.yaml  - Resource Profiles ✅ NEU
vllm-podmonitor.yaml               - Prometheus Scraping ✅ NEU
kubeai-prometheus-rules.yaml       - Alerting Rules ✅ NEU
vllm-grafana-dashboard.json        - Grafana Dashboard ✅ NEU
```

✅ **Helm Values** (deploy/k3s/):
```
kubeai-values-cpu-x86.yaml         - CPU Worker Configuration
```

### ❌ Was fehlt?

**1. Prometheus Stack IaC** (derzeit nur manuell deployed):
```bash
# Aktuell:
helm install prometheus prometheus-community/kube-prometheus-stack \
  --namespace prometheus --create-namespace \
  --set prometheus.service.type=NodePort \
  --set prometheus.service.nodePort=30900 \
  --set grafana.service.type=NodePort \
  --set grafana.service.nodePort=30090 \
  --set alertmanager.service.type=NodePort \
  --set alertmanager.service.nodePort=30903

# FEHLT: deploy/k3s/prometheus-stack-values.yaml
```

**2. TLS Certificate Generation IaC** (derzeit nur Script):
```bash
# Aktuell: ./scripts/setup_tls.sh --hosts "..."
# FEHLT: Cert-Manager Integration oder K8s Secrets Manifest
```

**3. KubeAI Optimization Config Backup** (aktuelle Konfiguration nicht im Git):
```bash
# Aktuell: kubectl apply -f ... (manuelle Patches)
# FEHLT: Komplette Model Manifests mit allen Optimierungen
```

**4. Network Policy / Ingress Config**:
```bash
# FEHLT: Ingress-Manifest für kubeai.fluxibri.lan
# FEHLT: Network Policies für Service-Isolation
```

---

## 🔴 5. DRINGENDE TODOS - PRIORISIERT

### Phase 1: Konfiguration standardisieren (🔴 CRITICAL - 30 min)

**1.1 .env.local bereinigen**
```bash
# ENTFERNEN (sind bereits in .env):
WORKER_SMALL_ENABLED=1
WORKER_BIG_ENABLED=1
WORKER_SMALL_HEALTH_PORT=8082
WORKER_BIG_HEALTH_PORT=8083
GGML_USE_VULKAN=1

# KORRIGIEREN:
REGISTRY=192.168.1.13:5000  # (nicht localhost für multi-node!)

# HINZUFÜGEN:
# KubeAI Integration
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan
OLLAMA_CODING_MODEL=command-r:35b-instruct  # Für Cline (Ref: Model_Name_Mapping.md)

# Observability
PROMETHEUS_ENDPOINT=http://192.168.1.13:30900
GRAFANA_ENDPOINT=http://192.168.1.13:30090
```

**1.2 .env.example aktualisieren**
```bash
# Neue Variablen hinzufügen mit Kommentaren:
# KubeAI Endpoint for model inference
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan

# Prometheus/Grafana for observability
PROMETHEUS_ENDPOINT=http://192.168.1.13:30900
GRAFANA_ENDPOINT=http://192.168.1.13:30090
```

### Phase 2: Infrastructure as Code komplettieren (🔴 CRITICAL - 45 min)

**2.1 Prometheus Stack Helm Values erstellen**
```bash
# Erstelle: deploy/k3s/prometheus-stack-values.yaml
# Dokumentiere: docs/how-to/deploy/Prometheus_Stack_Deployment.md
```

**2.2 KubeAI Model Manifests mit Optimierungen exportieren**
```bash
# Exportiere aktuelle Konfiguration:
kubectl get models -n kubeai-system -o yaml > deploy/k3s/kubeai-models-optimized.yaml

# Dokumentiere Änderungen:
# - PrefixHash LoadBalancing Strategy
# - Workload-specific Autoscaling
# - vLLM Args (max-num-seqs, max-model-len)
# - Multi-Tenancy Labels
```

**2.3 Ingress Manifest für KubeAI erstellen**
```bash
# Erstelle: deploy/k3s/kubeai-ingress.yaml
# Domain: kubeai.fluxibri.lan
# TLS: cert-manager oder manual secret
```

### Phase 3: Dokumentation synchronisieren (🟡 HIGH - 60 min)

**3.1 Deployment Guides aktualisieren**

Dateien zu updaten:
```
docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md
  - Update: Docker Compose → K3s Multi-Node Pattern
  - Update: IPs (192.168.2.x → 192.168.1.x) falls vorhanden
  - Hinzufügen: KubeAI Deployment Steps

docs/how-to/deploy/KubeAI_Quick_Reference.md
  - Erweitern: Prometheus/Grafana Endpoints
  - Hinzufügen: PrefixHash Load Balancing Testing
  - Hinzufügen: Observability Stack Access

docs/how-to/deploy/KubeAI_CPU_Worker_Setup.md
  - Update: Worker IPs (192.168.1.215)
  - Erweitern: GPU Worker Configuration
```

**3.2 Architecture Documentation aktualisieren**

Erstellen:
```
docs/technical/architecture/Current_Infrastructure_Topology.md
  - Hardware Layout (Pi5 Coordinator, Laptop Worker)
  - Network Diagram (IPs, Ports, Services)
  - Service Dependencies (KubeAI → Prometheus → Grafana)
  - Data Flow (Ingress → KubeAI → vLLM/Ollama)
```

**3.3 Configuration Management Guide**

Erstellen:
```
docs/technical/guides/Configuration_Management.md
  - .env vs .env.local vs K8s ConfigMaps
  - DRY Principles (Single Source of Truth)
  - Precedence Hierarchy
  - Secret Management (Sealed Secrets, SOPS)
```

### Phase 4: Idempotenz & Testing (🟡 MEDIUM - 30 min)

**4.1 Drift Detection Script**
```bash
# Erstelle: scripts/check_infrastructure_drift.sh
# - Vergleiche deployed vs. git manifests
# - Prüfe .env.local vs. expected patterns
# - Warne bei IP-Inkonsistenzen
```

**4.2 Deployment Reproduzierbarkeit testen**
```bash
# Test: Fresh K3s Cluster Setup
# 1. Backup current state
# 2. Deploy from scratch using only git + scripts
# 3. Verify all services come up
# 4. Compare with backup state
```

---

## 📋 6. CHECKLISTE FÜR IDEMPOTENTE UMGEBUNG

### Konfiguration

- [ ] `.env.local` bereinigt (keine Duplikate, korrekte REGISTRY)
- [ ] `.env.example` mit allen neuen Variablen aktualisiert
- [ ] KubeAI/Prometheus/Grafana Endpoints dokumentiert
- [ ] Secrets externalisiert (nicht in git)

### Infrastructure as Code

- [ ] Prometheus Stack Helm Values in git (`prometheus-stack-values.yaml`)
- [ ] KubeAI Models mit Optimierungen exportiert (`kubeai-models-optimized.yaml`)
- [ ] Ingress Manifest für kubeai.fluxibri.lan erstellt
- [ ] Network Policies definiert (optional)
- [ ] TLS Cert-Manager Integration (oder Secret Manifests)

### Dokumentation

- [ ] Deployment Guides auf K3s Pattern aktualisiert
- [ ] IP-Referenzen konsistent (192.168.1.x)
- [ ] Architecture Topology dokumentiert (neue Datei)
- [ ] Configuration Management Guide erstellt
- [ ] Troubleshooting Guides erweitert (Prometheus/Grafana/KubeAI)

### Testing & Validation

- [ ] Drift Detection Script erstellt
- [ ] Fresh Deployment getestet (reproduzierbar)
- [ ] Health Checks automatisiert (K8s Readiness Probes)
- [ ] Backup/Restore Prozedur dokumentiert

---

## 🎯 7. ERWARTETE ERGEBNISSE

Nach Abschluss aller Updates:

✅ **Konfiguration**:
- Alle Environment Variables in `.env.example` dokumentiert
- `.env.local` enthält NUR host-specific overrides (IPs, Pfade)
- Keine Duplikate, keine Deprecated Variables

✅ **Infrastructure as Code**:
- Komplettes K3s Cluster aus git reproduzierbar deploybar
- Helm Values versioniert und dokumentiert
- Model Configurations in git (keine manuellen kubectl apply)

✅ **Dokumentation**:
- Konsistente IP-Referenzen (192.168.1.x)
- Alle Deployment-Patterns dokumentiert (K3s, nicht Docker Compose)
- Troubleshooting Guides komplett (Logs, Metrics, Alerts)

✅ **Operational Excellence**:
- Drift Detection wöchentlich automatisiert
- Health Monitoring über Prometheus Alerts
- Backup Strategy definiert und getestet

---

## 📊 8. ZEITPLAN & RESSOURCEN

### Empfohlene Reihenfolge

**Woche 1** (🔴 Critical):
- Tag 1-2: Phase 1 (Konfiguration standardisieren)
- Tag 3-4: Phase 2 (IaC komplettieren)
- Tag 5: Testing & Validation

**Woche 2** (🟡 High Priority):
- Tag 1-3: Phase 3 (Dokumentation synchronisieren)
- Tag 4-5: Phase 4 (Idempotenz testen)

### Benötigte Skills

- ✅ K8s/K3s Administration (vorhanden)
- ✅ Helm Charts (vorhanden)
- ✅ Bash Scripting (vorhanden)
- ⚠️ Cert-Manager (optional, nice-to-have)
- ⚠️ GitOps (Flux/ArgoCD) (optional, nice-to-have)

---

## 🔗 9. REFERENZEN

### Aktuelle Dokumentation (GUT)

- ✅ `KUBEAI_OPTIMIZATION_RECOMMENDATIONS.md` - Best Practices
- ✅ `KUBEAI_OPTIMIZATION_IMPLEMENTATION_SUMMARY.md` - Step-by-Step
- ✅ `KUBEAI_OPTIMIZATION_QUICK_REFERENCE.md` - Testing Commands
- ✅ `KUBEAI_OPTIMIZATION_VERIFICATION_REPORT.md` - Validation Results
- ✅ `KUBEAI_OPTIMIZATION_FINAL_SUMMARY.md` - Complete Overview

### Zu aktualisierende Dokumentation

- ⚠️ `docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md` (Docker → K3s)
- ⚠️ `docs/how-to/deploy/KubeAI_Quick_Reference.md` (Prometheus/Grafana)
- ⚠️ `docs/how-to/deploy/KubeAI_CPU_Worker_Setup.md` (IPs)

### Zu erstellende Dokumentation

- 🆕 `docs/technical/architecture/Current_Infrastructure_Topology.md`
- 🆕 `docs/technical/guides/Configuration_Management.md`
- 🆕 `docs/how-to/deploy/Prometheus_Stack_Deployment.md`

---

## 📝 CHANGELOG

**2025-11-09**: Initial Audit
- Erfasst aktuelle Infrastruktur (K3s, KubeAI, Prometheus)
- Identifiziert 50+ alte IP-Referenzen (bereits im Archive)
- Definiert 6 Phasen für idempotente Umgebung
- Priorisiert TODOs (Critical: Config/IaC, High: Docs, Medium: Testing)

---

**Status**: 🔴 **AUDIT ABGESCHLOSSEN - UMSETZUNG ERFORDERLICH**

**Nächster Schritt**: Phase 1 starten - `.env.local` bereinigen und `.env.example` aktualisieren
