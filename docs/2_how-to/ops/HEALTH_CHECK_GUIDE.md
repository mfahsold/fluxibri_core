]633;E;rm docs/2_how-to/Cluster_Operations_Runbook.md;76085a31-dcdf-4759-a78e-9a463c74c945]633;C---
title: "Cluster Health Check Guide"
summary: "Manual and automated health checks for the Fluxibri K3s cluster"
updated: 2026-01-23

# Cluster Health Check Guide
updated: 2026-03-07
This guide covers both manual health checks using the `fluxibri` CLI and automated monitoring.

## 🛠️ Manual Health Checks

### 1. Unified Health Summary
The primary way to verify the cluster state is via the `fluxibri` CLI:

```bash
fluxibri cluster status
```

### 2. Service URLs Discovery
Verify all exposed endpoints are reachable:

```bash
fluxibri cluster services
```

### 3. Detailed Components Diagnosis
- **Registry NodePort:** `./scripts/ops/check-registry-nodeport.sh 127.0.0.1:30500`
- **SVC LoadBalancer:** `./scripts/ops/check-svclb-scheduling.sh`
- **CoreDNS/Node-Local-DNS:** `kubectl get pods -n kube-system -l k8s-app=kube-dns -o wide`

## 🤖 Automated Health Monitoring

The cluster includes an opt-in `infra-healthcheck` CronJob that record snapshots to a ConfigMap.

### Enabling the CronJob
Apply the overlay with the enabled annotation:

```bash
kubectl apply -k deploy/k3s/iac/overlays/infra-healthcheck
```

### Viewing Snapshots
Check the ConfigMap in the `kube-system` namespace for recent health data.
