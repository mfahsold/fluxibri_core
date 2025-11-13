# Fluxibri Core

Fluxibri is a production-ready, distributed AI orchestration platform
that fronts the **KubeAI OpenAI-compatible gateway** (production tier)
and an optional **Petals swarm** (experimental tier).

---

## 🔗 Quick Links

| Purpose | Link |
|--------|------|
| ⚡ Quick Start | [docs/1_tutorials/quickstart_tldr.md](docs/1_tutorials/quickstart_tldr.md) |
| 📚 Full Docs Hub | [docs/index.md](docs/index.md) |
| 🛠 Complete Setup | [docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md](docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md) |
| 📡 Cluster Status | [CLUSTER_STATUS_README.md](CLUSTER_STATUS_README.md) |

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

## 🧩 Architecture Snapshot

```
Clients (Open WebUI, Cline, CLI) ──► API Server (8100)
                                    │
                                    ▼ gRPC
                             Orchestrator (9000)
                             │             │
                             │             └──► Petals Swarm (optional)
                             ▼
                  KubeAI Gateway (https://kubeai.fluxibri.lan/openai/v1)
                       ├─ vLLM GPU pool (llmd-big)
                       ├─ vLLM CPU pool (llmd-micro/small)
                       └─ Coding tier (command-r:35b)
```

Supporting services: Retriever (Warp-Core), Redis registry,
telemetry (Prometheus/Grafana/Loki), optional SearxNG and Voice stack.

For the full diagram see
[`docs/technical/architecture/ARCHITECTURE_CURRENT.md`](docs/technical/architecture/ARCHITECTURE_CURRENT.md).

---

## 📦 Deployment Options

### Local (Docker Compose)

- Use `./scripts/quickstart.sh` + `./fluxibri up`.
- Default stack: API server, orchestrator, retriever, Open WebUI, Redis.
- Redirects OpenAI traffic to the configured `KUBEAI_ENDPOINT`.

### Production (K3s + KubeAI)

- Follow [K3s Production Deployment Guide](docs/how-to/deploy/K3s_Production_Deployment_Guide.md).
- Includes Helm-based KubeAI operator, Traefik ingress, and observability.
- Petals swarm nodes join via scripts under `scripts/petals/`.

---

## ✅ Key Capabilities

- **OpenAI-compatible API** (`/v1/chat/completions`, `/v1/models`,
  `/v1/embeddings`, `/v1/audio/transcriptions`).
- **Cascade orchestration** (micro → small → big tiers, Petals opt-in,
  energy-aware scheduling).
- **Warp-Core retrieval** with adaptive epsilon + PQ cache.
- **Observability** via Prometheus/Grafana dashboards.
- **TUI/CLI tooling** for stack management (`./fluxibri`).

---

## 📊 Current Production Status (2025-11-13)

### Heterogeneous K3s Cluster (4 Nodes)

| Node | Hardware | Architecture | Role | Capabilities |
|------|----------|-------------|------|--------------|
| **codeai-fluxibriserver** | AMD RX 7900 XT (20GB VRAM) | x86_64 | GPU Worker | 14B+ models, ComfyUI |
| **raspillm8850** | Pi 5 16GB + Axera AX630C NPU | ARM64 | Control Plane + NPU | 3B CPU models, Axera NPU models |
| **pi-worker-1** | Pi 5 16GB | ARM64 | CPU Worker | 3B CPU models (9+ t/s) |
| **codeaijetson-desktop** | Jetson Nano 4GB | ARM64 | Edge GPU | 1-2B edge models |

### Deployed Services
- **KubeAI Gateway**: OpenAI-compatible inference (5 models active)
- **n8n**: Workflow automation with Smart Router
- **Open WebUI (MCPO)**: Chat interface
- **ComfyUI**: Image generation (KEDA scale-to-zero on AMD GPU)
- **Axera Models**: qwen3-0.6b, qwen3-1.7b (13.9 t/s)

### Resource Strategy
- **AMD GPU**: Priority-based scheduling (High: LLMs, Low: ComfyUI preemptible)
- **Pi 5 Nodes**: Cost-effective 3B model hosting (~60% power savings vs GPU)
- **Jetson Nano**: Ultra-low-power edge inference (1.5B models)
- **Axera NPU**: Specialized hardware acceleration (QwenKai 3 models)

For detailed resource allocation strategy, see [docs/architecture/RESOURCE_STRATEGY.md](docs/architecture/RESOURCE_STRATEGY.md).

---

## 🧭 Documentation Navigation

- [Docs Hub](docs/index.md) – canonical navigation
- [Documentation Map](docs/general/Documentation_Map.md) – curated link list
- [Legacy llm-d Catalog](docs/legacy/llm-d/README.md) – archived references

Contributions must follow [AGENTS.md](AGENTS.md) (front matter,
changelog updates, testing). Mention `AGENTS.md` in every PR description.
