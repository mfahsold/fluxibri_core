---
title: "Multi-Tenant Isolation Guide"
summary: "Securing and isolating external projects on the Fluxibri shared cluster"
updated: 2026-01-20
---

# Multi-Tenant Isolation Guide

This guide ensures that external projects (tenants) on the Fluxibri cluster are properly isolated from each other and from cluster infrastructure.

## Key Isolation Layers

1. **Namespace Isolation** - Logical separation
2. **RBAC (Role-Based Access Control)** - Permission boundaries
3. **Network Policies** - Network traffic control
4. **Resource Quotas** - Prevent resource hogging
5. **Storage Isolation** - Persistent data separation
6. **Pod Security Standards** - Container hardening

## Layer 1: Namespace Isolation

Each external project gets a **dedicated namespace**.

### Create Project Namespace

```bash
# Create namespace
kubectl create namespace project-alpha

# Label the namespace (for identification)
kubectl label namespace project-alpha \
  project=project-alpha \
  tenant-type=external \
  created=2026-01-20
```

### Namespace Isolation Properties

Namespaces provide:
- ✅ DNS separation (services are `service-name.namespace.svc.cluster.local`)
- ✅ Default network isolation in most CNI plugins
- ✅ RBAC boundary (roles are namespace-scoped by default)
- ❌ NOT complete network isolation (use NetworkPolicies for that)
- ❌ NOT storage isolation (use StorageClass/PVC carefully)

## Layer 2: RBAC - Principle of Least Privilege

### ServiceAccount Setup

Each project gets a dedicated ServiceAccount (not the default one).

```yaml
# service-account.yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: project-alpha-app
  namespace: project-alpha
  annotations:
    description: "ServiceAccount for Project Alpha application"
```

### Minimal Role Template

```yaml
# role.yaml - Only permissions needed, nothing more
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: project-alpha-role
  namespace: project-alpha
rules:
# Read-only access to needed resources
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["services"]
  verbs: ["get", "list"]
# Pod management for own deployments
- apiGroups: ["apps"]
  resources: ["deployments", "statefulsets"]
  verbs: ["get", "list", "watch", "create", "update", "patch"]
# Storage management
- apiGroups: [""]
  resources: ["persistentvolumeclaims"]
  verbs: ["get", "list", "create"]
# Events (for debugging)
- apiGroups: [""]
  resources: ["events"]
  verbs: ["get", "list", "watch"]
```

### RoleBinding

```yaml
# rolebinding.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: project-alpha-binding
  namespace: project-alpha
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: project-alpha-role
subjects:
- kind: ServiceAccount
  name: project-alpha-app
  namespace: project-alpha
```

### ⚠️ Forbidden Permissions

Never grant:
- ❌ `secrets: get, list` - Would expose all cluster secrets
- ❌ `rolebindings: *` - Would allow escalating own permissions
- ❌ `namespaces: delete` - Would destroy namespace
- ❌ `clusterroles: *` - Would affect other namespaces
- ❌ `nodes: *` - Would access cluster infrastructure
- ❌ `persistentvolumes: *` - Would access cluster storage

## Layer 3: Network Policies - Traffic Control

### Deny-All-Ingress Default

```yaml
# deny-all-ingress.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: deny-all-ingress
  namespace: project-alpha
spec:
  podSelector: {}
  policyTypes:
  - Ingress
```

This prevents ANY pod in the namespace from receiving traffic.

### Allow Ingress from Outside (Ingress Controller)

```yaml
# allow-from-ingress-controller.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-ingress-controller
  namespace: project-alpha
spec:
  podSelector:
    matchLabels:
      app: my-web-service
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: ingress-nginx  # Or traefik namespace
    ports:
    - protocol: TCP
      port: 8080
```

### Allow DNS (Required for Service Discovery)

```yaml
# allow-dns.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: project-alpha
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
    - namespaceSelector:
        matchLabels:
          name: kube-system
    ports:
    - protocol: UDP
      port: 53
```

### Allow Internal Communication Between Pods

```yaml
# allow-inter-pod-communication.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-inter-pod
  namespace: project-alpha
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - podSelector: {}
  egress:
  - to:
    - podSelector: {}
```

### Allow External API Calls (Egress)

```yaml
# allow-external-api.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-external-api
  namespace: project-alpha
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
    - namespaceSelector: {}  # Any namespace (for external IPs)
    ports:
    - protocol: TCP
      port: 443   # HTTPS
    - protocol: TCP
      port: 80    # HTTP
    - protocol: TCP
      port: 53    # DNS
```

## Layer 4: Resource Quotas - Prevent Hogging

```yaml
# resource-quota.yaml
apiVersion: v1
kind: ResourceQuota
metadata:
  name: project-alpha-quota
  namespace: project-alpha
spec:
  hard:
    requests.cpu: "2"             # Max 2 CPU cores
    requests.memory: "4Gi"        # Max 4GB memory
    limits.cpu: "4"               # Max 4 CPU (hard limit)
    limits.memory: "8Gi"          # Max 8GB (hard limit)
    pods: "20"                    # Max 20 pods
    persistentvolumeclaims: "3"   # Max 3 storage volumes
```

Verify quota:
```bash
kubectl describe resourcequota project-alpha-quota -n project-alpha
```

## Layer 5: Storage Isolation

### PVC Must Specify StorageClass

```yaml
# pvc.yaml - Explicitly specify storage class
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: project-alpha-data
  namespace: project-alpha
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path  # Explicitly set
  resources:
    requests:
      storage: 1Gi
```

### Prevent PVC Access from Other Namespaces

By default, PVCs are namespace-bound (Good! ✅).

However, ensure your StorageClass doesn't allow cross-namespace access:

```bash
# Check StorageClass binding mode
kubectl get storageclass local-path -o yaml | grep -A 5 "VolumeBindingMode"
```

Should show: `VolumeBindingMode: WaitForFirstConsumer` or `Immediate`

## Layer 6: Pod Security Standards

### Apply Restricted Pod Security

```yaml
# kyverno-policy.yaml (if using Kyverno)
apiVersion: kyverno.io/v1
kind: ClusterPolicy
metadata:
  name: restrict-pod-security
spec:
  validationFailureAction: audit
  rules:
  - name: privileged-containers
    match:
      resources:
        kinds:
        - Pod
        selector:
          matchLabels:
            namespace: project-alpha
    validate:
      message: "Privileged containers not allowed"
      pattern:
        spec:
          containers:
          - securityContext:
              privileged: false
```

Or use Pod Security Standards (built-in):

```yaml
# Namespace with restricted PSS
apiVersion: v1
kind: Namespace
metadata:
  name: project-alpha
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/audit: restricted
```

## Complete Setup Checklist

### For Each External Project

```bash
#!/bin/bash
PROJECT_NAME="project-alpha"
NAMESPACE=$PROJECT_NAME
SA_NAME="${PROJECT_NAME}-app"

# 1. Create namespace with PSS
kubectl create namespace $NAMESPACE
kubectl label namespace $NAMESPACE pod-security.kubernetes.io/enforce=restricted

# 2. Create ServiceAccount
kubectl create serviceaccount $SA_NAME -n $NAMESPACE

# 3. Apply Role
cat <<EOF | kubectl apply -f -
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: ${PROJECT_NAME}-role
  namespace: $NAMESPACE
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "list", "watch"]
- apiGroups: ["apps"]
  resources: ["deployments"]
  verbs: ["get", "list", "watch"]
EOF

# 4. Apply RoleBinding
cat <<EOF | kubectl apply -f -
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: ${PROJECT_NAME}-binding
  namespace: $NAMESPACE
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: ${PROJECT_NAME}-role
subjects:
- kind: ServiceAccount
  name: $SA_NAME
  namespace: $NAMESPACE
EOF

# 5. Apply ResourceQuota
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: ResourceQuota
metadata:
  name: ${PROJECT_NAME}-quota
  namespace: $NAMESPACE
spec:
  hard:
    requests.cpu: "2"
    requests.memory: "4Gi"
    limits.cpu: "4"
    limits.memory: "8Gi"
    pods: "20"
EOF

# 6. Apply NetworkPolicies
# (See Layer 3 templates above)

# 7. Verify
kubectl auth can-i --list \
  --as=system:serviceaccount:${NAMESPACE}:${SA_NAME} \
  -n $NAMESPACE

echo "✅ Project $PROJECT_NAME isolated and ready"
```

## Verification

### Check Isolation

```bash
# 1. Verify ServiceAccount isolation
kubectl get sa -n project-alpha

# 2. Verify Role permissions
kubectl describe role project-alpha-role -n project-alpha

# 3. Verify no cluster-level access
kubectl auth can-i get nodes \
  --as=system:serviceaccount:project-alpha:project-alpha-app

# Should output: no

# 4. Check ResourceQuota usage
kubectl describe resourcequota project-alpha-quota -n project-alpha

# 5. Verify NetworkPolicies
kubectl get networkpolicies -n project-alpha
```

## Monitoring Isolation

### Audit Access Attempts

```bash
# View API audit logs (if enabled)
kubectl logs -n kube-system -l component=kube-apiserver | grep project-alpha

# Check for denied requests
kubectl get events -n project-alpha --sort-by='.lastTimestamp'
```

### Monitor Resource Usage

```bash
# Real-time resource usage
kubectl top pods -n project-alpha

# Check quota consumption
kubectl describe resourcequota project-alpha-quota -n project-alpha
```

## Troubleshooting Isolation

### "Forbidden" Permission Denied

```bash
# Check what permissions ServiceAccount has
kubectl auth can-i get pods \
  --as=system:serviceaccount:project-alpha:project-alpha-app \
  -n project-alpha

# Check Role
kubectl describe role project-alpha-role -n project-alpha

# Verify RoleBinding
kubectl get rolebinding -n project-alpha
```

### Pod Can't Reach Other Services

1. Check NetworkPolicy:
   ```bash
   kubectl get networkpolicy -n project-alpha
   ```

2. Test connectivity:
   ```bash
   kubectl run -it --rm debug --image=nicolaka/netshoot \
     --serviceaccount=project-alpha-app \
     -n project-alpha -- /bin/bash

   # Inside pod
   nslookup another-service.another-namespace
   curl http://another-service:8080
   ```

3. Check if service is in same/allowed namespace

### ResourceQuota Exceeded

```bash
# Check quota usage
kubectl describe resourcequota project-alpha-quota -n project-alpha

# Reduce pod requests or increase quota
kubectl edit resourcequota project-alpha-quota -n project-alpha
```

## Best Practices

1. **Namespace per Project** - Always isolate projects
2. **ServiceAccount per Application** - Never use default SA
3. **NetworkPolicies are Essential** - Default deny, explicit allow
4. **ResourceQuotas are Essential** - Prevent resource conflicts
5. **Review RBAC Regularly** - Remove unused permissions
6. **Monitor Continuously** - Track usage and access patterns
7. **Audit Everything** - Enable API audit logging
8. **Update Pod Security** - Use restricted PSS labels

## Integration with Fluxibri

### Current Fluxibri Setup
The Fluxibri cluster has:
- ✅ Traefik ingress controller (for external traffic)
- ✅ Local-path provisioner (for storage)
- ✅ Kyverno or Pod Security Standards support

### Recommended Tenant Quota
For typical external projects on Fluxibri:
```yaml
requests.cpu: "2"
requests.memory: "4Gi"
limits.cpu: "4"
limits.memory: "8Gi"
pods: "20"
```

Increase if coordinated with cluster admins.

## See Also

- [RBAC Configuration Guide](../ops/RBAC_Configuration_Guide.md) - Detailed RBAC setup
- [Resource Limits and Quotas](../ops/Resource_Limits_and_Quotas.md) - Resource management
- [TLS Documentation Hub](./TLS_Documentation_Hub.md) - Encryption for cluster
- [Kubernetes Network Policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
