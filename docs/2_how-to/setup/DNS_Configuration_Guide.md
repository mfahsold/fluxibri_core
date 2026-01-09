---
title: "DNS Configuration Guide"
summary: "CoreDNS configuration and cluster DNS setup"
updated: 2026-01-09
---

# DNS Configuration Guide

**WIP:** Placeholder for DNS configuration documentation.

## Quick DNS Check

```bash
# Check CoreDNS pods
kubectl get pods -n kube-system -l k8s-app=kube-dns

# Test DNS resolution
kubectl run -it --rm debug --image=busybox --restart=Never -- nslookup kubernetes.default

# View CoreDNS config
kubectl get configmap coredns -n kube-system -o yaml
```

## 🔗 See Also

- [DNS Resilience Runbook](../ops/DNS_Based_Configuration.md)
- [Cluster Operations Runbook](../Cluster_Operations_Runbook.md)
