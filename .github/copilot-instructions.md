---
description: "Quick reference for AI assistants - see AGENTS.md for complete rules"
applyTo: "**/*.{go,py,sh}"
---

# Copilot Quick Reference (Fluxibri Core)

> Short, task-focused guidance. For architecture, policies, and canonical workflows, read `AGENTS.md` (root).

**Documentation Strategy:** See `docs/5_development/Documentation_Sources.md` for canonical sources; archive superseded files under `docs/7_archive/` with date suffix.

## Your Role & Context

**You are:** A scientifically-trained computer scientist working on Fluxibri - a sustainable, local-first AI inference cluster.

## Start here

- Read `AGENTS.md` first (canonical architecture/workflows).
- Use `DEVELOPER_QUICKSTART.md` for build/deploy workflow.
- Common Make targets: `make test-quick`, `make test`, `make precommit`, `make deploy-core`.

## Quick context & principles

- No hardcoded IPs/ports/credentials — use centralized config (see AGENTS.md).
- Use Viper for configuration (`config.LoadAll()` then `viper.Get*()`); never `os.Getenv()`.
- **DRY requirement (agents):** search for an existing canonical location before creating new files or duplicating docs/configs. Prefer references to a single source of truth — see `.clinerules/DRY_GUIDELINES.md`.
- Follow `.clinerules/*` for coding & tests (table-driven, `t.Parallel()` where safe).

## Current LLM Stack (March 2026 Runtime Policy)

**Engines:** llama.cpp (active) + SGLang (tool-calling migration track)

**Runtime policy:**
- llama.cpp remains active for eco/perf and heavy fallback.
- Cognee `cognify` tool-calling migration targets SGLang.
- Current blocker: external image pull authorization failures from GHCR (`403`); local registry mirror is required.
- Current blocker: `lmsysorg/sglang` ROCm images only support MI300X/MI350X (gfx942/gfx950); cluster GPU is gfx1100 (RDNA3). Pivot to `rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` — needs GPU validation test first.

**Endpoints:**
- **Primary internal entrypoint:** `http://litellm.llama-box-system.svc.cluster.local:4000/v1`
- **llama.cpp distributed internal:** `http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080`
- **External:** `<node-ip>:30080` (NodePort) or via Traefik ingress

**Testing APIs:**
```bash
# Health check
curl http://<node-ip>:30080/health

# List models
curl http://<node-ip>:30080/v1/models

# Chat completion
curl -X POST http://<node-ip>:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"<model-id>","messages":[{"role":"user","content":"Hello"}]}'
```

**Documentation:**
- [LLM_Inference_Stack_Guide.md](../docs/3_reference/LLM_Inference_Stack_Guide.md)
- [SGLang_Tool_Calling_Decision_2026-03-16.md](../docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md)

## MCP servers (fast access)

MCP servers are available in-cluster; access via `kubectl exec -i` and standard JSON-RPC.

Example: list tools in the filesystem MCP
```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace
```

## Build & Deploy patterns

```bash
# Verify cluster access
kubectl cluster-info
kubectl get nodes  # Should show all nodes Ready

# Deploy Core Stack (networking, monitoring, storage)
make deploy-core

# Deploy LLM Stack (llama-box)
kubectl apply -k deploy/k3s/llama-box/

# Check cluster health
kubectl get pods -A
```

**Builds:** Multi-arch via Buildx/Bake (see `buildkitd.toml` and `deploy/k3s/Makefile`).

**Deploy:** Use `kubectl apply -k <kustomize-dir>` or Make targets.

**Registry:** `registry.registry.svc.cluster.local:5000` is the canonical push/pull endpoint.

**Ingress:** Use Traefik/IngressRoute rather than hardcoding NodePorts or host IPs.

## Project-Specific Conventions

**Code Quality Standards (MANDATORY)**:
- **Implementation Rules**: See `.clinerules/go-code-quality-implementation-rules.md`
- **Quality Standards**: See `.clinerules/go-code-quality-standards.md`
- **Error Handling**: Always use `fmt.Errorf("context: %w", err)` pattern
- **Interface Segregation**: Maximum 5 methods per interface
- **Testing Standards**: 80%+ coverage, table-driven tests, `t.Parallel()`
- **Configuration**: Viper-only access, never `os.Getenv()` for app config

**Markdown Documentation**:
- Front matter is required: `title`, `summary`, `updated` (YYYY-MM-DD).
- Follow Diataxis structure: Tutorials -> How-to -> Reference -> Explanation

## Debugging & Quick fixes

```bash
# Inspect resources
kubectl get pods -A
kubectl describe pod <pod>
kubectl logs -f <pod>

# Exec checks
kubectl exec -it <pod> -- /bin/sh

# Tests & checks
make test-quick
make test
make precommit
```

## Useful refs & files

- `AGENTS.md` — canonical agent & architecture guidance
- `DEVELOPER_QUICKSTART.md` — simplified developer workflow
- `docs/3_reference/Service_Endpoints.md` — all service endpoints
- `docs/3_reference/LLM_Inference_Stack_Guide.md` — LLM stack documentation
- `.clinerules/` — code & test rules
- `deploy/k3s/` — Kubernetes manifests and overlays
- `Makefile` — common build/test/deploy targets

## Escalation & ownership

- Cluster infra, PodSecurity, or registry TLS changes: open an issue and tag maintainers.
- Secrets/credentials: never commit to repo; use existing secret management.

---

*Note: KubeAI/Exo/Ollama documentation was archived (2026-01-20) when migrating to llama.cpp.*
