# Fluxibri Core

Fluxibri is a production-ready, distributed AI orchestration platform that fronts the **KubeAI OpenAI-compatible gateway** (production tier) and an optional **Petals swarm** (experimental tier).

---

## 🔗 Quick Links

| Purpose | Link |
|--------|------|
| ⚡ Quick Start | [docs/1_tutorials/quickstart_tldr.md](docs/1_tutorials/quickstart_tldr.md) |
| 📚 Full Docs Hub | [docs/index.md](docs/index.md) |
| 🛠 Complete Setup | [docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md](docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md) |
| 📡 Cluster Status | [docs/technical/reports/DEPLOYMENT_SUMMARY_2025-11-13.md](docs/technical/reports/DEPLOYMENT_SUMMARY_2025-11-13.md) |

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

The repository is organized as follows:

- **`cmd/`**: Service binaries (orchestrator, api_server, etc.).
- **`pkg/`**: Core libraries.
- **`docs/`**: Documentation hub.
  - **`technical/`**: Architecture, reports, plans, and reference docs.
  - **`how-to/`**: Guides for operations, hardware, testing, and quickstarts.
  - **`general/`**: General project documentation.
- **`deploy/`**: Deployment configurations (Docker Compose, K3s, Dockerfiles).
- **`scripts/`**: Build and utility scripts.
- **`tools/`**: External tools (e.g., Ventoy).
- **`archive/`**: Deprecated or temporary files.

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

Supporting services: Retriever (Warp-Core), Redis registry, telemetry (Prometheus/Grafana/Loki), optional SearxNG and Voice stack.

For the full diagram see [`docs/technical/architecture/ARCHITECTURE_CURRENT.md`](docs/technical/architecture/ARCHITECTURE_CURRENT.md).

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

- **OpenAI-compatible API** (`/v1/chat/completions`, `/v1/models`, `/v1/embeddings`, `/v1/audio/transcriptions`).
- **Cascade orchestration** (micro → small → big tiers, Petals opt-in, energy-aware scheduling).
- **Warp-Core retrieval** with adaptive epsilon + PQ cache.
- **Observability** via Prometheus/Grafana dashboards.
- **TUI/CLI tooling** for stack management (`./fluxibri`).

---

## 🧭 Documentation Navigation

- [Docs Hub](docs/index.md) – canonical navigation
- [Documentation Map](docs/general/Documentation_Map.md) – curated link list
- [Legacy llm-d Catalog](docs/legacy/llm-d/README.md) – archived references

Contributions must follow [AGENTS.md](AGENTS.md) (front matter, changelog updates, testing). Mention `AGENTS.md` in every PR description.
