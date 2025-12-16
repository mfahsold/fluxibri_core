# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri enables organizations to run production-grade AI services **completely self-hosted** — no cloud dependencies, full GDPR compliance, and carbon-aware scheduling that aligns compute with renewable energy.

## 🌍 Vision

We're building the **future of responsible AI infrastructure** at the convergence of three critical trends:

1. **🇪🇺 Sovereign AI**: Europe's €200B push for data sovereignty (France's InvestAI, EU AI factories)
2. **🌱 Carbon-aware Computing**: Industry standard (Microsoft, Google, Meta) achieving 15-50% emissions reduction
3. **🧠 Reasoning-over-Size**: DeepSeek-R1 proves test-time compute scales better than model parameters

Fluxibri is the **only open-source platform** that combines energy-aware scheduling, self-hosted mesh networking (Headscale), and dual-tier inference (KubeAI production + Petals swarm) in a single integrated stack.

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
| 📡 Cluster Status | [deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) |

---

## 🚀 Quick Start (TL;DR)

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
cp .env.example .env && touch .env.local     # set KUBEAI_ENDPOINT, API keys
./scripts/quickstart.sh                      # smart rebuild
./fluxibri up --non-interactive              # start stack
curl -s http://localhost:8100/v1/models      # verify OpenAI proxy (KubeAI)
```

Need more detail? Jump to the [Complete Setup Guide](docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md).

---

## 📂 Repository Structure

```text
fluxibri_core/
├── cmd/                    # Service binaries (api_server, orchestrator, retriever, axera-worker)
├── pkg/                    # Core Go libraries (energy, scheduler, warpstore, config)
├── docs/                   # Documentation (Diátaxis framework)
│   ├── 1_tutorials/        # Learning-oriented guides
│   ├── 2_how-to/           # Task-oriented guides (deploy, ops, troubleshoot)
│   ├── 3_reference/        # API and config reference
│   ├── 4_explanation/      # Conceptual documentation
│   ├── 5_development/      # Developer guides, research
│   ├── 6_business/         # Business docs, product specs
│   └── 7_archive/          # Archived documentation
├── deploy/                 # Deployment configurations
│   ├── k3s/                # Kubernetes manifests (production)
│   ├── compose/            # Docker Compose (development)
│   └── helm/               # Helm charts
├── kubeai/                 # KubeAI fork (submodule)
├── products/               # Product-specific documentation
├── integrations/           # Third-party integration guides
├── scripts/                # Build, deploy, and utility scripts
└── infra/                  # Infrastructure (Dockerfiles, Ansible)
```

---

## 🧩 Architecture Snapshot

```text
Clients (Open WebUI, n8n, CLI) ──► API Server (8100)
                                   │
                                   ▼ gRPC
                            Orchestrator (9000)
                            │             │
                            │             └──► Petals Swarm (optional)
                            ▼
                 KubeAI Gateway (https://kubeai.fluxibri.lan/openai/v1)
                      ├─ Ollama models (GPU: AMD RX 7900 XTX, NVIDIA Jetson)
                      ├─ CPU models (Raspberry Pi 5, ARM64 workers)
                      └─ Axera NPU (edge inference)
```

**Supporting services**: Retriever (Warp-Core), Redis registry, Prometheus/Grafana, SearxNG search.

**Cluster nodes** (Dec 2025): Control plane (Pi 5), GPU worker (AMD 7900 XTX), Jetson worker, ARM64 workers.

---

## 📦 Deployment Options

### Local (Docker Compose)

- Use `./scripts/quickstart.sh` + `./fluxibri up`.
- Default stack: API server, orchestrator, retriever, Open WebUI, Redis.
- Redirects OpenAI traffic to the configured `KUBEAI_ENDPOINT`.

### Production (K3s + KubeAI)

- Follow [K3s Quick Reference](docs/2_how-to/deploy/KubeAI_Quick_Reference.md).
- Includes KubeAI operator, Traefik ingress, and Prometheus/Grafana.
- See [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) for current deployment status.

---

## ✅ Key Capabilities

### 🔐 Sovereignty & Compliance

- **100% Self-Hosted**: Zero SaaS dependencies, all data stays in your infrastructure
- **GDPR-Ready**: Built-in compliance, no US CLOUD Act exposure
- **Headscale Mesh VPN**: Self-hosted WireGuard control plane (zero trust networking)

### 🌱 Sustainability & Energy

- **Energy-aware Scheduler**: Proprietary workload optimization for solar/battery integration
- **Carbon Intensity APIs**: Real-time grid data (Electricity Maps, WattTime)
- **15-50% Emissions Reduction**: Proven by Microsoft/UBS carbon-aware computing research

### 🧠 Advanced Inference

- **Reasoning Model Support**: DeepSeek-R1, OpenAI o1-compatible test-time compute
- **Cascade Orchestration**: Micro → Small → Big → Reasoning tiers with automatic routing
- **Dual-Backend**: KubeAI (production stable) + Petals swarm (experimental, volunteer compute)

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
