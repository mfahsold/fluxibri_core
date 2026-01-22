---
title: "Fluxibri Core"
updated: 2026-01-19
---

# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri enables organizations to run production-grade AI services **completely self-hosted** — no cloud dependencies, full GDPR compliance, and carbon-aware scheduling that aligns compute with renewable energy.

## 🌍 Vision

We're building the **future of responsible AI infrastructure** at the convergence of three critical trends:

1. **🇪🇺 Sovereign AI**: Europe's €200B push for data sovereignty (France's InvestAI, EU AI factories)
2. **🌱 Carbon-aware Computing**: Industry standard (Microsoft, Google, Meta) achieving 15-50% emissions reduction
3. **🧠 Reasoning-over-Size**: DeepSeek-R1 proves test-time compute scales better than model parameters

Fluxibri is the **only open-source platform** that combines energy-aware scheduling, self-hosted mesh networking (Netbird), and multi-architecture distributed inference (llama.cpp) in a single integrated stack.

**Read more**:
- [📋 Product Requirements](docs/6_business/Product_Requirements_Document.md) - Technical vision, architecture, and roadmap
- [📄 Technical Specifications](docs/6_business/PRD_Appendix_Technical_Specifications.md) - Detailed technical requirements

---

## 🔗 Quick Links

| Purpose | Link |
|--------|------|
| **🤖 Agent Guidelines** | **[AGENTS.md](AGENTS.md)** - Canonical source (architecture, workflows, SOTA patterns) |
| **🏗 Architecture & Cluster State** | [ARCHITECTURE.md](ARCHITECTURE.md) — Conceptual diagrams & topology |
| **⚡ Developer One-Stop Guide** | **[Developer_One_Stop_Guide.md](docs/2_how-to/dev/Developer_One_Stop_Guide.md)** - The only guide you need for building/deploying. |
| ⚡ Quick Start | [Developer_One_Stop_Guide.md](docs/2_how-to/dev/Developer_One_Stop_Guide.md) |
| **Deployment (canonical)** | **[Local_CI_Registry_Concept.md](docs/4_explanation/Local_CI_Registry_Concept.md)** - Why we use Local Registry + Tekton. |
| 📚 Full Docs Hub | [docs/index.md](docs/index.md) |
|  Cluster Status | [Cluster Status & Health](deploy/k3s/CLUSTER_STATE.md) |

> **For AI Agents (Copilot, Claude, Cursor):** See [AGENTS.md](AGENTS.md) for architecture/workflows, [COPILOT_INSTRUCTIONS.md](COPILOT_INSTRUCTIONS.md) and [CLAUDE_INSTRUCTIONS.md](CLAUDE_INSTRUCTIONS.md) for agent-specific quick setup, and [Developer_One_Stop_Guide.md](docs/2_how-to/dev/Developer_One_Stop_Guide.md) for copy-paste commands.

---

## 🧩 Architecture Snapshot

```text
Clients (Open WebUI, n8n, CLI, curl) ──► llama.cpp Server (ClusterIP)
                                              │
                                              ▼
                                   llama.cpp Distributed Inference
                                   (Server + RPC Workers)
                                              │
                                              ▼
                      Models (Llama 3.2, Mistral, Mixtral) on GPU/CPU
```

**LLM Inference Stack:**
- **llama.cpp Server** - OpenAI-kompatible API (Deployment)
- **llama.cpp Workers** - RPC-basierte verteilte Tensor-Berechnung (DaemonSet auf GPU-Nodes)
- **Multi-arch Images** - amd64 + arm64 via Docker Buildx Bake

**Supporting services**: Kepler (Energy Monitoring), Netbird (Mesh Network), zrok (Public Ingress).

**Cluster nodes** (Jan 2026 - HEALTHY):

| Role | Hostname | Architecture | GPU/Beschleuniger |
|------|----------|--------------|-------------------|
| Control Plane | raspillm8850 | ARM64 | - |
| GPU Worker | codeai | AMD64 | AMD RX 7900 XTX (ROCm) |
| GPU Worker | codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin (CUDA) |
| Worker | codeai-fluxibriserver | AMD64 | - |
| Worker | codeai-esprimo-q958 | AMD64 | - |
| Worker | codeai-worker-amd64 | AMD64 | - |
| Worker | codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite |
| Worker | pi-worker-1 | ARM64 | - |

- **Status:** 8 nodes total (all Ready), K3s v1.34.3
- **Storage:** codeai: /var/lib/rancher/k3s/storage -> /mnt/local-ssd1/k3s-storage (2TB SSD)
- **Live Details:** See [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) for IPs, hostnames, resources

> **Note:** Node IPs and hostnames are not hardcoded - see CLUSTER_STATE.md for current values.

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

### Developer stabilization & reproducible SLOs (new)

When a dev deployment flaps or you need reproducible SLO artifacts, use the idempotent helper:

```bash
# mirror critical images, apply DEV overlay, run smoke and collect artifacts
make dev-stabilize
# or run directly
./scripts/ci/dev-stabilize.sh --output ./artifacts/dev-stabilize-$(date -u +%Y%m%dT%H%M%SZ)
```

Where to find artifacts:
- `docs/for-montage-ai/artifacts/` — example smoke artifacts
- `artifacts/dev-stabilize-*` — per-run artifacts (timings, PromQL snapshots, pod logs)

Removing the DEV-only amd64 pin:
- The DEV pin is temporary and guarded by CI. When the app publishes a multi-arch manifest, remove the pin with the guarded patch: `deploy/k3s/overlays/dev/patches/remove-montage-pin.yaml` (we provide a draft PR and an automated guard to prevent accidental removals).

---

## Infrastructure maintenance & automated checks 🔧

We added an opt‑in infra health CronJob and a set of ops scripts to make routine checks reproducible and scriptable. The checks are non‑destructive and safe to enable in production clusters.

Quick operator commands

- Registry NodePort check (host):
  - `./scripts/ops/check-registry-nodeport.sh 127.0.0.1:30500`
- svclb scheduling / hostPort collisions:
  - `./scripts/ops/check-svclb-scheduling.sh`
- Enable lightweight in‑cluster periodic checks (opt‑in):
  - `kubectl -k deploy/k3s/iac/cronjobs/` (see `infra-healthcheck.yaml`)

Automation notes
- `deploy/k3s/iac/cronjobs/infra-healthcheck.yaml` is **disabled by default** (annotation `fluxibri.ai/infra-healthcheck-enabled: "false"`).
- The CronJob writes a snapshot to `ConfigMap/infra-healthcheck-status` in `kube-system` for easy retrieval and attaching to PRs.

Recommended follow-ups
- Add a Prometheus rule / Grafana panel that surfaces infra-healthcheck failures.
- Add a Tekton PipelineRun that exercises the registry push/mirror path as part of nightly CI.

Find the full runbook in `docs/1_tutorials/INFRA_HEALTHCHECK.md`.

Developer tips (DRY & reproducible):
- Always run `scripts/ops/check-image-multiarch.sh <image>` before adding images to overlays.
- Use the `images:` section in Kustomize or `$(REGISTRY_URL)` from `deploy/k3s/config-global.yaml` instead of hardcoding registry URLs.
- For long-running SLO collection or load tests use `scripts/ci/load-preview.sh` and the probe metrics (prometheus) as the canonical source.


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
make deploy-core        # Networking, monitoring, storage
make deploy-llama-box   # LLM Inference Stack (llama.cpp Server + Workers)
make deploy-kepler      # Energy monitoring
```

**Add worker nodes**:

```bash
# Get join token from control plane
# Replace <user> with your SSH username (e.g., codeai)
# Replace <control-plane-ip> with your control plane IP (see CLUSTER_STATE.md)
ssh <user>@<control-plane-ip> 'sudo cat /var/lib/rancher/k3s/server/node-token'

# On new worker node
# Replace <control-plane-ip> with your control plane IP
curl -sfL https://get.k3s.io | K3S_URL=https://<control-plane-ip>:6443 \
  K3S_TOKEN=<token> sh -
```

> **Note:** Replace `<control-plane-ip>` with the value from CLUSTER_STATE.md

**What gets deployed**:
- ✅ **llama.cpp** - Distributed inference (Server + RPC Workers auf GPU-Nodes)
- ✅ **Open WebUI** - Chat interface
- ✅ **n8n** - Workflow automation
- ✅ **Monitoring** - Prometheus & Grafana
- ✅ **Kepler** - Energy monitoring per pod
- ✅ **Netbird** - Private mesh network

See [Agent Guidelines](AGENTS.md) for full deployment details.

---

## 📦 Deployment Architecture

### Production (K3s + llama.cpp) - Recommended

**v3 Stack** - Distributed inference mit llama.cpp auf K3s:
- **llama.cpp Server** fuer OpenAI-kompatible API (Deployment)
- **llama.cpp Workers** fuer RPC-basierte Tensor-Berechnung (DaemonSet auf GPU-Nodes)
- **Multi-arch Images** - AMD64 (ROCm, CUDA) + ARM64 via Docker Buildx Bake
- **Kustomize** fuer declarative K8s manifests
- **Traefik** ingress with automatic TLS
- **Prometheus/Grafana** monitoring
- Siehe [K3s Deployment Guide](deploy/k3s/README.md), [llama-box Migration](deploy/k3s/llama-box/MIGRATION.md), und [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)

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
| **Distributed RPC Inference** (llama.cpp Server + Workers) | ✅ | ❌ | ❌ | ⚠️ Partial | ❌ |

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

- **llama.cpp RPC Inference**: Distributed model inference ueber Server + Worker Architektur
- **Layer-basiertes Sharding**: Tensor-Operationen auf mehrere GPU-Nodes verteilt
- **Multi-Architecture**: GPU (AMD ROCm, NVIDIA CUDA), CPU (AVX2/AVX-512)
- **Hardware Support**: AMD RDNA3, NVIDIA Jetson, x86_64 CPU
- **Latency:** ~2s fuer AMD GPU, ~4s fuer Jetson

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

See [Product Requirements](docs/6_business/Product_Requirements_Document.md) for complete product details.

---

## 🎨 Programming Style & Code Quality

Fluxibri follows strict coding principles to maintain quality and portability:

### Core Principles

| Principle | Description |
|-----------|-------------|
| **DRY** | Don't Repeat Yourself - extract common patterns, use templates |
| **KISS** | Keep It Simple - prefer simple solutions over clever ones |
| **YAGNI** | You Aren't Gonna Need It - don't build for hypothetical futures |

### 🚨 Hardcoded Values: FORBIDDEN

> **Rule for humans & AI agents:** When you find hardcoded values,
> replace them immediately - even if it's not part of your task!

```yaml
# ❌ NEVER do this
image: registry.registry.svc.cluster.local:5000/exo:latest
host: 192.168.1.16

# ✅ ALWAYS do this
image: ${REGISTRY_URL}/exo:${VERSION}
# Or use Kustomize images transformer
```

**Why?** Hardcoded IPs, ports, and usernames break when:
- Hardware changes (new node, different IP)
- Cluster is replicated (dev/staging/prod)
- Someone else uses your code

**Active elimination:** Every hardcoded value is technical debt. Find and replace them proactively!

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
