---
title: "Kubernetes Labels & Annotations Reference"
summary: "Standard labels and annotations used across Fluxibri manifests"
updated: 2026-01-09
---

# Kubernetes Labels & Annotations

Standard labels (use everywhere):

```yaml
metadata:
  labels:
    app.kubernetes.io/name: llama-box
    app.kubernetes.io/version: "1.0.0"
    app.kubernetes.io/component: inference
    app.kubernetes.io/part-of: fluxibri
    app.kubernetes.io/managed-by: kustomize
```

Fluxibri custom labels:

- `fluxibri.ai/gpu-enabled` - ("true")
- `fluxibri.ai/architecture` - ("amd64" or "arm64")
- `fluxibri.ai/tier` - (minimal/small/medium/large/gpu)

Annotations:

- `prometheus.io/scrape: "true"`
- `fluxibri.ai/documentation: "https://docs.fluxibri.ai/llama-box"`

See also: `deploy/k3s/config-global.yaml` for examples.
