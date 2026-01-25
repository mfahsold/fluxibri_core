---
title: "Service Troubleshooting Quick Start"
summary: "Fast diagnostic and fix procedures for broken pods/services"
updated: 2026-01-09
---

# Service Troubleshooting Quick Start

**Quick diagnostics for when a specific pod or service isn't working.**

## 🔍 Quick Diagnosis

```bash
# 1. Check pod status
kubectl get pods -A | grep <service-name>

# 2. View recent logs
kubectl logs -f <pod-name> --tail=50

# 3. Describe pod (events, conditions)
kubectl describe pod <pod-name>

# 4. Check resource usage
kubectl top pod <pod-name>
```

## 🔧 Common Fixes

### Pod in CrashLoopBackOff

```bash
# View exit reason
kubectl logs <pod-name> --previous

# Check liveness/readiness probes
kubectl describe pod <pod-name> | grep -A 5 "Liveness\|Readiness"

# Force restart
kubectl delete pod <pod-name>  # StatefulSet/Deployment will recreate
```

### Pod in ImagePullBackOff

```bash
# Check image exists in registry
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq | grep <image-name>

# Verify pull secret
kubectl get secret -n <namespace> | grep regcred

# Force pull
kubectl rollout restart deployment/<name>
```

### Pod Pending (Not Scheduled)

```bash
# Check node resources
kubectl top nodes

# View scheduling events
kubectl describe pod <pod-name> | grep -A 10 Events

# Check taints/tolerations
kubectl describe node <node-name> | grep Taints
```

### Service Not Reachable

```bash
# Check service endpoints
kubectl get endpoints <service-name>

# Test DNS resolution
kubectl run -it --rm debug --image=busybox --restart=Never -- nslookup <service-name>

# Test connection
kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- curl <service-name>:<port>
```

## 📊 Advanced Debugging

```bash
# Exec into pod
kubectl exec -it <pod-name> -- /bin/sh

# Copy logs locally
kubectl logs <pod-name> > pod-debug.log

# Stream events
kubectl get events --watch

# Check resource quotas
kubectl describe resourcequota -n <namespace>
```

## 🔗 See Also

- [CHECK_K3S_STACK.md](CHECK_K3S_STACK.md) - Full cluster health audit
- [Cluster Operations Runbook](../Cluster_Operations_Runbook.md) - Complete ops guide
- [SSH Troubleshooting](SSH_Troubleshooting_Quick_Reference.md) - Node access issues
