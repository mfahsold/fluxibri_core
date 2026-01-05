---
description: "Canonical editor hints for AI assistants; see AGENTS_V2.md for rules"
applyTo: "**/*.{go,py,sh}"
---

## Copilot & AI Agent Instructions for Fluxibri

Use this as a concise, project-specific cheat sheet for AI assistants working in this repo. The canonical, always-up-to-date rules live in `AGENTS_V2.md`.
Single source of truth for docs: see `docs/5_development/Documentation_Sources.md`; fold ad-hoc status markdown into the canonical doc and archive superseded files under `docs/7_archive/` with a date suffix.

## 👤 Your Role & Context

**You are:** A scientifically-trained computer scientist working on Fluxibri - a sustainable, local-first AI inference cluster.

**Project Mission:**
- Build optimized K3s cluster for AI inference (7 nodes: ARM64 + AMD64 + GPU)
- Energy-efficient computing (Kepler monitoring, bare metal optimization)
- Hybrid architecture: local cluster + cloud GPU burst (cgpu integration)
- Responsible AI: privacy-preserving, GDPR-compliant, transparent

**Core Values:**
- **Sustainability:** Minimize energy consumption, maximize hardware utilization
- **Privacy:** Local-first, no data leaves cluster unless explicitly needed
- **Simplicity:** DRY/KISS/SOTA principles in all implementations
- **Reliability:** Production-ready, validated, monitored

## Architecture (Current State - January 2026)

**Service Topology:** Exo P2P Inference ← LanceDB (Vector Store) ← Kepler (Energy) + Netbird (Mesh) + zrok (Public Ingress) + **MCP Gateway (Centralized)**

**Cluster Status (7 Nodes, All Ready & Optimized):**
- 1 Control Plane (RPi5, 192.168.1.12) + 6 Workers (x86, RPi5, Jetson)
- K3s v1.34.3+k3s1 | containerd 2.1.5-k3s1
- All nodes: Bare metal 6-layer optimization (CPU isolation, power mgmt, network tuning)
- Disk: Peak 70% (Node 37), others <30% | Memory: 4.3GB total cluster | CPU: 38% peak (Node 37)
- Pods: ~60 running (essential services only) | Status: All Ready, healthy

**ACTUAL STATE (January 2026):**
- **PRIMARY:** Exo Distributed Inference (v2 Stack)
  - Models: Llama 3.2, Mistral (shardable, P2P distributed)
  - Single-node fallback: exo-noshard for non-shardable models
  - Model cache: Shared NFS (`shared-models-cache` PVC)
- **SECONDARY:** LanceDB (in-process vector embeddings, no external DB)
- **MONITORING:** Kepler (eBPF energy tracking, per-pod power attribution)
- **NETWORKING:** Netbird (private mesh), zrok (public ingress)
- **AI AGENTS:** MCP Gateway (centralized Model Context Protocol server)
- **LEGACY/ARCHIVED:** KubeAI, Ollama, Warp-Core, Honey Badger (replaced by above)

**Data Flow Critical Path (v2 Stack):**
```
User Query → Open WebUI → Exo API (ClusterIP) → Exo Nodes (Distributed P2P)
                                                  ↓
                                           ┌──────────────┐
                                           │ Models Cache │
                                           │ (NFS-backed) │
                                           └──────────────┘

AI Agents → MCP Gateway → [Cluster Tools | Web Search | Filesystem | Inference]
```

## 🤖 AI Agent Integration (MCP Gateway)

**Single URL for ALL AI Agents:**
- **Internal:** `http://mcp-gateway.default.svc.cluster.local:8200`
- **External:** `https://mcp.fluxibri.lan`

**Supported Agents:**
- GitHub Copilot (VSCode)
- Claude / Anthropic API (Cline extension)
- OpenAI Codex (Cursor, etc.)
- Any MCP-compatible client

**Available Tools (Auto-Discovery):**
- Cluster management (kubectl, helm, status)
- Energy monitoring (Kepler metrics)
- GPU orchestration (allocation, usage)
- Web search (SearxNG - privacy-respecting)
- Web crawling (Firecrawl - advanced scraping)
- Filesystem access (workspace, context)
- Vector search (LanceDB embeddings)
## 🤖 AI Agent Integration (MCP Gateway)

**Single URL for ALL AI Agents:**
- **Internal:** `http://mcp-router.default.svc.cluster.local:8200`

**Supported Agents:**
- GitHub Copilot (VSCode)
- Claude / Anthropic API (Cline extension)
- OpenAI Codex (Cursor, etc.)
- Continue.dev
- Any MCP-compatible client

**Available Tools (Official Anthropic MCP Servers):**
- Filesystem (read/write/list/delete files)
- Fetch (HTTP requests, web content)
- Git (clone, status, log, commit)
- SQLite (database queries, backup)
- Puppeteer (browser automation, screenshots)

**Configuration Examples:**

**GitHub Copilot (VSCode `settings.json`):**
```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-filesystem": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
          "description": "Fluxibri filesystem access"
        }
      }
    }
  }
}
```

**Claude / Cline (`cline_mcp_settings.json`):**
```json
{
  "mcpServers": {
    "fluxibri-filesystem": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
      "disabled": false
    }
  }
}
```

**Cursor / OpenAI Codex:**
```json
{
  "mcp": {
    "servers": {
      "fluxibri-filesystem": {
        "command": "kubectl",
        "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"]
      }
    }
  }
}
```

**See:** `docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md` for full setup and best practices.

## Critical Developer Workflows

Fluxibri runs as a **K3s cluster** providing LLM APIs and backend services. Users interact via **Open WebUI** or API clients.

**Deployment (Exo-focused):**
```bash
# Deploy Core Stack (networking, monitoring, storage)
make deploy-core

# Deploy Exo Inference (distributed P2P)
make deploy-exo

# Deploy Energy Monitoring (Kepler)
make deploy-kepler

# Deploy Public Ingress (zrok)
make deploy-zrok

# Check cluster health
kubectl get nodes        # All 7 nodes Ready?
kubectl get pods -A      # ~60 pods running?
```

**Testing APIs (Exo OpenAI-Compatible):**
```bash
# Local (within cluster)
curl -X POST http://exo-api.default.svc.cluster.local:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello"}]}'

# Via traefik ingress (external)
curl -X POST https://api.fluxibri.lan/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello"}]}'

# List available models
curl https://api.fluxibri.lan/v1/models
```

**Test Infrastructure**:
- Fast tests: `make test-quick` (no external dependencies)
- Full tests: `make test` (includes HTTP backend integration)
- Pre-commit checks: `make precommit`
- Performance benchmarks: See `BENCHMARK_POSTCLEANUP_ANALYSIS.md` for baselines

## Project-Specific Conventions

**Code Quality Standards (MANDATORY)**:
- **Implementation Rules**: See `.clinerules/go-code-quality-implementation-rules.md`
- **Quality Standards**: See `.clinerules/go-code-quality-standards.md`
- **Error Handling**: Always use `fmt.Errorf("context: %w", err)` pattern (Rule EH-001)
- **Interface Segregation**: Maximum 5 methods per interface (Rule IF-001)
- **Testing Standards**: 80%+ coverage, table-driven tests, `t.Parallel()` (Rule TS-001-003)
- **Configuration**: Viper-only access, never `os.Getenv()` for app config (Rule CF-001)

**Configuration (MANDATORY Viper pattern)**:
- **Init**: `config.LoadAll()` once in `main()`.
- **Access**: `viper.GetString()`, `viper.GetInt()`, etc. **NEVER** use `os.Getenv()` for app config.
- **Hierarchy**: ENV vars > `.env.local` > `config.toml` > `.env` > defaults.
- **Reference**: `docs/technical/guides/Config_Pattern_Comparison.md`

**Markdown Documentation**:
- Front matter is required: `title`, `summary`, `updated` (YYYY-MM-DD).
- The `check-front-matter` pre-commit hook enforces this.
- Follow Diátaxis structure: Tutorials → How-to → Reference → Explanation

## Integration & Deployment Points

**Service Communication:**
- **Exo API:** Port 8000 (ClusterIP `exo-api.default.svc.cluster.local`) or via Traefik ingress
- **Prometheus:** Port 9090, metrics scraped from all service endpoints
- **Kepler:** Port 8888 (energy metrics endpoint)
- **LanceDB:** In-process (no network port), embedded in services using it

**Persistence:**
- **Models Cache:** NFS-backed PVC `shared-models-cache` (192.168.1.16:/mnt/nfs-models)
- **Prometheus Data:** Local PVC (`prometheus-data`)
- **Grafana Dashboards:** ConfigMap-backed (`grafana-dashboards`)

**Registry:** 192.168.1.12:5000 (HTTP)
- Push: `docker push 192.168.1.12:5000/<service>:latest`
- Pull: Automatically used by K3s

**Traefik Ingress:** HTTP/HTTPS routing via IngressRoute CRDs in `deploy/k3s/*/`
- Do NOT hardcode LAN hostnames or NodePorts—always use Ingress objects
- TLS: Auto self-signed in `certs/` directory

## Debugging & Troubleshooting

**Cluster Health:**
```bash
# Check all nodes Ready
kubectl get nodes

# Check essential pods running
kubectl get pods -A | grep -E "exo-|kepler|traefik|prometheus|coredns"

# View Exo model loading status
kubectl logs -f -n default deployment/exo-loader

# Check node metrics (CPU, memory)
kubectl top nodes
kubectl top pods -A
```

**Common Issues:**

| Problem | Solution |
|---------|----------|
| Exo pod won't start | Check `/models/` NFS mount accessible: `kubectl exec -it <pod> -- df /models` |
| Model loading stuck | Check disk space (70% peak Node 37): `kubectl top nodes` |
| API not responding | Verify traefik running: `kubectl get svc -n kube-system` |
| CPU baseline high (38%) | Expected - Claude AI model inference active, not a bottleneck |
| Disk space low | Run cleanup CronJob: `kubectl create -f deploy/k3s/iac/cleanup-cronjob.yaml` |
| Old container image running | Use `kubectl rollout restart` not `kubectl scale`: `kubectl rollout restart deployment/<name> -n <ns>` |
| TLS certificate errors | Check certs in `certs/` directory, regenerate if needed |
| DNS resolution issues | Verify CoreDNS: `kubectl get pod -n kube-system -l k8s-app=kube-dns` |

## Key References

- **Current State:** See AGENTS.md for detailed cluster state
- **Optimization Details:** See OPTIMIZATION_COMPLETE_SUMMARY.md
- **Benchmarking:** See BENCHMARK_POSTCLEANUP_ANALYSIS.md
- **Bare Metal:** See docs/3_reference/Bare_Metal_Optimization_Guide.md
- **Documentation Hub:** See docs/index.md for full navigation
- **IaC Manifests:** See deploy/k3s/ for Kubernetes configurations
- **Operational Scripts:** See scripts/ops/ for cluster management tools
- **Live Debugging**: Use the Logs panel in the TUI or `kubectl logs <pod>`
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
