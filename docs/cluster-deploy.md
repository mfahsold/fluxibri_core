---
title: "Cluster Deploy"
summary: "Compatibility entrypoint for cluster deployment documentation"
updated: 2026-08-30
---

# Cluster deploy

Canonical deployment guidance lives here:

- [Canonical Deployment Guide](./2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- [Montage AI Deployment Contract](./2_how-to/deploy/Montage_AI_Deployment_Contract.md)
- [Operations rollout requirements](./operations/CLUSTER_REQUIREMENTS.md)
- [Operations rollout checklist](./operations/MOE_CLUSTER_ROLLOUT_CHECKLIST.md)
- [K3s IaC README](../deploy/k3s/README.md)

Use this file as a stable reference target for cross-team issues and handover notes.

For cluster operators, inspect the selected context, validate, and review the diff before the explicit mutating baseline reconcile:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating and runs the baseline apply path. It follows the read-only checks above and precedes larger deploy or bootstrap actions.
