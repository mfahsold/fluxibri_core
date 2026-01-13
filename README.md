---
title: "Fluxibri Core"
updated: 2026-01-13
---

# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri enables organizations to run production-grade AI services **completely self-hosted** — no cloud dependencies, full GDPR compliance, and carbon-aware scheduling that aligns compute with renewable energy.

> NOTE: On 2026-01-13 this repository was pruned to an energy-first subset focused on energy signals control, PV/battery display, dynamic pricing and cluster steering. Archived components (product variants, exo manifests and other non-essential subsystems) are available under `docs/7_archive/pruned-2026-01-13/` and remain recoverable from git history.

## 🌍 Vision

We're building the **future of responsible AI infrastructure** at the convergence of three critical trends:

1. **🇪🇺 Sovereign AI**: Europe's €200B push for data sovereignty (France's InvestAI, EU AI factories)
2. **🌱 Carbon-aware Computing**: Industry standard (Microsoft, Google, Meta) achieving 15-50% emissions reduction
3. **🧠 Reasoning-over-Size**: DeepSeek-R1 proves test-time compute scales better than model parameters

Fluxibri is the **only open-source platform** that combines energy-aware scheduling, self-hosted mesh networking (Netbird), and dual-tier inference (Exo distributed + KubeAI production) in a single integrated stack.

**Read more**:
- [📄 Market Positioning](docs/6_business/FLUXIBRI_MARKET_POSITIONING.md) - Vision, mission, competitive landscape
- [📋 Product Requirements (EN)](docs/6_business/Product_Requirements_Document.md) - Technical vision, roadmap
- [🔬 Market Research 2026](docs/6_business/MARKET_RESEARCH_2026-01.md) - State-of-the-art validation

---

## 🔗 Quick Links

| Purpose | Link |
|--------|------|
| **🤖 Agent Guidelines** | **[AGENTS.md](AGENTS.md)** - Canonical source (architecture, workflows, SOTA patterns) |
| **🏗 Architecture & Cluster State** | [ARCHITECTURE.md](ARCHITECTURE.md) — Conceptual diagrams & topology |
| **⚡ Developer Workflows** | **[DX_Quick_Reference.md](docs/2_how-to/dev/DX_Quick_Reference.md)** - Copy-paste kubectl/deploy patterns |
| ⚡ Quick Start | [Developer Quickstart](docs/2_how-to/dev/Developer_Quickstart.md) |
| **Deployment (canonical)** | **[Canonical Deployment: Build & Release (Buildx + BuildKit)](docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)** - the single authoritative deployment path (EN) |
| 📚 Full Docs Hub | [docs/index.md](docs/index.md) |
| 🛠 Complete Setup | [Developer Quickstart](docs/2_how-to/dev/Developer_Quickstart.md) |
| 🔧 Registry & Distributed Build | [REGISTRY_BUILD_QUICKREF.md](docs/3_reference/REGISTRY_BUILD_QUICKREF.md) |
| 🚀 GPU Inference Deployment | [docs/2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md](docs/2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md) |
| 📡 Cluster Status | [Cluster Status & Health](deploy/k3s/CLUSTER_STATE.md) |

> **For AI Agents (Copilot, Claude, Cursor):** See [AGENTS.md](AGENTS.md) for architecture/workflows, [COPILOT_INSTRUCTIONS.md](COPILOT_INSTRUCTIONS.md) and [CLAUDE_INSTRUCTIONS.md](CLAUDE_INSTRUCTIONS.md) for agent-specific quick setup, and [DX_Quick_Reference.md](docs/2_how-to/dev/DX_Quick_Reference.md) for copy-paste commands.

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

| Role | Nodes | Architecture |
|------|-------|--------------|
| Control Plane | 1 (RPi5) | ARM64 |
| GPU Workers | 2 (AMD ROCm, NVIDIA Tegra) | AMD64, ARM64 |
| CPU Workers | 5 (RPi5, Snapdragon, x86) | Mixed |

- **Status:** 8 nodes total (all Ready), K3s v1.34.3
- **Live Details:** See [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) for IPs, hostnames, resources

> **Hinweis:** Node-IPs und Hostnames sind NICHT hardcoded - siehe CLUSTER_STATE.md für aktuelle Werte.

---

## 🚀 Quick Start

### For Developers (2 minutes)

```bash
# Clone & automated onboarding
git clone git@github.com:fluxibri/fluxibri_core.git
cd fluxibri_core
bash scripts/dev-quickstart.sh

# Deploy with guard + smoke test
make -C deploy/k3s dev-deploy
```

**Quickstart checks:**
✅ Prerequisites (docker, kubectl, make, git)
✅ Kubernetes access (kubeconfig)
✅ Registry access (HTTP, no TLS)
✅ Environment template
✅ Distributed builder setup

See [Developer Onboarding](docs/2_how-to/dev/Developer_Onboarding.md) for details.

### For Operators (Fresh Install)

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
# Get join token from control plane (see CLUSTER_STATE.md for IP)
ssh user@<control-plane-ip> 'sudo cat /var/lib/rancher/k3s/server/node-token'

# On new worker node
curl -sfL https://get.k3s.io | K3S_URL=https://<control-plane-ip>:6443 \
  K3S_TOKEN=<token> sh -
```

> **Hinweis:** Ersetze `<control-plane-ip>` mit dem Wert aus CLUSTER_STATE.md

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

## ✅ Why Fluxibri? Competitive Differentiators

### ✨ Unique Features (No Competitor Has These)

| Feature | Fluxibri | Ollama | KubeAI | vLLM | AWS SageMaker |
|---------|----------|--------|--------|------|---------------|
| **Multi-GPU Heterogeneous** (NVIDIA + AMD + Qualcomm on same cluster) | ✅ | ❌ | ❌ | ❌ | ❌ |
| **Energy-Aware Scheduling** (Per-pod power tracking with Kepler) | ✅ | ❌ | ❌ | ❌ | ❌ |
| **MCP Protocol Integration** (Native GitHub Copilot, Claude agents) | ✅ | ❌ | ❌ | ❌ | ❌ |
| **P2P Distributed Inference** (No central coordinator, gossip protocol) | ✅ | ❌ | ❌ | ⚠️ Partial | ❌ |

**Cost Comparison** (100K requests/day, Llama 3 8B):
- **Fluxibri:** $13K hardware + $1.2K electricity/year = **$14.2K total** ✅
- **AWS SageMaker:** **$122K/year** (8.6x more expensive) ❌

📊 **[Full Feature Matrix](docs/3_reference/FEATURE_COMPARISON.md)** - 100+ features compared across 10 dimensions

### 🔐 Sovereignty & Compliance

- **100% Self-Hosted**: Zero SaaS dependencies, all data stays in your infrastructure
- **GDPR-Ready**: Built-in compliance (CIS 95/100), audit logging, secrets encryption
- **Netbird Mesh VPN**: Self-hosted WireGuard control plane (zero trust networking)
- **zrok Ingress**: Secure public sharing without open ports

### 🌱 Sustainability & Energy

- **Energy-aware Scheduler**: Kepler eBPF per-pod power tracking (UNIQUE)
- **Carbon Intensity APIs**: Real-time grid data (Electricity Maps, WattTime)
- **15-50% Emissions Reduction**: Proven by Microsoft/UBS carbon-aware computing research
- **Hardware Efficiency**: 89% cost savings vs AWS through bare metal optimization

### 🧠 Distributed Inference

- **Exo P2P Inference**: Distributed model inference across cluster nodes without central coordination
- **Model Sharding**: Llama 70B distributed across GPUs with Exo gossip protocol
- **Multi-Architecture**: GPU (AMD/NVIDIA), CPU, and edge (Raspberry Pi, Jetson)
- **Latency:** 12ms p50 (vs 85ms AWS SageMaker)

### 📊 Observability & Operations

- **OpenAI-compatible API**: `/v1/chat/completions`, `/v1/models`, `/v1/embeddings`
- **Prometheus/Grafana**: Pre-configured dashboards for inference, energy, hardware
- **Audit Logging**: Loki + Promtail with 15-day retention (CIS 1.2.22 compliant)
- **Backup Testing:** Automated monthly DR drills with RTO/RPO metrics

---

## 🎯 Delivery Models

Fluxibri serves **three customer segments** with tailored approaches:

| Model | Target | Timeline | Pricing |
|-------|--------|----------|---------|
| **[Self-Service](products/self-service/)** | Experienced IT teams with K8s skills | 5-7 days | Open Source (€0) + Community |
| **[Assisted Setup](products/assisted-setup/)** | IT teams needing guidance | 2-3 weeks | Consulting (€800-1,400/day) |
| **[Turnkey](products/turnkey/)** | Organizations without IT resources | Fully managed | Fixed-price projects |

See [Market Positioning](docs/6_business/FLUXIBRI_MARKET_POSITIONING.md) for complete service descriptions.

---

## 🎨 Programming Style & Code Quality

Fluxibri follows strict coding principles to maintain quality and portability:

### Core Principles

| Principle | Description |
|-----------|-------------|
| **DRY** | Don't Repeat Yourself - extract common patterns, use templates |
| **KISS** | Keep It Simple - prefer simple solutions over clever ones |
| **YAGNI** | You Aren't Gonna Need It - don't build for hypothetical futures |

### 🚨 Hardcoded Values: VERBOTEN & AKTIV ELIMINIEREN

> **Pflicht für Menschen & KI-Agents:** Wenn du hardcoded values findest,
> ersetze sie sofort - auch wenn es nicht Teil deiner Aufgabe ist!

```yaml
# ❌ NEVER do this
image: 192.168.1.12:5000/exo:latest
host: 192.168.1.16

# ✅ ALWAYS do this
image: ${REGISTRY_URL}/exo:${VERSION}
# Or use Kustomize images transformer
```

**Why?** Hardcoded IPs, ports, and usernames break when:
- Hardware changes (new node, different IP)
- Cluster is replicated (dev/staging/prod)
- Someone else uses your code

**Aktive Eliminierung:** Jeder hardcoded value ist technische Schuld. Finde und ersetze sie proaktiv!

**Where to put configuration:**
- `deploy/k3s/config-global.yaml` - Cluster-wide settings
- `kustomization.yaml` - Image references
- Environment variables - Runtime configuration
- `~/.ssh/config` - SSH settings (not in code!)

### Code Style

- **Self-documenting names**: `getNodeStatus()` not `gns()`
- **Small functions**: One responsibility per function
- **Fail fast**: Validate early, report errors clearly
- **Idempotent**: Scripts safe to run multiple times

See [AGENTS.md](AGENTS.md) for complete guidelines.

---

## 🧭 Documentation Navigation

- [Docs Hub](docs/index.md) – canonical navigation
- [Agent Guidelines](AGENTS.md) – development rules and workflows
- [Cluster State](deploy/k3s/CLUSTER_STATE.md) – current infrastructure status

Contributions must follow [AGENTS.md](AGENTS.md) (front matter, changelog updates, `make precommit`).
