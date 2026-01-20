---
title: "Developer Experience (DX) Quick Reference"
summary: "Essential commands for working with the Fluxibri cluster"
updated: 2026-01-20
---

# Developer Experience Quick Reference

One-page reference for common development tasks on the Fluxibri cluster.

## Quick Start

```bash
# Verify your environment is set up correctly
cd deploy/k3s
make verify

# Check cluster health
make cluster-doctor

# See all available commands
make help
```

## Health & Diagnostics

| Command | Description |
|---------|-------------|
| `make cluster-doctor` | 🩺 Comprehensive health check with issue detection |
| `make doctor ARGS="--fix"` | Auto-repair common issues |
| `make health` | Basic node and pod health |
| `make status` | Detailed cluster status |
| `make events` | Recent warnings/errors |
| `make verify` | Verify dev environment setup |

## Namespace & Pod Management

| Command | Description |
|---------|-------------|
| `make ns` | List all namespaces with pod counts |
| `make top-pods` | Show top resource consumers |
| `make watch-pods` | Watch pods in real-time |
| `make watch-pods NS=montage-ai` | Watch pods in specific namespace |

## Debugging

| Command | Description |
|---------|-------------|
| `make logs NS=<ns> APP=<app>` | Stream logs for a deployment |
| `make shell NS=<ns> APP=<app>` | Open shell in a pod |
| `make debug-pod NS=<ns>` | Launch debug pod with netshoot |
| `make pf NS=<ns> SVC=<svc> PORT=<l:r>` | Port-forward a service |

### Examples

```bash
# Stream montage-ai logs
make logs NS=montage-ai APP=montage-ai-web

# Open shell in a pod
make shell NS=montage-ai APP=montage-ai-web

# Port-forward registry
make pf NS=registry SVC=registry PORT=5000:5000

# Launch debug pod
make debug-pod NS=default
```

## Deployment

| Command | Description |
|---------|-------------|
| `make deploy` | Full stack deployment |
| `make deploy-core` | Core infrastructure only |
| `make deploy-apps` | Applications only |
| `make deploy-montage-ai` | Deploy Montage-AI |
| `make quick-deploy` | Quick deploy (core + llama-box) |
| `make deploy-watch SERVICE=<svc>` | Single-command observable deploy (build → rollout → tail logs → smoke). **Use this** for local DX. |

### Recommended DX flow (single command)

- Start a deploy and monitor it with one command (local developer):

```bash
# Build/apply, watch rollout, tail logs, run smoke (non-destructive dry-run available)
cd deploy/k3s
make deploy-watch SERVICE=montage-ai

# One-command automation (build+deploy+watch) — preferred developer flow
make deploy SERVICE=montage-ai WATCH=1

# Machine-readable summary (useful for automation / scripts)
./scripts/dev/deploy-watch.sh --service montage-ai --format json --no-deploy
```

- CI-friendly (non-interactive) pattern:

```bash
# CI: run wrapper in dry-run/watch mode (no cluster mutation)
make dev-deploy SERVICE=montage-ai WATCH=1 NO_DEPLOY=1
```
### Dry-run tolerant mode & CI gates ✅
- Use `NO_DEPLOY=1` (or `--no-deploy`) to run the full deploy/watch flow without mutating the cluster. In this mode the tooling is deliberately tolerant of workspace-only placeholders and optional artifacts:
  - Ingress rules that contain placeholders like `<CONTROL_PLANE_IP>` are skipped for the dry-run (keeps CI/workspace runs green).
  - Optional/archived dashboard assets are silent-skipped (see `monitoring/` README for how to opt in).
- CI now runs a dedicated deploy-watch dry-run (see `.github/workflows/deploy-watch-dryrun.yml`). Additions to the repo that break dry-run behavior will fail the PR.
- Anti-pattern guard: a lightweight check (`scripts/ci/check-rwo-replicas.sh`) will fail PRs that introduce `local-path` (RWO) PVCs used by controllers with `replicas > 1` — fix by switching to RWX storage or marking the manifest as node-affine.

Example: run the full developer dry-run locally and get machine-readable output

```bash
# Non-destructive, CI-like validation + JSON summary
make dev-deploy SERVICE=montage-ai WATCH=1 NO_DEPLOY=1 && ./scripts/dev/deploy-watch.sh --service montage-ai --format json --no-deploy
```
### Under the hood (DRY)
- `make deploy-watch` reuses existing service-specific helpers when present (for example `montage-ai-status` and `montage-ai-logs`) and otherwise falls back to the canonical `kubectl` patterns used across the repo (`kubectl rollout status`, `kubectl logs`, existing smoke targets). This avoids duplication and keeps output consistent.

## CI/CD (Tekton)

```bash
# Trigger a build
kubectl create -f deploy/ci/tekton/pipelineruns/<pipeline>.yaml

# Check pipeline status
kubectl get pipelineruns -n ci

# View pipeline logs
tkn pipelinerun logs <name> -f -n ci
```

## Registry

| Command | Description |
|---------|-------------|
| `make registry-status` | Check registry health |
| `make registry-cleanup` | Garbage collect registry |

```bash
# List images in registry
curl -s http://<CONTROL_PLANE_IP>:30500/v2/_catalog | jq

# Push image to registry
docker tag myimage:latest registry.registry.svc.cluster.local:5000/myimage:latest
docker push registry.registry.svc.cluster.local:5000/myimage:latest
```

## LLM Inference (llama.cpp/llama-box)

**Recommended Endpoint:** `http://<any-node>:30080/v1` (OpenAI-compatible API)

### Available Models

Uses llama.cpp with RPC distributed inference. Check current models:
```bash
curl -s http://localhost:30080/v1/models | jq '.data[].id'
```

**Common models:** `qwen`, `qwen-coder`, `llama-3.2-3b`, `deepseek`, etc.

### Quick Test

```bash
# List models
curl -s http://localhost:30080/v1/models | jq '.data[].id'

# Simple completion
curl -s http://localhost:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "qwen", "messages": [{"role": "user", "content": "Hello!"}]}'
```

### Python Integration

```python
from openai import OpenAI
client = OpenAI(base_url="http://localhost:30080/v1", api_key="not-needed")
response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Explain Docker briefly"}]
)
print(response.choices[0].message.content)
```

### Cluster-Internal Access

```
http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1
```

For full documentation: See [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)

## Montage-AI Specific

| Command | Description |
|---------|-------------|
| `make deploy-montage-ai` | Deploy Montage-AI |
| `make montage-ai-status` | Check status & HW acceleration |
| `make montage-ai-logs` | Stream logs |
| `make montage-ai-hw-check` | Verify QSV hardware acceleration |

## Common Troubleshooting

### Pods not starting (ImagePullBackOff)

```bash
# Check registry connectivity
make registry-status

# Check if image exists
curl -s http://<CONTROL_PLANE_IP>:30500/v2/<image>/tags/list | jq

# Port-forward registry if needed
make pf NS=registry SVC=registry PORT=5000:5000
```

### Pods crashing (CrashLoopBackOff)

```bash
# Check logs
make logs NS=<namespace> APP=<app>

# Check events
kubectl describe pod -n <namespace> <pod-name>

# Launch debug pod in same namespace
make debug-pod NS=<namespace>
```

### Storage issues

```bash
# Check PV/PVC status
kubectl get pv,pvc -A

# Check storage classes
kubectl get sc

# Describe pending PVC
kubectl describe pvc -n <namespace> <pvc-name>
```

## Environment Variables

When running `make` commands with parameters:

```bash
# Format: make <target> PARAM=value
make logs NS=montage-ai APP=montage-ai-web
make pf NS=registry SVC=registry PORT=5000:5000
make watch-pods NS=monitoring
```

## Useful kubectl Shortcuts

```bash
# All pods in a namespace
kubectl get pods -n <namespace>

# All resources in a namespace
kubectl get all -n <namespace>

# Describe a resource
kubectl describe <type>/<name> -n <namespace>

# Delete and recreate
kubectl delete pod <name> -n <namespace>  # Pod will be recreated by deployment
```

---

**Need more help?**
- Run `make help` for full command list
- Run `make cluster-doctor` for health diagnostics
- Check `docs/2_how-to/Cluster_Operations_Runbook.md` for operations guide
