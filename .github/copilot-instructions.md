---
description: "Canonical editor hints for AI assistants; see AGENTS.md for rules"
applyTo: "**/*.{go,py,sh}"
---

## Copilot & AI Agent Instructions for Fluxibri

Use this as a concise, project-specific cheat sheet for AI assistants working in this repo. The canonical, always-up-to-date rules live in `AGENTS.md`.

## Architecture (Essential Mental Model)

**Service Topology**: Orchestrator (job routing) ← HTTP Backends (Ollama) → Retriever (Warp-Core index) ← Latent Reasoner (activation steering) + Redis (state backbone) + SearxNG (web research).

**CRITICAL: Backend Architecture Reality Check** (October 2025):
- **ACTUAL STATE**: HTTP-only backend architecture (Ollama)
  - `FLUXIBRI_BACKEND=ollama` (default) → HTTP Ollama API
  - **ARCHIVED**: CGO llama.cpp workers (see `scripts/archive/deprecated_2025_10_21/cgo_workers/`)
- **Common Pitfall**: Don't assume CGO bindings exist. Fluxibri uses HTTP backends exclusively in Phase 1.
- **Backends**:
  - Ollama: Whisper (voice), Mistral 7B (small/big workers)
  - Ollama: TinyLlama 1.1B (pico/micro workers)

**Warp-Core Pipeline** (50-80% token reduction):
- Embeddings are compressed and indexed for fast retrieval. Residuals are stored as MP4 frames for GPU-accelerated decoding.
- See `pkg/warpstore/store.go` for the core logic.

**Data Flow Critical Path** (HTTP-only architecture):
```
User Query → API (8100) → Orchestrator (9000) → Backend Router
                                                  ↓
                                           ┌─────────┐
                                           │ Ollama  │
                                           │ (11434) │
                                           └─────────┘
                                                  ↓
                                           Models in /models
Orchestrator → Retriever (9001) → Warp-Core index
Orchestrator → Redis (6379) → Job queue, backend registry
```

## Critical Developer Workflows

Fluxibri runs as a **K3s cluster** providing LLM APIs and backend services. Users interact via **Open WebUI** (`https://chat.fluxibri.de`) or direct API calls.

**Building with Tekton (CI/CD):**
```bash
# Start build
kubectl create -f deploy/k3s/tekton/taskruns/<service>-taskrun.yaml

# Monitor
kubectl get taskrun -n tekton-builds -w

# Deploy (GPU services need scale 0→1 due to single GPU)
kubectl scale deployment <name> -n <namespace> --replicas=0
sleep 5
kubectl scale deployment <name> -n <namespace> --replicas=1
```

**Testing APIs:**
```bash
# KubeAI OpenAI-compatible API
curl -X POST https://kubeai.fluxibri.de/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello"}]}'

# Check available models
curl https://kubeai.fluxibri.de/openai/v1/models
```

**Test Infrastructure**:
- Fast tests: `make test-quick` (no external dependencies)
- Full tests: `make test` (includes HTTP backend integration)
- Pre-commit checks: `make precommit`

## Project-Specific Conventions

**Code Quality Standards (MANDATORY)**:
- **Implementation Rules**: See `.clinerules/go-code-quality-implementation-rules.md` for concrete enforceable patterns
- **Quality Standards**: See `.clinerules/go-code-quality-standards.md` for high-level guidelines
- **Error Handling**: Always use `fmt.Errorf("context: %w", err)` pattern (Rule EH-001)
- **Interface Segregation**: Maximum 5 methods per interface (Rule IF-001) - **AVOID god interfaces!**
- **Testing Standards**: 80%+ coverage, table-driven tests, parallel execution (Rule TS-001-003)
- **Configuration**: Viper-only access, never `os.Getenv()` (Rule CF-001)

**Configuration (MANDATORY Viper pattern)**:
- **Init**: `config.LoadAll()` once in `main()`.
- **Access**: `viper.GetString()`, `viper.GetInt()`, etc. **NEVER** use `os.Getenv()` for application config.
- **Hierarchy**: ENV vars > `.env.local` > `config.toml` > `.env` > defaults.
- **Reference**: `docs/technical/guides/Config_Pattern_Comparison.md`

**Markdown Documentation**:
- Front matter is required: `title`, `summary`, `updated` (YYYY-MM-DD).
- The `check-front-matter` pre-commit hook enforces this.

## Integration & Deployment Points

- **gRPC Service Communication**: Orchestrator (9000), Retriever (9001), Workers (ephemeral ports).
- **TLS**: Quickstart auto-generates self-signed certs in `certs/`. Use `--insecure` for local dev if needed. See `pkg/grpcutil/credentials.go`.
- **Redis Backbone** (port 6379): Job queues (`fluxibri:jobs:*`), node registry (`fluxibri:nodes:*`).
- **Models/Files**: Models live under `/models/` on hosts and `models/` in this repo; Warp-Core index files live in `context_builder/`.
- **K3s + KubeAI + Traefik**: Production stack is a K3s cluster with KubeAI + Traefik ingress. HTTP entrypoints are defined via `deploy/k3s/*.yaml` (e.g. `deploy/k3s/kubeai-*.yaml`, `deploy/k3s/n8n.yaml`), and exposed through the `traefik` service in `kube-system`.

For service-specific automation frontends:
- **n8n**: K3s manifests live in `deploy/k3s/n8n.yaml`; workflows are exported into `infra/n8n/workflows/`. n8n + Postgres must be treated as a pair; keep DB PVC and n8n PVC pinned to the same node via labels (see `kubeai.org/role=n8n-host`).
- **Open WebUI / MCPO**: K3s manifests under `deploy/k3s/open-webui*.yaml`; they front the API server and KubeAI gateway. Use these as a model for new UI frontends.

External nginx/router configuration is **intentionally out-of-repo**; do not hardcode LAN hostnames or NodePorts in this repo—always go through Traefik ingress objects.

## Debugging & Troubleshooting

- **Backend connection errors**: Check ollama/Ollama are running (`docker compose ps ollama ollama`)
- **Docker image not updating**: Force a rebuild and restart: `docker compose -f deploy/compose/docker-compose.yml build --no-cache <service_name>` followed by `docker compose -p compose restart <service_name>`.
- **Health Checks**: Use `./fluxibri self-check` or `make check-prereqs`.
- **Live Debugging**: Use the Logs panel in the `./fluxibri up` TUI or `docker logs <container_name>`.

## Key Directories

- `cmd/`: All service binaries.
- `pkg/`: Core libraries (`warpstore`, `orchestrator`, `config`).
- `kubeai/`: KubeAI fork (only active submodule).
- `scripts/`: Build, test, and setup scripts.
- `deploy/compose/`: Docker Compose stack definitions.
- `deploy/k3s/`: Kubernetes manifests (production).
- `scripts/archive/`: Deprecated code (CGO workers, legacy patterns).
- `docs/2_how-to/deploy/`: Deployment guides.

**Removed** (Dec 2025): `third_party/llama.cpp`, `third_party/llm-d`, `third_party/bitnet` - replaced by HTTP backends (Ollama, KubeAI).

## Multi-Node Deployment (Quick Reference)

Fluxibri supports two deployment patterns: **Docker Compose** (Phase 1) and **Kubernetes/K3s** (Production).

### Pattern A: Docker Compose Multi-Node (Legacy)

**Setup Pattern** (Coordinator + Workers):
1. **Coordinator Node** (e.g., Raspberry Pi 5): Runs orchestrator, Redis, API server, retriever, embed server
   - Bind to `0.0.0.0` (all interfaces), advertise LAN IP: `ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.50:9000`
   - Redis: `REDIS_URL=redis://:password@192.168.2.50:6379/0`, `REDIS_PASSWORD=strong_password`
   - Enable registry: `SERVICE_REGISTRY_ENABLED=1`, `NODE_REGISTRY_BACKEND=redis`

2. **Worker Nodes** (e.g., Laptop with GPU): Runs workers only (small, big tiers)
   - Connect to coordinator: `REDIS_URL=redis://:password@192.168.2.50:6379/0`, `ORCHESTRATOR_ADDR=192.168.2.50:9000`
   - Advertise public IP: `WORKER_SMALL_ADDR=192.168.2.109:8082`, `WORKER_BIG_ADDR=192.168.2.109:8083`
   - Disable coordinator services: `ENABLE_ORCHESTRATOR=0`, `ENABLE_API_SERVER=0`, `ENABLE_REDIS=0`

**Common Pitfalls**:
- ❌ Binding coordinator to `localhost` instead of `0.0.0.0` (workers cannot connect)
- ❌ Using container names (`orchestrator:9000`) for cross-machine addresses (use LAN IPs)
- ❌ Mismatched Redis passwords between coordinator and workers

**Full Guide**: `docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md`

### Pattern B: K3s + KubeAI Deployment (Production)

**Architecture**: Kubernetes-native with KubeAI operator for LLM inference scaling.

**Quick Setup** (Raspberry Pi 5 + Worker Nodes):
```bash
# 1. Install K3s on coordinator (Pi 5)
curl -sfL https://get.k3s.io | sh -

# 2. Get join token
sudo cat /var/lib/rancher/k3s/server/node-token

# 3. Join worker nodes
curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.12:6443 \
  K3S_TOKEN=<token> sh -s - agent

# 4. Install KubeAI operator
helm repo add kubeai https://www.kubeai.org && helm repo update
helm install kubeai kubeai/kubeai \
  --namespace kubeai-system \
  --create-namespace \
  --wait --timeout 10m

# 5. Deploy models
kubectl apply -f deploy/k3s/kubeai-ollama-models.yaml
```

**Accessing K3s from Remote Machine**:
```bash
# Copy k3s.yaml from coordinator (see docs/transfer.md for credentials)
scp codeai@192.168.1.12:/etc/rancher/k3s/k3s.yaml ~/.kube/config

# Edit ~/.kube/config: Replace 127.0.0.1 with coordinator IP
sed -i 's/127.0.0.1/192.168.1.12/g' ~/.kube/config

# Verify connection
kubectl get nodes
```

**Multi-Architecture Support**:
- **ARM64 (Pi 5)**: Use Ollama backend (`deploy/k3s/kubeai-ollama-models.yaml`)
- **x86_64 (Laptop)**: Use vLLM CPU backend (`deploy/k3s/kubeai-cpu-models.yaml`)
- **Mixed Cluster**: KubeAI automatically schedules based on `nodeSelector`

**Common Pitfalls**:
- ❌ Using `127.0.0.1` in kubeconfig for remote access (must use coordinator LAN IP)
- ❌ Deploying vLLM CPU models on ARM64 nodes (exec format error - use Ollama instead)
- ❌ Missing `kubernetes.io/arch` node labels (causes cross-arch scheduling failures)
- ❌ Not waiting for model pods to be Ready (1/1) before testing inference

**Key Files**:
- `deploy/k3s/kubeai-ollama-models.yaml` - ARM64-compatible Ollama models
- `deploy/k3s/kubeai-cpu-models.yaml` - x86_64-only vLLM models
- `deploy/k3s/kubeai-values-cpu-x86.yaml` - Resource profiles for CPU workers
- `docs/transfer.md` - K3s credentials and cluster config

**Full Guides**:
- `docs/how-to/deploy/Add_Second_Pi5_to_KubeAI_Cluster.md` - Multi-Pi cluster setup
- `docs/how-to/deploy/KubeAI_CPU_Worker_Setup.md` - CPU-only worker deployment
- `docs/how-to/deploy/KubeAI_Quick_Reference.md` - Common commands and troubleshooting

If something here seems off or missing for your task, check `AGENTS.md` and `README.md`, then file a short doc fix PR.
