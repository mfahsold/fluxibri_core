---
title: "Security & Privacy Model"
summary: "Fluxibri cluster security architecture, multi-tenant isolation, and compliance"
updated: 2026-01-20
---

# Security & Privacy Model

The Fluxibri cluster implements defense-in-depth security with multiple isolation layers to support both internal operations and external project deployments safely.

## Security Principles

1. **Defense in Depth** - Multiple layers of protection
2. **Least Privilege** - Minimal permissions for all actors
3. **Namespace Isolation** - Logical separation for multi-tenancy
4. **Zero Trust** - Verify all access, encrypt all traffic
5. **Auditability** - Log all significant actions

## Core Security Components

### 1. Pod Security Standards (PSS)

Enforces container hardening:

```yaml
# Namespace with restricted PSS
apiVersion: v1
kind: Namespace
metadata:
  name: project-alpha
  labels:
    pod-security.kubernetes.io/enforce: restricted
```

**Restricted PSS enforces:**
- ✅ No privileged containers
- ✅ No root access by default
- ✅ Read-only root filesystem
- ✅ Limited Linux capabilities
- ✅ No host networking

### 2. Role-Based Access Control (RBAC)

ServiceAccounts + Roles + RoleBindings enforce permissions.

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: my-app
  namespace: my-project
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-app-role
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "list"]  # Minimal permissions only
---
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

**Key Principle:** Default deny, explicit allow only.

### 3. Network Policies

Control network traffic between pods and namespaces.

```yaml
# Deny all ingress by default
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: deny-all-ingress
  namespace: my-project
spec:
  podSelector: {}
  policyTypes:
  - Ingress

---
# Allow only from ingress controller
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-ingress-controller
  namespace: my-project
spec:
  podSelector:
    matchLabels:
      app: web-service
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: ingress-nginx
    ports:
    - protocol: TCP
      port: 8080
```

### 4. Secrets Management

Kubernetes Secrets are encrypted at rest (RBAC-protected):

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: my-credentials
  namespace: my-project
type: Opaque
stringData:
  password: "secret-password"
  api-key: "secret-key"
```

**Protection:**
- 🔒 Base64-encoded (not encrypted by default - use encryption provider)
- 🔐 RBAC-protected (only authorized ServiceAccounts can read)
- ✅ Can be encrypted at rest with kms/aescbc provider
- ✅ Never log secrets

**Best Practices:**
- Store secrets in Kubernetes Secrets, not ConfigMaps
- Rotate secrets regularly
- Use sealed-secrets or external secret management (Vault) for GitOps

### 5. Encryption in Transit

**TLS/mTLS:**
- ✅ All external traffic via HTTPS (Traefik/ingress)
- ✅ Internal cluster communication can use mTLS
- ✅ Service-to-service communication encrypted

**Example Ingress with TLS:**
```yaml
apiVersion: networking.k8s.io/v1beta1
kind: Ingress
metadata:
  name: secure-ingress
  namespace: my-project
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
spec:
  tls:
  - hosts:
    - my-service.example.com
    secretName: my-service-tls
  rules:
  - host: my-service.example.com
    http:
      paths:
      - path: /
        backend:
          serviceName: my-service
          servicePort: 8080
```

### 6. Audit Logging

Kubernetes API audit logs track all API access:

```bash
# View audit events (if enabled in kube-apiserver)
kubectl logs -n kube-system -l component=kube-apiserver | grep AuditEvent

# Check for suspicious activity:
# - Unauthorized access attempts
# - Permission escalation attempts
# - Data exfiltration
```

**Captured Events:**
- Who accessed what resource
- When and from where
- Success/failure status
- Change operations (create, update, delete)

### 7. Resource Quotas

Prevent denial-of-service via resource exhaustion:

```yaml
apiVersion: v1
kind: ResourceQuota
metadata:
  name: my-project-quota
  namespace: my-project
spec:
  hard:
    requests.cpu: "2"
    requests.memory: "4Gi"
    pods: "20"
```

## Multi-Tenant Isolation Model

Each external project gets:

| Layer | Isolation | Mechanism |
|-------|-----------|-----------|
| **Logical** | Namespace | Each project in `namespace: project-name` |
| **Identity** | ServiceAccount | `project-app` for each project |
| **Permissions** | RBAC | Role + RoleBinding, minimal permissions |
| **Network** | NetworkPolicy | Deny-all + explicit allow rules |
| **Resources** | Quotas | CPU/memory/storage limits per namespace |
| **Storage** | PVC | Namespace-bound, no cross-access |
| **Secrets** | RBAC | Only authorized ServiceAccounts can read |

**Result:** Projects cannot interfere with each other.

## Security Boundaries

### What's Protected
✅ Inter-pod communication (NetworkPolicy)
✅ API access (RBAC)
✅ Data at rest (Secret RBAC)
✅ Data in transit (TLS)
✅ Resource exhaustion (Quotas)

### What Requires Additional Security
⚠️ Physical node access (handled by infrastructure)
⚠️ Cluster API encryption (depends on kube-apiserver config)
⚠️ Secret encryption at rest (requires kms provider)
⚠️ Monitoring/alerting (requires external systems)

## Compliance

### GDPR Compliance
- 🔒 Data encryption in transit (TLS/mTLS)
- 🔒 Data protection via RBAC
- 📋 Audit logging for data access
- 🧹 Data deletion via namespace deletion

**For GDPR compliance:**
- Document data flows (see `docs/6_business/`)
- Implement data retention policies
- Enable audit logging
- Regular security reviews

## Security Checklist for New Projects

- [ ] Dedicated namespace created
- [ ] ServiceAccount created (not using default)
- [ ] RBAC Role defined with minimal permissions
- [ ] RoleBinding connects Role to ServiceAccount
- [ ] NetworkPolicies deny-all + explicit allow
- [ ] ResourceQuota set for namespace
- [ ] Pod Security Standards enforced (restricted)
- [ ] TLS enabled for external traffic
- [ ] Secrets stored as Kubernetes Secrets (not ConfigMaps)
- [ ] Regular RBAC review scheduled

## Threat Model & Mitigations

### Threat: Unauthorized API Access
**Mitigation:** RBAC with least-privilege principle
```bash
# Verify access
kubectl auth can-i get pods --as=system:serviceaccount:project-alpha:app
```

### Threat: Cross-Namespace Data Access
**Mitigation:** Namespace isolation + RBAC
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-role
  namespace: project-alpha
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get"]  # Only own namespace secrets
```

### Threat: Pod-to-Pod Lateral Movement
**Mitigation:** NetworkPolicies
```yaml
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

### Threat: Resource Exhaustion DoS
**Mitigation:** ResourceQuotas + LimitRanges
```yaml
apiVersion: v1
kind: ResourceQuota
metadata:
  name: quota
  namespace: project-alpha
spec:
  hard:
    requests.memory: "4Gi"
```

### Threat: Container Escape
**Mitigation:** Pod Security Standards
```yaml
pod-security.kubernetes.io/enforce: restricted
```

## Incident Response

### Security Event Investigation
```bash
# 1. Check API audit logs
kubectl logs -n kube-system -l component=kube-apiserver | grep <suspicious-user>

# 2. Check pod events
kubectl describe pod <pod-name> -n <namespace>

# 3. Check RBAC permissions
kubectl get rolebinding -n <namespace>
kubectl describe rolebinding <binding-name> -n <namespace>

# 4. Check recent changes
kubectl rollout history deployment/<name> -n <namespace>
```

### Containment Steps
```bash
# 1. Isolate affected namespace
kubectl patch networkpolicy deny-all-ingress -n <namespace> --type=merge \
  -p '{"spec":{"egress":[{"to":[]}]}}'

# 2. Revoke suspicious ServiceAccount
kubectl delete rolebinding <binding-name> -n <namespace>

# 3. Review and audit
kubectl logs -n <namespace> --all-containers=true --timestamps=true
```

## Related Documentation

- [RBAC Configuration Guide](../2_how-to/ops/RBAC_Configuration_Guide.md) - Setup & examples
- [Multi-Tenant Isolation](../2_how-to/secure/Multi_Tenant_Isolation.md) - Complete isolation setup
- [Resource Limits and Quotas](../2_how-to/ops/Resource_Limits_and_Quotas.md) - Resource management
- [TLS Documentation Hub](../2_how-to/secure/TLS_Documentation_Hub.md) - Encryption setup
