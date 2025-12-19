---
title: "⚠️ OUTDATED: KubeAI Quick Reference"
summary: "Legacy KubeAI installation notes retained for rollback scenarios only."
updated: 2025-12-17
---

# ⚠️ OUTDATED: KubeAI Quick Reference

KubeAI has been deprecated in favor of **Exo**. Use:
- `docs/2_how-to/deploy/Exo_Quick_Reference.md`
- `deploy/k3s/exo/exo.yaml`

Legacy Helm-first install/upgrade notes for rollback only.

## Install / Upgrade (Helm)
```bash
# Optional: for gated HuggingFace models
export HF_TOKEN=...

./scripts/ops/deploy_kubeai.sh
```

## Models (apply only what you need)
```bash
kubectl apply -f deploy/k3s/kubeai/models/
```

For preconfigured models, KubeAI also provides a `kubeai/models` Helm chart (see references).

## SOTA Best Practices (from upstream)
- **Resource profiles**: Define nodeSelectors + requests/limits in Helm values to target CPU/ARM/GPU nodes.
- **Autoscaling**: Configure `minReplicas`, `maxReplicas`, `targetRequests`, `scaleDownDelaySeconds` per model.
- **Cache-aware load balancing**: Use `loadBalancing.strategy: PrefixHash` for vLLM models to improve TTFT via prefix caching.
- **Observability**: Enable the built-in vLLM PodMonitor and import the vLLM dashboard into Grafana.
- **Storage caching**: Prefer shared filesystem caches or image-based model caching for faster cold starts.
- **Priority classes**: Use Kubernetes PriorityClasses to preempt lower-priority models during contention.

## Common Commands
```bash
# KubeAI status
kubectl get pods -n kubeai-system
kubectl get models -n kubeai-system

# Service endpoint
kubectl get svc kubeai -n kubeai-system

# OpenAI-compatible call (service DNS)
curl -X POST http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2-5-coder-14b-instruct","messages":[{"role":"user","content":"Hello"}]}'
```

## References (Docs + Research)
- Install/upgrade: https://www.kubeai.org/installation/any/
- Resource profiles: https://www.kubeai.org/how-to/configure-resource-profiles/
- Models (Helm + CRDs): https://www.kubeai.org/how-to/install-models/
- Autoscaling: https://www.kubeai.org/how-to/configure-autoscaling/
- Observability: https://www.kubeai.org/how-to/observability-with-prometheus-stack/
- Load balancing concepts: https://www.kubeai.org/concepts/load-balancing/
- CHWBL blog (PrefixHash): https://www.kubeai.org/blog/llm-load-balancing-at-scale-chwbl/
- vLLM prefix caching: https://docs.vllm.ai/en/latest/automatic_prefix_caching/apc.html
- CHWBL research: https://research.google/blog/consistent-hashing-with-bounded-loads/
- Kubernetes PriorityClasses: https://kubernetes.io/docs/concepts/scheduling-eviction/pod-priority-preemption/
