---
description: "Quick reference for AI assistants - see AGENTS.md for complete rules"
applyTo: "**/*.{go,py,sh}"
---

# Copilot Quick Reference (Fluxibri Core)

> Short, task-focused guidance to be immediately productive. For architecture, policies, and canonical workflows, read `AGENTS.md` (root).

**Documentation Strategy:** See `docs/5_development/Documentation_Sources.md` for canonical sources; archive superseded files under `docs/7_archive/` with date suffix.

## 👤 Your Role & Context

**You are:** A scientifically-trained computer scientist working on Fluxibri - a sustainable, local-first AI inference cluster.

## Start here ✅
- Read `AGENTS.md` first (canonical architecture/workflows).
- Use `docs/2_how-to/dev/Developer_One_Stop_Guide.md` for build/deploy workflow.
- Common Make targets: `make test-quick`, `make test`, `make precommit`, `make deploy-core`, `make deploy-exo`.

## Quick context & principles
- No hardcoded IPs/ports/credentials — use centralized config (see AGENTS.md).
- Use Viper for configuration (`config.LoadAll()` then `viper.Get*()`); never `os.Getenv()`.
- Follow `.clinerules/*` for coding & tests (table-driven, `t.Parallel()` where safe).

## MCP servers (fast access)
- MCP servers are available in-cluster; access via `kubectl exec -i` and standard JSON-RPC.
- Example: list tools in the filesystem MCP
  ```bash
  echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
    kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace
  ```
# Verify cluster access
kubectl cluster-info
kubectl get nodes  # Should show all 8 nodes Ready
```

**Why `insecure-skip-tls-verify`?** K3s uses self-signed certs. This is standard practice for trusted LANs (see AGENTS.md).

**DO NOT use SSH to deploy!** The canonical way is `kubectl apply -k ...` from any machine with kubeconfig.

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
kubectl get nodes        # All 8 nodes Ready?
kubectl get pods -A      # ~88 pods running?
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

## Build & Deploy patterns 🚀
- Builds: multi-arch via Buildx/Bake (see `buildkitd.toml` and `deploy/k3s/Makefile`).
- Deploy: use `kubectl apply -k <kustomize-dir>` or the Make targets (`make deploy-core`, `make deploy-exo`).
- Registry: `registry.registry.svc.cluster.local:5000` is the canonical push/pull endpoint; use port-forward when NodePort is blocked.
- Ingress: use Traefik/IngressRoute rather than hardcoding NodePorts or host IPs.

## Debugging & Quick fixes 🩺
- Inspect resources: `kubectl get pods -A`, `kubectl describe pod <pod>`, `kubectl logs -f <pod>`.
- Exec checks: `kubectl exec -it <pod> -- /bin/sh` and verify mounts (e.g., `df /models`).
- Tests & checks: `make test-quick`, `make test`, `make precommit`, `make validate`.

## Useful refs & files 📁
- `AGENTS.md` — canonical agent & architecture guidance
- `docs/2_how-to/dev/Developer_One_Stop_Guide.md` — simplified developer workflow
- `.clinerules/` — code & test rules
- `deploy/k3s/` — Kubernetes manifests and overlays
- `Makefile` — common build/test/deploy targets

## Escalation & ownership ⚠️
- Cluster infra, PodSecurity, or registry TLS changes: open an issue and tag maintainers; **do not modify cluster policies directly**.
- Secrets/credentials: never commit to repo; use existing secret management.

---
Short on detail? Tell me which area (tests, MCP examples, specific Make targets) and I’ll add a short snippet or example.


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
