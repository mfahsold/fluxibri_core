---
title: "Tool-Calling Runtime Decision: SGLang -> vLLM ROCm (2026-03-16)"
summary: "Decision record: SGLang blocked (no gfx1100 ROCm image); pivot to vLLM ROCm for Cognee cognify tool-calling."
updated: 2026-03-16
---

# SGLang Tool-Calling Runtime Decision (2026-03-16)

## Decision Summary

For Cognee `cognify` workloads, Fluxibri will move from llama.cpp-based heavy-tier tool-calling to an SGLang-based runtime path.

This decision is driven by repeated `Instructor` schema incompatibility under llama.cpp during tool-call generation:

```text
Instructor does not support multiple tool calls, use List[Model] instead
```

## Why This Decision

### Problem Statement

- Cognee `cognify` requires strict `tool_calls` JSON output.
- llama.cpp heavy-tier runs can return plain text instead of valid tool-call payloads.
- Fallback routing (`heavy -> perf/eco`) worsens reliability for tool-calling paths.

### Options Considered

| Option | Pros | Cons | Decision |
|--------|------|------|----------|
| Keep llama.cpp only | No new runtime | Tool-call contract still fails intermittently | Rejected |
| Use external API only | Reliable tool-calling | Cost/privacy tradeoffs, external dependency | Fallback only |
| Deploy vLLM | Strong tool-calling support | More VRAM/ops overhead on this cluster profile | Deferred |
| Deploy SGLang | Strong structured generation, ROCm image availability, good fit for Qwen3-8B | New runtime path + image supply chain work | Selected |

### Selection Criteria

- Reliability of structured tool-call output
- Fit for existing AMD ROCm node topology
- Operability in local-first cluster architecture
- Clear rollback to current llama.cpp heavy path

## Current Execution State

### Completed

- Added Kubernetes manifest for SGLang runtime:
  - `deploy/k3s/llama-box/sglang-server.yaml`
- Included SGLang manifest in llama-box Kustomization:
  - `deploy/k3s/llama-box/kustomization.yaml`
- Bound deployment to ROCm-capable host (`codeai-fluxibriserver`) via node affinity + toleration.
- Captured known blocker and mitigation path (local image build/mirror).

### Active Blockers

1. **SGLang ROCm image incompatibility (gfx1100 — RDNA3 consumer GPU):**
  All available `lmsysorg/sglang` ROCm images target AMD Instinct MI-series only:
  - `v0.5.x-rocmXXX-mi30x` → MI300X (gfx942), `v0.5.x-rocmXXX-mi35x` → MI350X (gfx950).
  - Tag `v0.4.1-rocm` does **not exist** on DockerHub — `manifest unknown`.
  - Cluster GPU (`codeai-fluxibriserver`) is AMD RX 7900 XTX (Navi 31, **gfx1100**, ROCm 7.1.0).
  - Pages 1–5 (500 tags) scanned — **no gfx1100-compatible prebuilt SGLang ROCm image found**.
  - Status: `sglang-server` deployment scaled to `replicas: 0`.

2. CPU resource constraint on `codeai-fluxibriserver`: node at 99% CPU requests while llama-box-distributed is running. SGLang manifest corrected to `cpu: 500m` request (was `4`).

3. GHCR authorization failures prevent pulling from `ghcr.io/vllm-project/vllm-rocm:latest` without credentials.

## Canonical Next Tasks

## Decision Addendum: Pivot to vLLM ROCm (2026-03-16)

**SGLang is not viable on the current hardware** due to the MI-series-only ROCm image constraint.

### Revised Primary Path: vLLM ROCm

`rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` on DockerHub is a generic ROCm 7.0.0 build
(no `mi300`/`instinct` suffix — vLLM compiles `AMDGPU_TARGETS` to include gfx1100 RDNA3
in non-instinct builds). Image size: ~9GB.

### Validation Test (Sprint 1.3 — before any manifest change)

```bash
ssh codeai@192.168.1.179 'docker run --rm \
  --device /dev/kfd --device /dev/dri \
  --group-add render \
  rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210 \
  python3 -c "import torch; print(torch.version.hip, torch.cuda.is_available(), torch.cuda.device_count())"'
```

Expected: prints ROCm version string + `True` + `1`. If this succeeds → proceed with vLLM K8s manifest.

Validation result (2026-03-16, fluxibriserver):

```text
hip= 7.0.51831-a3e329ad8
cuda_available= True
device_count= 1
```

Result: **PASS**. vLLM ROCm image is compatible with gfx1100 host.
### Options Summary (Updated)

| Option | GPU compat | Effort | Decision |
|--------|-----------|--------|----------|
| SGLang upstream ROCm image | ❌ gfx942/gfx950 only | — | Blocked |
| Build SGLang from source (AMDGPU_TARGETS=gfx1100) | ✅ | High (~2h build) | Fallback |
| `rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` | ✅ validated | Low (9GB pull) | **Selected + rolled out** |
| External API (Anthropic/OpenAI) via LiteLLM | ✅ | Zero infra | Emergency fallback |

### Sprint 1 (Immediate) - Completed

1. Tested `rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` on fluxibriserver (GPU detection PASS).
2. Mirrored image to cluster registry via NodePort path (`192.168.1.12:30500/vllm-rocm:rocm7.0.0-v0.11.2`).
3. Deployed `deploy/k3s/llama-box/vllm-server.yaml` (ROCm env, `amd.com/gpu: 1`) and verified rollout.
4. Enabled stable startup defaults (`--generation-config vllm`) and confirmed `/health` readiness.

### Sprint 2 (Short-Term) - In Progress

1. LiteLLM routing updated so `openai/cognify` has explicit no-fallback policy.
2. Ingest watcher pinned to `openai/cognify` (`COGNIFY_MODEL_FALLBACK` empty).
3. Pending: end-to-end ingest canary proving no fallback to perf/eco and successful cognify completion.

### Sprint 3 (Medium-Term)

1. Resolve `deploy/k3s/llama-box` kustomize ingress resource conflict to restore full `kubectl apply -k` path.
2. Add CI check for tool-call contract on selected heavy model/runtime.
3. Consolidate runtime policy in one ConfigMap for ingest routing and fallback rules.

## Acceptance Criteria

The decision is considered implemented when all criteria are true:

1. vLLM pod runs on ROCm node and serves OpenAI-compatible responses.
2. LiteLLM `openai/cognify` route is active with no implicit fallback.
3. Cognee `cognify` completes without `Instructor` tool-call schema error.
4. Ingest pipeline reaches graph mode without degraded fallback for test corpus.
5. Docs and runbooks reflect final routing and rollback steps.

## Rollback Plan

If SGLang rollout fails or regresses reliability:

1. Route `cognify` back to llama.cpp heavy tier in LiteLLM.
2. Keep `LLM_INSTRUCTOR_MODE=""` and current failure-code telemetry.
3. Continue degraded vector-only mode while blocker remains open.
4. Record incident in changelog and update this document.

## Operational Commands (Reference)

```bash
# Apply runtime manifests
kubectl apply -k deploy/k3s/llama-box/

# Check rollout state
kubectl get pods -n llama-box-system -l app=sglang -o wide
kubectl describe pod -n llama-box-system -l app=sglang

# Restart and observe
kubectl rollout restart deployment/sglang-server -n llama-box-system
kubectl logs -n llama-box-system deployment/sglang-server --tail=200
```

## Ownership and Tracking

- Blocker: GitHub issue `#3357` (Cognee tool-calling incompatibility)
- Runtime scope: `deploy/k3s/llama-box/`
- Ops monitoring scope: ingest watcher + LiteLLM + SGLang runtime

## Related Documents

- `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- `deploy/k3s/llama-box/sglang-server.yaml`
- `deploy/k3s/llama-box/kustomization.yaml`
- `AGENTS.md`
