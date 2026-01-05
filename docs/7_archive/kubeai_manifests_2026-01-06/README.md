---
title: "KubeAI Deployment (Fluxibri)"
summary: "SOTA Helm-based install/upgrade with Fluxibri resource profiles and optional model manifests."
updated: 2025-12-16
---

# KubeAI Deployment (Fluxibri)

KubeAI is installed via Helm (official chart) and customized with Fluxibri resource profiles.
Open WebUI is managed separately, so the KubeAI subchart is disabled.

## Install / Upgrade (Helm)
```bash
# Optional: export HF_TOKEN for gated HuggingFace models
export HF_TOKEN=...

# SOTA install/upgrade
./scripts/ops/deploy_kubeai.sh
```

## Models
Apply only the models you need:
```bash
kubectl apply -f deploy/k3s/kubeai/models/
```

Notes:
- vLLM models should use `loadBalancing.strategy: PrefixHash` for cache-aware routing.
- Ollama models can stay on `LeastLoad` (default).

## Monitoring
The Helm values enable the built-in vLLM PodMonitor:
- `metrics.prometheusOperator.vLLMPodMonitor.enabled=true`

## Layout
- `helm/values-fluxibri.yaml` -> resource profiles + monitoring + open-webui disabled
- `models/` -> curated Model CRs (apply on demand)
- `kubeai-prometheus-rules.yaml` -> optional alert rules
- `kubeai-system-network-policy.yaml` -> optional network policy
- `ingress-kubeai.yaml` -> ingress (Traefik)

## Upstream References
- Install/upgrade: https://www.kubeai.org/installation/any/
- Resource profiles: https://www.kubeai.org/how-to/configure-resource-profiles/
- Models (Helm + CRDs): https://www.kubeai.org/how-to/install-models/
- Observability: https://www.kubeai.org/how-to/observability-with-prometheus-stack/
