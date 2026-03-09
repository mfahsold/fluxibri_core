---
title: "Cluster Deploy"
summary: "Compatibility entrypoint for cluster deployment documentation"
updated: 2026-03-09
---

# Cluster deploy

Canonical deployment guidance lives here:

- [Canonical Deployment Guide](./2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- [Montage AI Deployment Contract](./2_how-to/deploy/Montage_AI_Deployment_Contract.md)
- [Operations rollout requirements](./operations/CLUSTER_REQUIREMENTS.md)
- [Operations rollout checklist](./operations/MOE_CLUSTER_ROLLOUT_CHECKLIST.md)
- [K3s IaC README](../deploy/k3s/README.md)

Use this file as a stable reference target for cross-team issues and handover notes.

For cluster operators, the first canonical command is now:

```bash
make -C deploy/k3s reconcile-config
```

This reconciles the baseline before larger deploy or bootstrap actions.
