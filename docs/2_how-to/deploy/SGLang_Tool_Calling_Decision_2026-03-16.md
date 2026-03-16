---
title: "SGLang Tool-Calling Runtime Decision (2026-03-16)"
summary: "Decision record and execution plan for moving Cognee cognify tool-calling from llama.cpp to SGLang."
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

1. Upstream image pull failures from GHCR (`403 Forbidden`) observed during pod startup.
2. Mixed ReplicaSet history from iterative rollout testing can create noisy scheduling/pull diagnostics.
3. End-to-end `cognify` validation is pending until image pull is solved.

## Canonical Next Tasks

### Sprint 1 (Immediate)

1. Mirror or build SGLang image into local registry.
2. Pin deployment image to local registry digest/tag.
3. Roll out cleanly and remove stale ReplicaSets/pods.
4. Validate readiness/liveness + `/v1/models` and chat-completions tool-call smoke test.

### Sprint 2 (Short-Term)

1. Update LiteLLM routing so `cognify` uses SGLang-only path (no perf/eco fallback).
2. Add ingest canary test document with explicit pass/fail assertions.
3. Add operational alerts for:
   - SGLang pod availability
   - Tool-call schema failure signatures in ingest logs

### Sprint 3 (Medium-Term)

1. Evaluate vLLM as alternative/fallback runtime for tool-calling.
2. Add CI check for tool-call contract on selected heavy model/runtime.
3. Consolidate runtime policy in one ConfigMap for ingest routing and fallback rules.

## Acceptance Criteria

The decision is considered implemented when all criteria are true:

1. SGLang pod runs from local registry image on ROCm node.
2. Health checks pass and endpoint serves OpenAI-compatible responses.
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
