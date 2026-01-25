---
title: "Resource Limits and Quotas"
summary: "Managing CPU, memory, and storage resources for workloads on the Fluxibri cluster"
updated: 2026-01-20
---

# Resource Limits and Quotas

This guide explains how to properly configure CPU, memory, and storage resources for your workloads on the Fluxibri cluster, ensuring fair allocation and preventing resource starvation.

## Quick Reference

```yaml
# Pod with resource requests and limits
apiVersion: v1
kind: Pod
metadata:
  name: my-app
spec:
  containers:
  - name: app
    image: my-app:latest
    resources:
      requests:
        cpu: "100m"           # Minimum CPU needed
        memory: "256Mi"       # Minimum memory needed
      limits:
        cpu: "1"              # Maximum CPU allowed
        memory: "512Mi"       # Maximum memory allowed
```

## Understanding Requests vs Limits

### Requests (Guaranteed Allocation)
- **CPU requests**: Minimum CPU guaranteed to your pod
- **Memory requests**: Minimum memory guaranteed to your pod
- Used by scheduler to find suitable nodes
- Pods can exceed requests if resources available (up to limits)

**Example:** `cpu: "500m"` = 0.5 CPU cores (1000m = 1 full core)

### Limits (Hard Ceiling)
- **CPU limits**: Pod will be throttled if it exceeds this
- **Memory limits**: Pod will be OOMKilled if it exceeds this
- Must be >= requests (typically 2-3x requests for flexibility)

**Important:** Pod crashes if memory limit is exceeded. Choose limits carefully.

## Recommended Resource Profiles

### By Workload Type

#### Micro Services (UI, API gateways)
```yaml
requests:
  cpu: "50m"
  memory: "64Mi"
limits:
  cpu: "200m"
  memory: "256Mi"
```

#### Small Services (Background workers, cron jobs)
```yaml
requests:
  cpu: "100m"
  memory: "256Mi"
limits:
  cpu: "500m"
  memory: "512Mi"
```

#### Medium Services (Databases, message queues)
```yaml
requests:
  cpu: "200m"
  memory: "512Mi"
limits:
  cpu: "1000m"
  memory: "1Gi"
```

#### Large Services (ML inference, heavy computation)
```yaml
requests:
  cpu: "500m"
  memory: "1Gi"
limits:
  cpu: "2000m"
  memory: "4Gi"
```

#### GPU Workloads (CUDA compute)
```yaml
requests:
  cpu: "1000m"
  memory: "2Gi"
  nvidia.com/gpu: "1"      # GPU resource
limits:
  cpu: "2000m"
  memory: "4Gi"
  nvidia.com/gpu: "1"
```

## ResourceQuotas for Namespaces

Enforce total resource limits per namespace to prevent any single project from consuming all cluster resources.

### Setting Up Namespace Quotas

```bash
# Create namespace with quotas
kubectl create namespace my-project
```

```yaml
# quota.yaml
apiVersion: v1
kind: ResourceQuota
metadata:
  name: my-project-quota
  namespace: my-project
spec:
  hard:
    requests.cpu: "4"           # Max 4 CPU cores for entire namespace
    requests.memory: "8Gi"      # Max 8GB memory for entire namespace
    limits.cpu: "8"             # Max 8 CPU cores (limits)
    limits.memory: "16Gi"       # Max 16GB memory (limits)
    pods: "50"                  # Max 50 pods in namespace
    persistentvolumeclaims: "5" # Max 5 storage claims
```

Apply the quota:
```bash
kubectl apply -f quota.yaml
```

Verify:
```bash
kubectl describe resourcequota my-project-quota -n my-project
```

## Checking Resource Usage

### View Current Usage
```bash
# Pod resource usage (requires metrics-server)
kubectl top pods -n my-project

# Node resource usage
kubectl top nodes

# Detailed resource usage
kubectl describe node <node-name> | grep -A 5 "Allocated resources"
```

### View Quotas and Usage
```bash
# Show quota status
kubectl get resourcequota -n my-project -o wide

# Detailed quota info
kubectl describe resourcequota my-project-quota -n my-project
```

## Priority Classes for Critical Workloads

If certain workloads are critical, use `PriorityClass` to ensure they get scheduled even when resources are tight.

```yaml
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata:
  name: critical-service
value: 1000                 # Higher value = higher priority
globalDefault: false
description: "For mission-critical services"
```

Use in pod spec:
```yaml
apiVersion: v1
kind: Pod
metadata:
  name: critical-app
spec:
  priorityClassName: critical-service
  containers:
  - name: app
    image: my-app:latest
```

## LimitRanges for Container Defaults

Define default resource requests/limits if pods don't specify them.

```yaml
apiVersion: v1
kind: LimitRange
metadata:
  name: default-limits
  namespace: my-project
spec:
  limits:
  - type: Container
    default:
      cpu: "200m"
      memory: "256Mi"
    defaultRequest:
      cpu: "50m"
      memory: "64Mi"
    min:
      cpu: "10m"
      memory: "32Mi"
    max:
      cpu: "2000m"
      memory: "4Gi"
```

## Best Practices

### For External Projects

1. **Always set requests AND limits** in your manifests
   - Requests ensure scheduler can find space
   - Limits prevent runaway processes

2. **Start conservative, measure, adjust**
   ```bash
   # Deploy with initial guess
   kubectl top pods -n my-project --containers

   # Monitor for 1-2 days
   # Adjust if seeing throttling (CPU) or OOMKilled (memory)
   ```

3. **Document your resource assumptions**
   - Add comments explaining why you chose specific values
   - This helps when troubleshooting performance

4. **Use namespace quotas to prevent conflicts**
   - Protects your project from other tenants
   - Also protects cluster from your runaway workloads

5. **For stateful services (databases), be generous with memory**
   - Memory limits cause crashes (OOMKilled)
   - Throttling CPU is better than crashing

6. **Monitor over time**
   - Use Grafana/Prometheus to track usage
   - Adjust as traffic patterns change

## Troubleshooting

### Pod Stuck in "Pending" State
Check if quota or node resources are exhausted:
```bash
kubectl describe pod <pod-name> -n <namespace>
# Look for "Insufficient cpu" or "Insufficient memory"
```

Solution:
```bash
# Check quota usage
kubectl describe resourcequota -n <namespace>

# Check node resources
kubectl describe nodes

# Increase quota or reduce pod requests
```

### Pod Frequently OOMKilled
Pod is exceeding memory limit:
```bash
# Check events
kubectl describe pod <pod-name> -n <namespace>

# See memory usage
kubectl top pod <pod-name> -n <namespace> --containers
```

Solution:
```bash
# Increase memory limit in deployment
# Edit and increase memory limit by 50%
kubectl set resources deployment/<name> -n <namespace> --limits=memory=1Gi
```

### Pod Being Throttled (Slow Performance)
Pod is exceeding CPU limit:
```bash
# Check if CPU is being throttled (requires metrics)
kubectl top pod <pod-name> -n <namespace> --containers
```

Solution:
```bash
# Increase CPU limit
kubectl set resources deployment/<name> -n <namespace> --limits=cpu=1
```

## Integration with Fluxibri Cluster

### Current Cluster Quotas
The Fluxibri cluster currently has no namespace-level quotas enforced. Each project should define its own `ResourceQuota`.

### Recommended Per-Project Quotas
For typical external projects on the Fluxibri cluster:
```yaml
requests.cpu: "2"
requests.memory: "4Gi"
limits.cpu: "4"
limits.memory: "8Gi"
pods: "20"
```

Increase if your project needs more resources (coordinate with cluster admins).

## See Also

- [Kubernetes Resource Management Docs](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/)
- [ResourceQuota Documentation](https://kubernetes.io/docs/concepts/policy/resource-quotas/)
- [Service Endpoints](../../3_reference/Service_Endpoints.md) - Check available resources
- [Cluster Operations Runbook](./Cluster_Operations_Runbook.md) - Monitor cluster health
