---
title: "kubectl Cheatsheet"
summary: "Common kubectl commands used in Fluxibri workflows"
updated: 2026-01-09
---

# kubectl Cheatsheet

Common quick commands:

```bash
# Get nodes / pods
kubectl get nodes
kubectl get pods -A

# Describe a failing pod
kubectl describe pod <pod-name> -n <namespace>

# Stream logs
kubectl logs -f deployment/<deployment-name> -n <namespace>

# Rollout status
kubectl rollout status deployment/<name> -n <namespace>

# Port-forward
kubectl port-forward svc/<service> 8080:80 -n <namespace>
```

See [Kubernetes Deployment Workflow](../2_how-to/ops/Kubernetes_Deployment_Workflow.md) for standard patterns.
