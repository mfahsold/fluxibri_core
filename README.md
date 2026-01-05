# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri enables organizations to run production-grade AI services **completely self-hosted** — no cloud dependencies, full GDPR compliance, and carbon-aware scheduling that aligns compute with renewable energy.

## 🌍 Vision

We're building the **future of responsible AI infrastructure** at the convergence of three critical trends:

1. **🇪🇺 Sovereign AI**: Europe's €200B push for data sovereignty (France's InvestAI, EU AI factories)
2. **🌱 Carbon-aware Computing**: Industry standard (Microsoft, Google, Meta) achieving 15-50% emissions reduction
3. **🧠 Reasoning-over-Size**: DeepSeek-R1 proves test-time compute scales better than model parameters

Fluxibri is the **only open-source platform** that combines energy-aware scheduling, self-hosted mesh networking (Netbird), and dual-tier inference (Exo distributed + KubeAI production) in a single integrated stack.

**Read more**:
- [📄 Business Concept (DE)](docs/6_business/Fluxibri_Concept.md) - Vision, mission, market positioning
- [📋 Product Requirements (EN)](docs/6_business/Product_Requirements_Document.md) - Technical vision, roadmap
- [🔬 Research Summary 2025](docs/5_development/RESEARCH_SUMMARY_2025.md) - State-of-the-art validation

---

## 🔗 Quick Links

| Purpose | Link |
|--------|------|
| ⚡ Quick Start | [docs/1_tutorials/quickstart_tldr.md](docs/1_tutorials/quickstart_tldr.md) |
| 📚 Full Docs Hub | [docs/index.md](docs/index.md) |
| 🛠 Complete Setup | [docs/2_how-to/quickstart/](docs/2_how-to/quickstart/) |
| 📡 Cluster Status | [OPTIMIZATION_COMPLETE_SUMMARY.md](OPTIMIZATION_COMPLETE_SUMMARY.md) |
| 🔧 Cluster Rules | [AGENTS.md](AGENTS.md) |

---

## 🧩 Architecture Snapshot

```text
Clients (Open WebUI, n8n, CLI) ──► Exo API (ClusterIP)
                                   │
                                   ▼
                            Exo Distributed Inference
                            (P2P Ring across nodes)
                                   │
                                   ▼
                 Models (Llama 3.2, Mistral) on GPU/CPU/NPU
```

**Supporting services**: Retriever (LanceDB), Kepler (Energy Monitoring), Netbird (Mesh Network), zrok (Public Ingress).

**Cluster nodes** (Jan 2026 - HEALTHY): 
- 1 Control Plane (Pi 5, 192.168.1.12) 
- 6 Workers: x86 Desktop, x86 Laptop, x86-64 Desktop, GPU Station, Pi 5, Jetson Orin
- **Status:** All 7 nodes Ready, optimized for bare metal, essential services only (~60 pods)
- **Disk:** Peak 70% (Node 37), others <30% | **Memory:** 4.3GB cluster-wide | **CPU:** 38% baseline (expected)
- **Performance:** No critical bottlenecks identified, 248GB freed during optimization

---

## 🚀 Quick Start (Automated Bootstrap)

**Fresh installation** (installs K3s + full v2 stack):

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# One-command installation (control plane + apps)
sudo make bootstrap-cluster
```

**Existing K3s cluster** (deploy apps only):

```bash
make deploy-core      # Networking, monitoring, storage
make deploy-exo       # Inference stack
make deploy-kepler    # Energy monitoring
```

**Add worker nodes**:

```bash
# Use join command from control plane output
SERVER_URL=https://192.168.1.12:6443 \
TOKEN=K10abc...xyz \
sudo make bootstrap-worker
```

**What gets deployed**:
- ✅ **Exo** - Distributed P2P inference (DaemonSet across nodes)
- ✅ **Open WebUI** - Chat interface
- ✅ **n8n** - Workflow automation
- ✅ **Monitoring** - Prometheus & Grafana
- ✅ **Kepler** - Energy monitoring per pod
- ✅ **Netbird** - Private mesh network

See [Agent Guidelines](AGENTS.md) for full deployment details.

---

## 📦 Deployment Architecture

### Production (K3s + Exo) - Recommended

**v2 Stack** - Modern distributed inference on K3s:
- **Exo** for distributed P2P inference (replaces legacy llama.cpp workers)
- **Kustomize** for declarative K8s manifests
- **Traefik** ingress with automatic TLS
- **Prometheus/Grafana** monitoring
- See [K3s Deployment Guide](deploy/k3s/README.md) and [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)

### Local Development (Docker Compose)

Lightweight local stack for development:
- Docker Compose configs in `deploy/compose/`
- Suitable for testing and development
- Production deployments should use K3s

---

## ✅ Key Capabilities

### 🔐 Sovereignty & Compliance

- **100% Self-Hosted**: Zero SaaS dependencies, all data stays in your infrastructure
- **GDPR-Ready**: Built-in compliance, no US CLOUD Act exposure
- **Netbird Mesh VPN**: Self-hosted WireGuard control plane (zero trust networking)
- **zrok Ingress**: Secure public sharing without open ports

### 🌱 Sustainability & Energy

- **Energy-aware Scheduler**: Proprietary workload optimization for solar/battery integration
- **Carbon Intensity APIs**: Real-time grid data (Electricity Maps, WattTime)
- **15-50% Emissions Reduction**: Proven by Microsoft/UBS carbon-aware computing research

### 🧠 Distributed Inference

- **Exo P2P Inference**: Distributed model inference across cluster nodes without central coordination
- **Model Support**: Llama 3.2, Mistral, Qwen, and other popular open models
- **Multi-Architecture**: GPU (AMD/NVIDIA), CPU, and NPU (Axera) support
- **Automatic Load Balancing**: Work distributed across available nodes via P2P ring

### 📚 Modern RAG

- **Warp-Core Vector Store**: MP4-encoded embeddings, √N context tree, GPU decompression
- **Contextual Retrieval Ready**: Upgrade path to Anthropic's 67% accuracy improvement
- **Hybrid Search**: Dense (vector) + Sparse (BM25) retrieval (roadmap)

### 📊 Observability & Operations

- **OpenAI-compatible API**: `/v1/chat/completions`, `/v1/models`, `/v1/embeddings`, `/v1/audio/transcriptions`
- **Prometheus/Grafana**: Pre-configured dashboards for inference, energy, hardware
- **TUI/CLI Tooling**: Interactive terminal UI + scriptable CLI (`./fluxibri`)

---

## 🎯 Delivery Models

Fluxibri serves **three customer segments** with tailored approaches:

| Model | Target | Timeline | Pricing |
|-------|--------|----------|---------|
| **[Self-Service](products/self-service/)** | Experienced IT teams with K8s skills | 5-7 days | Open Source (€0) + Community |
| **[Assisted Setup](products/assisted-setup/)** | IT teams needing guidance | 2-3 weeks | Consulting (€800-1,400/day) |
| **[Turnkey](products/turnkey/)** | Organizations without IT resources | Fully managed | Fixed-price projects |

See [Business Concept](docs/6_business/Fluxibri_Concept.md) for complete service descriptions.

---

## 🧭 Documentation Navigation

- [Docs Hub](docs/index.md) – canonical navigation
- [Agent Guidelines](AGENTS.md) – development rules and workflows
- [Cluster State](deploy/k3s/CLUSTER_STATE.md) – current infrastructure status

Contributions must follow [AGENTS.md](AGENTS.md) (front matter, changelog updates, `make precommit`).
