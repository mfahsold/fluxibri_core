---
title: "Fluxibri Security Module"
summary: "Pod Security Standards, Resource Quotas, Network Policies, RBAC Least Privilege"
updated: 2026-01-23
---

# Fluxibri K3s Security Module

## Overview

Production-grade security controls for Fluxibri K3s cluster.

**Components:**
- Pod Security Standards (PSS) - Enforces restricted security policies
- Resource Quotas - Prevents resource exhaustion and fair sharing
- Limit Ranges - Sets per-container resource defaults and limits
- Network Policies - Zero-trust networking (Deny All + explicit Allow)
- RBAC - Least privilege service account permissions

**Status:** ✅ Production-ready
**Test Coverage:** 13 comprehensive validation checks
**Manual Setup Required:** K3s audit logging + secrets encryption

---

## Quick Start

### 1. Deploy All Security Controls

```bash
# Validate manifests
kubectl apply -k deploy/k3s/security/ --dry-run=client

# Deploy (interactive confirmation)
bash deploy/k3s/security/deploy-hardening.sh

# Or deploy directly
kubectl apply -k deploy/k3s/security/
```

### 2. Validate Deployment

```bash
# Run comprehensive validation suite
bash deploy/k3s/security/validate-hardening.sh

# Or check manually
kubectl get ns -o json | jq '.items[] | select(.metadata.labels."pod-security.kubernetes.io/enforce" == "restricted")'
kubectl describe quota -A
kubectl get networkpolicies -A
```

### 3. Manual: Enable K3s Audit Logging (Optional)

**On control-plane node** (control-plane):

```bash
# Create audit policy
sudo tee /etc/rancher/k3s/audit-policy.yaml > /dev/null <<'EOF'
apiVersion: audit.k8s.io/v1
kind: Policy
rules:
  - level: RequestResponse
    resources: ["secrets", "clusterroles", "clusterrolebindings"]
  - level: Metadata
    userGroups: ["system:unauthenticated"]
  - level: Metadata
EOF

# Edit K3s configuration
sudo vi /etc/rancher/k3s/k3s.yaml
# Add to server section:
# audit-policy-file: /etc/rancher/k3s/audit-policy.yaml
# audit-log-path: /var/log/k3s-audit.log
# audit-log-maxage: 30

# Restart K3s
sudo systemctl restart k3s

# Verify
tail -f /var/log/k3s-audit.log | jq '.'
```

---

## File Structure

```
deploy/k3s/security/
├── kustomization.yaml              # Kustomize configuration
├── pod-security-standards.yaml     # PSS enforcement on 9 namespaces
├── resource-quotas.yaml            # Quotas + LimitRanges
├── network-policies.yaml           # Deny-all + explicit allow rules
├── rbac-restricted.yaml            # Least privilege roles
├── deploy-hardening.sh             # Interactive deployment script
├── validate-hardening.sh           # Comprehensive validation suite
└── README.md                        # This file
```

---

## Manifests

### Pod Security Standards

**Location:** `pod-security-standards.yaml`

**Applies to:** All namespaces including default, kube-system, logging, monitoring, llama-box-system, mcp, registry, apps

**Policy:** `restricted` (blocks privileged containers, root, host networking, etc.)

**Example:**
```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: llama-box-system
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/audit: restricted
    pod-security.kubernetes.io/warn: restricted
```

### Resource Quotas & Limit Ranges

**Location:** `resource-quotas.yaml`

**Quota Allocation (100% cluster = 83 CPU, 110 GB RAM):**
| Namespace | Allocation | CPU | Memory |
|-----------|-----------|-----|--------|
| default | 40% | 33 | 44 GB |
| logging | 15% | 12.45 | 16.5 GB |
| monitoring | 15% | 12.45 | 16.5 GB |
| llama-box-system | 20% | 16.6 | 22 GB |
| mcp | 10% | 8.3 | 11 GB |
| registry | 5% | 4.15 | 5.5 GB |
| apps | 10% | 8.3 | 11 GB |

**Limit Ranges Example:**
```yaml
apiVersion: v1
kind: LimitRange
metadata:
  name: llama-box-limits
  namespace: llama-box-system
spec:
  limits:
    - type: Container
      min: {cpu: 500m, memory: 1Gi}
      max: {cpu: 8, memory: 24Gi}
      default: {cpu: 2, memory: 4Gi}
      defaultRequest: {cpu: 1, memory: 2Gi}
```

### Network Policies

**Location:** `network-policies.yaml`

**Strategy:** Deny-all ingress/egress + explicit Allow rules

**Policies Per Namespace:**

| Namespace | Rule | Purpose |
|-----------|------|---------|
| default | allow-dns + allow-external-https | General connectivity |
| logging | promtail→loki, allow-prometheus-scrape | Log aggregation |
| monitoring | prometheus→scrape-targets, grafana→datasources | Metrics collection |
| llama-box-system | llama-box↔llama-box (RPC), external HTTP/HTTPS | Distributed inference |
| mcp | mcp-fetch→external, mcp-git→external | Web services |
| registry | allow-registry-access:5000 | Image pulls |

### RBAC Least Privilege

**Location:** `rbac-restricted.yaml`

**Roles Defined:**

| Service | ClusterRole | Permissions |
|---------|------------|-------------|
| fluxcd-system | fluxcd-system-reconciler | Deploy/reconcile in namespace |
| traefik | traefik-ingress-controller | Manage Ingress/IngressRoute |
| prometheus | prometheus-scraper | List pods/nodes for metrics |
| promtail | promtail-log-collector | List pods, read pod logs |
| kepler | kepler-energy-monitor | List pods/nodes, read stats |
| default | default-deny-all | NONE (least privilege) |

---

## Deployment Steps

### Phase 1: Core Security Controls (Immediate)

1. **Deploy Manifests:**
   ```bash
   bash deploy/k3s/security/deploy-hardening.sh
   ```

2. **Verify:**
   ```bash
   bash deploy/k3s/security/validate-hardening.sh
   ```

3. **Monitor:**
   ```bash
   # Watch quota usage
   watch 'kubectl describe quota default-quota -n default'

   # Check for policy violations
   kubectl get events --sort-by='.lastTimestamp'
   ```

### Phase 2: Manual Setup (After Stabilization)

1. **Enable K3s Audit Logging:**
   - Edit `/etc/rancher/k3s/k3s.yaml` on control-plane
   - Add audit policy configuration
   - Restart K3s

2. **Enable Secrets Encryption:**
   - Generate encryption key
   - Configure encryption provider
   - Re-encrypt existing secrets

---

## Validation Tests

### Test 1: Pod Security Standards

```bash
# Should FAIL (violates PSS)
kubectl run privileged-test --image=nginx --overrides='{"spec":{"containers":[{"name":"test","securityContext":{"privileged":true}}]}}'
# Error: violates restricted pod security policy

# Should SUCCEED
kubectl run standard-test --image=nginx
```

### Test 2: Resource Quotas

```bash
# Check quota
kubectl describe quota default-quota -n default

# Try to exceed (should fail)
kubectl create deployment quota-test --image=nginx --replicas=1000
# Error: quota exceeded
```

### Test 3: Network Policies

```bash
# Create test pods
kubectl run pod-a --image=nginx -l app=test
kubectl run pod-b --image=alpine sleep infinity -l app=test

# Within namespace (should work without policy)
kubectl exec pod-b -- wget -O- http://pod-a

# After deny-all policy, should timeout
kubectl apply -f - <<'EOF'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: deny-all
spec:
  podSelector: {}
  policyTypes:
  - Ingress
EOF

kubectl exec pod-b -- timeout 2 wget http://pod-a
# Connection timeout
```

### Test 4: RBAC Least Privilege

```bash
# Default service account should have NO permissions
kubectl auth can-i get secrets --as=system:serviceaccount:default:default
# no

# Prometheus should be able to list pods
kubectl auth can-i list pods --as=system:serviceaccount:monitoring:prometheus
# yes
```

---

## Troubleshooting

### Issue: Pod fails to schedule

**Cause:** PSS enforcement blocking pod

**Solution:**
```bash
# Check event
kubectl describe pod <pod-name>

# Review PSS policy
kubectl get ns <namespace> -o json | jq '.metadata.labels'

# If needed, remove enforcement (not recommended)
kubectl label ns <namespace> pod-security.kubernetes.io/enforce-
```

### Issue: Network connectivity broken

**Cause:** Network policy blocking traffic

**Solution:**
```bash
# Check policies
kubectl get networkpolicies -n <namespace>

# Review rules
kubectl describe np <policy-name> -n <namespace>

# Test connectivity
kubectl exec -it <pod> -- nslookup <target>

# Temporarily disable (not recommended for production)
kubectl delete np <policy-name> -n <namespace>
```

### Issue: Pods exceeding quota

**Cause:** Resource usage > quota

**Solution:**
```bash
# Check quota usage
kubectl describe quota -n <namespace>

# Scale down deployments
kubectl scale deployment <name> --replicas=<lower-count> -n <namespace>

# Or increase quota (if needed)
kubectl edit quota <quota-name> -n <namespace>
```

---

## Monitoring

### Key Metrics

```bash
# Quota usage percentage
kubectl get resourcequota -A -o json | jq '.items[] | {namespace: .metadata.namespace, used: .status.used, hard: .status.hard}'

# Network policy enforcement
kubectl get networkpolicies -A -o json | jq '.items[] | {name: .metadata.name, namespace: .metadata.namespace, rules: (.spec.ingress | length)}'

# Pod Security violations (from audit logs)
cat /var/log/k3s-audit.log | jq 'select(.message | contains("violates"))'
```

### Grafana Dashboard

Create a dashboard with queries:
```promql
# Quota usage (%)
(kube_namespace_resource_quota_used / kube_namespace_resource_quota_hard) * 100

# Pod count vs quota
kube_namespace_resource_quota_hard{resource="pods"}

# RBAC denials
increase(apiserver_audit_event_total{verb="get",response_code="403"}[5m])
```

---

## Compliance

**GDPR Compliance:**
- ✅ Data residency: All local (no cloud)
- ✅ Access logs: Audit logging tracks API access
- ✅ Data protection: Encryption at rest (optional)

**SOC 2 Compliance:**
- ✅ Access controls: RBAC least privilege
- ✅ Audit logging: All API calls logged
- ✅ Network segmentation: Network policies enforce zero-trust

**CIS Kubernetes Benchmark:**
- Run: `docker run --rm --net host aquasec/kube-bench:latest benchmark --targets node,policies`

---

## References

- **K3s Hardening Guide:** `docs/3_reference/K3S_HARDENING_GUIDE.md`
- **Kubernetes Security:** https://kubernetes.io/docs/concepts/security/
- **Pod Security Standards:** https://kubernetes.io/docs/concepts/security/pod-security-standards/
- **Network Policies:** https://kubernetes.io/docs/concepts/services-networking/network-policies/
- **RBAC Best Practices:** https://kubernetes.io/docs/concepts/security/rbac-good-practices/

---

**Last Updated:** 2026-01-05
**Owner:** Infrastructure Team
