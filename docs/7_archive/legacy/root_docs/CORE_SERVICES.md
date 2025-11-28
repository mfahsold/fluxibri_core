# Fluxibri Core Services
**Stand**: 2025-11-28

## Übersicht

Fluxibri besteht aus mehreren Schichten von Services. Dieses Dokument definiert, was als "Core Service" gilt und wo diese im Repository organisiert sind.

## Service-Hierarchie

```
┌─────────────────────────────────────────────────────┐
│           End-User Applications                      │  products/
│  (Open WebUI, n8n, ComfyUI, SearXNG)                │  integrations/applications/
├─────────────────────────────────────────────────────┤
│           AI Infrastructure                          │
│  (KubeAI, vLLM, Model Management)                   │  integrations/backends/
├─────────────────────────────────────────────────────┤
│           Fluxibri Core Services ⭐                  │
│  (Orchestration, Energy Scheduler, Networking)      │  platform/ (intern)
├─────────────────────────────────────────────────────┤
│           Platform Services                          │
│  (Kubernetes, Monitoring, Storage, Networking)      │  infrastructure/
└─────────────────────────────────────────────────────┘
```

## ⭐ Fluxibri Core Services

### 1. Energy-aware Scheduler (USP!)
**Status**: ✅ Vorhanden (pkg/energy, pkg/scheduler)
**Zweck**: Intelligente Workload-Verteilung basierend auf Energieverfügbarkeit

**Komponenten**:
- `pkg/energy/` - Energy Monitoring & Prediction
- `pkg/scheduler/` - Kubernetes Scheduler Extension
- `pkg/metrics/energy.go` - Energy Metrics für Prometheus

**Migration-Ziel**: `products/energy-scheduler/core/`

**Integration**:
- Solaranlagen-Monitoring (SolarEdge, SMA, Fronius)
- Batterie-Management (Tesla Powerwall, etc.)
- Strompreis-APIs (EPEX, Awattar)
- Kubernetes Scheduler Hooks

### 2. Headscale Networking
**Status**: 🚀 Gerade deployed
**Zweck**: Selbst-gehostetes WireGuard-Mesh für sichere Service-Discovery

**Komponenten**:
- `infrastructure/kubernetes/headscale/` - K8s Deployment
- Tailscale-Client auf allen Nodes
- MagicDNS Integration

**Features**:
- Zero-Trust Network Access
- Subnet Routing (192.168.1.0/24)
- Remote Access ohne VPN-Config
- ACL-basierte Zugriffskontrolle

### 3. Service Orchestration
**Status**: ✅ Vorhanden (cmd/orchestrator, pkg/orchestrator)
**Zweck**: Zentrale Orchestrierung von AI-Workloads

**Komponenten**:
- `cmd/orchestrator/` - Orchestrator Service
- `pkg/orchestrator/` - Orchestration Logic
- gRPC API für Service-Kommunikation

**Features**:
- Workload-Routing zu KubeAI/vLLM
- Model-Selection & Load Balancing
- Energy-Aware Scheduling Integration
- Cascade Orchestration (micro → small → big)

### 4. Model Management
**Status**: ✅ Vorhanden (pkg/model, pkg/modelcatalog)
**Zweck**: Zentrales Management von AI-Modellen

**Komponenten**:
- `pkg/model/` - Model Abstractions
- `pkg/modelcatalog/` - Model Catalog & Discovery
- `pkg/modelpull/` - Model Download & Caching

**Features**:
- Model Registry
- Distributed Model Storage
- Model Versioning
- Auto-Download from HuggingFace

### 5. Monitoring & Observability
**Status**: ✅ Vorhanden (deploy/k3s/monitoring/)
**Zweck**: Cluster- und Service-Health Monitoring

**Komponenten**:
- Prometheus (Metrics Collection)
- Grafana (Visualization)
- Loki (Log Aggregation)
- AlertManager (Alerting)

**Integration**: `infrastructure/kubernetes/monitoring/`

### 6. API Gateway
**Status**: ✅ Vorhanden (cmd/api_server)
**Zweck**: OpenAI-kompatible API für Clients

**Komponenten**:
- `cmd/api_server/` - API Server
- `pkg/api/` - API Logic
- OpenAI-kompatible Endpoints

**Features**:
- `/v1/chat/completions`
- `/v1/models`
- `/v1/embeddings`
- `/v1/audio/transcriptions`

## 🔌 Integration Services

Diese Services sind wichtig, aber nicht "Core" - sie werden über `integrations/` verwaltet.

### KI-Anwendungen
| Service | Status | Location |
|---------|--------|----------|
| Open WebUI | ✅ Running | integrations/applications/open-webui/ |
| n8n | ✅ Running | integrations/applications/n8n/ |
| ComfyUI | ✅ Running | integrations/applications/comfyui/ |
| SearXNG | ✅ Running | integrations/applications/searxng/ |
| MCP Gateway | 🚧 Beta | integrations/applications/mcp-gateway/ |

### KI-Backends
| Backend | Status | Location |
|---------|--------|----------|
| KubeAI | ✅ Running | integrations/backends/kubeai/ |
| vLLM | ✅ Running | integrations/backends/vllm/ |
| Ollama | ⚠️ Optional | integrations/backends/ollama/ |
| Petals | 🧪 Experimental | integrations/backends/petals/ |

### Hardware-Support
| Hardware | Status | Location |
|----------|--------|----------|
| NVIDIA GPU | ✅ Active | integrations/hardware/nvidia/ |
| Axera NPU | 🚧 Beta | integrations/hardware/axera/ |
| Solar | 🔜 Planned | integrations/hardware/solar/ |
| Battery | 🔜 Planned | integrations/hardware/battery/ |

## 🏗️ Platform Services

Diese Services sind Kubernetes-Standard und werden über `infrastructure/` verwaltet.

### Basis-Infrastruktur
- **Kubernetes/K3s**: Container Orchestration
- **Traefik**: Ingress Controller
- **CoreDNS**: DNS Resolution
- **cert-manager**: Certificate Management
- **MetalLB/K3s ServiceLB**: Load Balancing

### Storage
- **local-path-provisioner**: Default Storage (K3s)
- **NFS/Ceph**: Shared Storage (optional)
- **MinIO**: Object Storage (für Modelle)

## 📁 Repository-Organisation

### Aktuelle Struktur (zu migrieren)
```
cmd/                    # All service binaries (mixed)
pkg/                    # All packages (mixed)
deploy/                 # Deployment configs (mixed)
```

### Ziel-Struktur
```
products/
├── energy-scheduler/          # ⭐ Core Service als Produkt
│   ├── core/                  # Von pkg/energy & pkg/scheduler
│   ├── integrations/          # Solar, Battery, Grid APIs
│   └── dashboards/            # Grafana Dashboards

platform/                      # 🔧 Interne Core Services
├── cmd/
│   ├── orchestrator/
│   ├── api_server/
│   └── model_server/
├── pkg/
│   ├── orchestrator/
│   ├── api/
│   ├── model/
│   └── ...

infrastructure/                # 🏗️ Platform Services
├── kubernetes/
│   ├── headscale/            # ✅ Neu erstellt
│   ├── monitoring/           # Von deploy/k3s/monitoring/
│   ├── storage/
│   └── networking/
├── compose/                   # Docker Compose für Dev
└── systemd/                   # Systemd Units

integrations/                  # 🔌 Externe Integrationen
├── applications/
│   ├── open-webui/
│   ├── n8n/
│   ├── comfyui/
│   └── searxng/
├── backends/
│   ├── kubeai/
│   ├── vllm/
│   └── ollama/
└── hardware/
    ├── nvidia/
    ├── axera/
    ├── solar/               # Für Energy Scheduler
    └── battery/             # Für Energy Scheduler
```

## 🚀 Migrations-Prioritäten

### Phase 1: Headscale (✅ Erledigt)
- [x] Deployment-Manifests erstellt
- [x] README & Dokumentation
- [ ] Deployment testen
- [ ] Nodes verbinden

### Phase 2: Energy Scheduler (Nächstes)
**Warum zuerst?** Das ist unser USP und braucht Solar-Integration!

1. **Code extrahieren**:
   ```bash
   # Von pkg/ nach products/
   mv pkg/energy products/energy-scheduler/core/energy
   mv pkg/scheduler products/energy-scheduler/core/scheduler
   ```

2. **Integrations vorbereiten**:
   ```bash
   mkdir -p integrations/hardware/solar/{solaredge,sma,fronius}
   mkdir -p integrations/hardware/battery/{tesla,lg,byd}
   ```

3. **Dokumentation**:
   - `products/energy-scheduler/README.md` (✅ Bereits erstellt)
   - Integration-Guides für Solar-Anlagen
   - API-Dokumentation

### Phase 3: Platform-Code organisieren
1. Orchestrator & API Server nach `platform/`
2. Shared Packages nach `platform/pkg/`
3. Imports anpassen

### Phase 4: Integrations dokumentieren
1. README für jede Integration erstellen
2. Deployment-Guides
3. Configuration-Templates

## 🎯 Nächste Schritte

**Heute/Diese Woche**:
1. ✅ Headscale deployen und testen
2. 🔜 Energy-Scheduler Code extrahieren
3. 🔜 Solar-Integration vorbereiten (passend zu deiner aktuellen Arbeit!)

**Nächste Woche**:
4. Platform-Code trennen
5. Integration-Docs erstellen
6. Self-Service Package komplettieren

## 📝 Offene Fragen

- [ ] Soll Energy-Scheduler Open Source bleiben oder proprietär?
  - **Konzept sagt**: "Einziger proprietärer Baustein"
  - **Aber**: "Kostenfrei für alle Fluxibri-Installationen"
  - → **Empfehlung**: Source-Available, aber mit eigener Lizenz

- [ ] Welche Solar-Anlage nutzt ihr?
  - SolarEdge?
  - SMA Sunny Boy?
  - Fronius?
  - → Bestimmt die erste Integration

- [ ] Batterie-System?
  - Tesla Powerwall?
  - LG Chem RESU?
  - BYD Battery-Box?
  - → Für Energy-Scheduling wichtig

## 🤝 Beitragen

Jeder Core Service sollte:
- [ ] README mit Zweck und Features haben
- [ ] API-Dokumentation (wenn exposed)
- [ ] Monitoring-Metriken exportieren
- [ ] Health-Checks implementieren
- [ ] Tests haben (Unit + Integration)
- [ ] Deployment-Manifests bereitstellen

Siehe [CONTRIBUTING.md](CONTRIBUTING.md) für Details.
