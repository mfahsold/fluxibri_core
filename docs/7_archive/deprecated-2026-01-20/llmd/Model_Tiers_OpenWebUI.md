---
title: "Model Tiers for Open WebUI"
summary: Three-tier logical model catalog (micro/small/big coding) backed by KubeAI and Ollama, and how to configure Open WebUI to use it.
updated: 2025-11-16
---

This guide explains the three logical model tiers exposed by KubeAI for Open WebUI and how they map to concrete Ollama models in the cluster.

## Logical tiers

KubeAI exposes three **text** models as the default catalog for Open WebUI:

- `llmd-micro` – small, fast general-purpose model
- `llmd-small` – medium general-purpose model
- `llmd-big` – coding-focused model ("big" tier)

These are implemented as `Model` CRDs in the `kubeai-system` namespace.

## Backend mappings

The logical IDs map to Ollama models as follows:

- `llmd-micro`  → `ollama://qwen2.5:0.5b`
- `llmd-small`  → `ollama://qwen2.5:7b`
- `llmd-big`    → `ollama://qwen2.5-coder:7b`

They are defined in:

- `deploy/k3s/kubeai-ollama-models.yaml` (micro + small)
- `deploy/k3s/kubeai-models-extended.yaml` (big/coding)

Other experimental models (Axera NPU, diffusion/video) live in separate manifests and are not part of the default Open WebUI catalog.

## Canonical KubeAI endpoint

All clients (Open WebUI, CLI, tests) should talk to KubeAI via a single base URL:

- In-cluster: `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`
- External (via Traefik, if configured): `https://kubeai.<domain>/openai/v1`

Use the `KUBEAI_BASE_URL` environment variable to avoid hard-coded URLs:

- Example: `KUBEAI_BASE_URL=http://kubeai.kubeai-system.svc.cluster.local/openai/v1`

A helper script, `scripts/kubeai_models.sh`, queries `$KUBEAI_BASE_URL/models` and prints the available model IDs.

## Open WebUI configuration

When configuring Open WebUI (MCPO) to use KubeAI as an OpenAI-compatible backend:

1. Set the base URL to the canonical endpoint, e.g.:
   - `http://kubeai.kubeai-system.svc.cluster.local/openai/v1` (in-cluster)
   - or `https://kubeai.<domain>/openai/v1` (external)
2. Restrict the allowed models list to:
   - `llmd-micro`
   - `llmd-small`
   - `llmd-big`

This ensures end-users see exactly three choices in the model dropdown, with `llmd-big` acting as the coding-focused "big" tier.

## Validation

To confirm that KubeAI exposes the expected logical models:

1. Port-forward the KubeAI deployment (for local access):

   ```bash
   kubectl -n kubeai-system port-forward deploy/kubeai 8080:8080
   export KUBEAI_BASE_URL=http://localhost:8080/openai/v1
   ./scripts/kubeai_models.sh
   ```

2. The output should include at least:

   - `llmd-micro`
   - `llmd-small`
   - `llmd-big`

Additional models may appear if their `Model` CRDs are applied; to keep Open WebUI limited to three options, use its configuration to restrict the model list to the IDs above.
