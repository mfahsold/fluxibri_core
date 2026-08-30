---
title: "K3s Cluster Hardening Guide"
summary: "Desired controls, evidence, and safe application order for the Fluxibri K3s security boundary"
updated: 2026-08-30
---

# K3s Cluster Hardening Guide

**Status:** Reference checklist, not a live security attestation.

The current Kubernetes/K3s version, topology, workloads, and observed health belong to [`deploy/k3s/CLUSTER_STATE.md`](../../deploy/k3s/CLUSTER_STATE.md). Security manifests define desired state; only current validation and runtime evidence show whether a control is effective.

## Sources of truth

| Concern | Owner |
|---|---|
| Pod Security Standards | `deploy/k3s/security/pod-security-standards.yaml` |
| ResourceQuota and LimitRange | `deploy/k3s/security/resource-quotas.yaml` |
| NetworkPolicy | `deploy/k3s/security/network-policies.yaml` |
| RBAC | `deploy/k3s/security/rbac-restricted.yaml` |
| Rendered security bundle | `deploy/k3s/security/kustomization.yaml` |
| Runtime validation | `deploy/k3s/security/validate-hardening.sh` |
| Repository GDPR audit | `scripts/ops/audit_gdpr.sh` |
| Security policy/reporting | [`SECURITY.md`](../../SECURITY.md) |

Do not copy namespace counts, cluster capacity, version numbers, or live pass/fail results into this guide.

## Desired control set

Each deployment must verify, rather than assume:

- appropriate Pod Security Admission labels and documented exceptions;
- resource requests/limits plus quotas that match current capacity and workload priorities;
- default-deny network boundaries with explicit DNS, observability, storage, inference, and egress paths;
- least-privilege service accounts and minimal cluster-admin bindings;
- encrypted transport at every exposed boundary;
- protected secret storage, rotation, and restore procedures;
- API audit policy, bounded retention, and protected log access;
- image provenance, immutable production references, and vulnerability handling;
- backup/restore evidence for control-plane and persistent application data.

A checked box in an old review is not evidence for the current cluster.

## Safe review and apply sequence

Inspect context and current state first:

```bash
kubectl config current-context
kubectl cluster-info
kubectl get nodes -o wide
kubectl get ns
kubectl get networkpolicy,resourcequota,limitrange -A
kubectl get clusterrolebinding
```

Render and review before mutation:

```bash
make -C deploy/k3s validate
kubectl kustomize deploy/k3s/security > /tmp/fluxibri-security-rendered.yaml
kubectl diff -k deploy/k3s/security
```

`kubectl diff` may return a nonzero status when differences exist; inspect the output rather than treating all nonzero results as identical. Do not apply with unresolved placeholders, an unexpected context, or an unexplained deletion.

The targeted apply is explicit and mutating:

```bash
kubectl apply -k deploy/k3s/security
bash deploy/k3s/security/validate-hardening.sh
make -C deploy/k3s health
```

Capture the reviewed commit, kube-context, rendered digest, diff, apply output, and validation report. A script exit code is evidence only for what that script actually checks.

## Pod Security Admission

Verify effective labels and workload compatibility:

```bash
kubectl get ns -L \
  pod-security.kubernetes.io/enforce,pod-security.kubernetes.io/audit,pod-security.kubernetes.io/warn
kubectl get events -A --sort-by='.lastTimestamp'
```

Privileged device plugins, monitoring agents, or host integrations require narrowly documented exceptions. Do not weaken every namespace to accommodate one workload.

## Resource controls

Quotas must be evaluated against current allocatable capacity and actual requests, not a historical total:

```bash
kubectl get nodes -o custom-columns='NAME:.metadata.name,CPU:.status.allocatable.cpu,MEMORY:.status.allocatable.memory'
kubectl describe resourcequota -A
kubectl get pods -A -o json | jq '[
  .items[] |
  {namespace: .metadata.namespace, name: .metadata.name,
   resources: [.spec.containers[].resources]}
]'
```

Change the owning manifest, rerender, and review the diff. Avoid emergency quota edits that are not represented in Git.

## Network policy

Inventory policies and test the intended paths from representative identities:

```bash
kubectl get networkpolicy -A
kubectl describe networkpolicy -A
```

Presence of a NetworkPolicy object does not prove enforcement; the installed CNI must support it, and both allowed and denied connection tests must be recorded. Egress for web search is an explicit product capability, not evidence of an air-gapped cluster.

## RBAC

Review high privilege and test service-account permissions:

```bash
kubectl get clusterrolebinding -o json | \
  jq '.items[] | select(.roleRef.name == "cluster-admin") |
      {name: .metadata.name, subjects: .subjects}'
kubectl auth can-i --list --as=system:serviceaccount:<namespace>:<service-account>
```

Remove privilege only after identifying the workload contract and testing the narrower role. Prompt instructions are not an authorization boundary.

## Audit logging and secret encryption

These are host/control-plane operations, not ordinary manifest changes. Before altering K3s server configuration:

1. confirm the version and supported configuration keys from the installed K3s documentation/package;
2. back up the datastore and current server configuration;
3. validate the audit/encryption files and file permissions;
4. schedule an approved control-plane restart and rollback window;
5. prove API recovery, audit events, secret read/write, and backup restore afterward.

Do not paste encryption keys into Git or command output. Do not claim encryption or audit coverage solely because an example file exists.

## Compliance evidence

Run the repository audit and retain its output with runtime security evidence:

```bash
bash scripts/ops/audit_gdpr.sh
```

GDPR, SOC 2, or CIS compliance requires scoped legal/control assessment, current runtime evidence, accountable ownership, and remediation tracking. This guide supplies technical checks; it is not certification.

## Rollback

Before apply, preserve the rendered previous resources and the live diff. Roll back only the reviewed security change through Git/Kustomize, then rerun validation and both positive/negative access tests. Never broadly delete policies or namespaces to recover connectivity; isolate the failing rule and restore the last reviewed owner state.

## Related documentation

- [Security policy](../../SECURITY.md)
- [Security module](../../deploy/k3s/security/README.md)
- [Dynamic cluster state](../../deploy/k3s/CLUSTER_STATE.md)
- [GitOps disaster recovery](../2_how-to/ops/GitOps_Disaster_Recovery.md)
- [Project Definition of Done](../5_development/Project_Definition_of_Done.md)
