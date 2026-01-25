---
title: "RBAC Configuration Guide"
summary: "Kubernetes Role-Based Access Control setup for external projects"
updated: 2026-01-20
---

# RBAC Configuration Guide

This guide explains how to set up Role-Based Access Control (RBAC) for external projects on the Fluxibri cluster. RBAC ensures that service accounts and users have only the permissions they need.

## Quick Start: Creating Access for a Project

```bash
# 1. Create namespace for your project
kubectl create namespace my-project

# 2. Create service account
kubectl create serviceaccount my-app -n my-project

# 3. Create role (permissions)
kubectl create role my-app-role -n my-project \
  --verb=get,list,watch \
  --resource=pods,services,configmaps

# 4. Bind role to service account
kubectl create rolebinding my-app-binding -n my-project \
  --role=my-app-role \
  --serviceaccount=my-project:my-app

# 5. Verify permissions
kubectl auth can-i get pods --as=system:serviceaccount:my-project:my-app -n my-project
```

## Core RBAC Concepts

### ServiceAccount
An identity for applications/processes running in pods.

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: my-app
  namespace: my-project
```

Every pod uses a ServiceAccount (default if not specified).

### Role
Set of permissions (verbs + resources) **within a namespace**.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-app-role
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["pods", "services", "configmaps"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["pods/logs"]
  verbs: ["get"]
```

### ClusterRole
Set of permissions **across all namespaces** (use sparingly).

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: read-nodes
rules:
- apiGroups: [""]
  resources: ["nodes"]
  verbs: ["get", "list", "watch"]
```

### RoleBinding
Connects a Role to a ServiceAccount/User/Group **within a namespace**.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: my-app-binding
  namespace: my-project
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: my-app-role
subjects:
- kind: ServiceAccount
  name: my-app
  namespace: my-project
```

### ClusterRoleBinding
Connects a ClusterRole to a ServiceAccount/User/Group **across cluster**.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: read-nodes-binding
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: read-nodes
subjects:
- kind: ServiceAccount
  name: my-app
  namespace: my-project
```

## Common Permission Patterns

### Read-Only Access (Deployments, Pods, Services)
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: read-only
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["pods", "services", "configmaps"]
  verbs: ["get", "list", "watch"]
- apiGroups: ["apps"]
  resources: ["deployments", "statefulsets"]
  verbs: ["get", "list", "watch"]
```

### Deployment Management (Create, Update, Delete)
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: deploy-manager
  namespace: my-project
rules:
- apiGroups: ["apps"]
  resources: ["deployments", "statefulsets"]
  verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
- apiGroups: [""]
  resources: ["pods", "services"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["configmaps", "secrets"]
  verbs: ["get", "list", "create", "update", "patch"]
```

### Storage Management (PVCs)
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: storage-manager
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["persistentvolumeclaims"]
  verbs: ["get", "list", "create", "delete", "patch", "update"]
- apiGroups: [""]
  resources: ["persistentvolumes"]
  verbs: ["get", "list"]  # Read-only access to view PVs
```

### Full Namespace Admin
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: namespace-admin
  namespace: my-project
rules:
- apiGroups: ["*"]
  resources: ["*"]
  verbs: ["*"]
```

## Setup for External Project

### Step 1: Create Dedicated Namespace
```bash
kubectl create namespace my-project
```

### Step 2: Create ServiceAccount (for applications)
```yaml
# service-account.yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: my-app
  namespace: my-project
```

```bash
kubectl apply -f service-account.yaml
```

### Step 3: Define Role with Minimal Required Permissions
```yaml
# role.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-app-role
  namespace: my-project
rules:
# What your app actually needs
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get"]  # Only if secrets needed
# Add more rules as needed
```

```bash
kubectl apply -f role.yaml
```

### Step 4: Bind Role to ServiceAccount
```yaml
# rolebinding.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: my-app-binding
  namespace: my-project
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: my-app-role
subjects:
- kind: ServiceAccount
  name: my-app
  namespace: my-project
```

```bash
kubectl apply -f rolebinding.yaml
```

### Step 5: Use ServiceAccount in Pod
```yaml
# deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app
  namespace: my-project
spec:
  replicas: 1
  selector:
    matchLabels:
      app: my-app
  template:
    metadata:
      labels:
        app: my-app
    spec:
      serviceAccountName: my-app        # Use our ServiceAccount
      containers:
      - name: app
        image: my-app:latest
        # App now runs as my-app service account
```

## Permission Verification

### Check What a ServiceAccount Can Do
```bash
# Verify specific permission
kubectl auth can-i get pods \
  --as=system:serviceaccount:my-project:my-app \
  -n my-project

# List all permissions
kubectl auth can-i --list \
  --as=system:serviceaccount:my-project:my-app \
  -n my-project
```

### Troubleshooting: Access Denied
If you get "Error from server (Forbidden)", the ServiceAccount is missing permissions:

```bash
# Check what role/binding exists
kubectl get roles -n my-project
kubectl get rolebindings -n my-project

# Check ServiceAccount
kubectl describe sa my-app -n my-project

# View role details
kubectl describe role my-app-role -n my-project
```

## Advanced: ClusterRole for Cross-Namespace Access

If your app needs to read resources across **multiple** namespaces:

```yaml
# clusterrole.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: my-app-cluster-reader
rules:
- apiGroups: [""]
  resources: ["pods", "services"]
  verbs: ["get", "list", "watch"]
---
# clusterrolebinding.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: my-app-cluster-binding
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: my-app-cluster-reader
subjects:
- kind: ServiceAccount
  name: my-app
  namespace: my-project  # Still lives in one namespace
```

⚠️ **Minimize ClusterRole usage** - Prefer Role + RoleBinding per namespace.

## API Groups Reference

Common API groups for rules:

| Group | Resources | Example |
|-------|-----------|---------|
| `""` (core) | pods, services, configmaps, secrets, namespaces | Cluster basics |
| `"apps"` | deployments, statefulsets, daemonsets | Applications |
| `"batch"` | jobs, cronjobs | Scheduled tasks |
| `"policy"` | poddisruptionbudgets | High availability |
| `"storage.k8s.io"` | storageclasses | Storage configuration |
| `"metrics.k8s.io"` | pods, nodes | Resource metrics |

## Verbs Reference

Standard Kubernetes verbs:

| Verb | Meaning |
|------|---------|
| `get` | Retrieve single resource |
| `list` | List multiple resources |
| `watch` | Stream resource changes |
| `create` | Create new resource |
| `update` | Replace entire resource |
| `patch` | Modify part of resource |
| `delete` | Delete resource |
| `deletecollection` | Delete multiple resources |
| `exec` | Execute command in pod |
| `logs` | Access pod logs |
| `port-forward` | Forward ports to pod |

## Permission Matrix for Common Tasks

| Task | Role Needed | Verbs |
|------|------------|-------|
| View pods | Role | `get, list, watch` |
| View pod logs | Role | `pods/logs: get` |
| Deploy app | Role | `deployments: create, update, patch` |
| Delete pod | Role | `pods: delete` |
| Access secrets | Role | `secrets: get` |
| Create PVC | Role | `persistentvolumeclaims: create` |
| Port-forward | ClusterRole | `pods/portforward: get, create` |
| Execute in pod | ClusterRole | `pods/exec: create` |

## Best Practices for External Projects

1. **Principle of Least Privilege**
   - Start with minimal permissions
   - Add permissions only when needed
   - Review and remove unused permissions regularly

2. **Use ServiceAccounts, Never Cluster Admin**
   - Each project gets dedicated ServiceAccount
   - Never give projects default service account or cluster-admin

3. **Namespace Isolation**
   - Keep your project in dedicated namespace
   - Resources in your namespace only visible to your project
   - Combine with NetworkPolicies for network isolation

4. **Regular Audits**
   ```bash
   # List all bindings in your namespace
   kubectl get rolebindings -n my-project

   # Check for overly permissive roles
   kubectl get roles -n my-project -o jsonpath='{.items[*].rules[?(@.verbs[*]=="*")]}'
   ```

5. **Document Permissions**
   - Add comments in your RBAC manifests explaining why each permission is needed
   - Makes future reviews easier

## Integration with Fluxibri Cluster

### Requesting New Permissions
If your project needs additional permissions:

1. Identify what resource and verb you need
2. Request from cluster admins with justification
3. Admins create minimal Role with permissions
4. You bind Role to your ServiceAccount

Example request:
```
I need to:
- Read ConfigMaps in my-project namespace (get, list, watch)
- Modify Deployments in my-project namespace (update, patch)

Reason: My CI/CD pipeline needs to update deployments when code is pushed.
```

## See Also

- [Kubernetes RBAC Docs](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [Multi-Tenant Isolation](./Multi_Tenant_Isolation.md) - Secure namespace setup
- [Resource Limits and Quotas](./Resource_Limits_and_Quotas.md) - Prevent resource hogging
- [Cluster Operations Runbook](../Cluster_Operations_Runbook.md) - Cluster management
