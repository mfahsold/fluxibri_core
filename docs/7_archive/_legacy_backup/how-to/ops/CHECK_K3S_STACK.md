---
title: "K3s Stack Health Check Guide"
summary: "How to verify the health of the Fluxibri K3s cluster using the automated check script."
updated: 2025-11-20
---

# K3s Stack Health Check Guide

This guide explains how to use the `scripts/checks/check_k3s_stack.sh` script to verify the operational status of the Fluxibri K3s cluster, including the KubeAI operator and critical deployments.

## Prerequisites

Before running the check, ensure you have:

1.  **kubectl** installed on your machine.
2.  **Cluster Access**: A valid `~/.kube/config` file pointing to the Fluxibri cluster.
    *   Test with: `kubectl cluster-info`
    *   If using VPN, ensure you can reach the master node IP (e.g., `192.168.1.11` or `192.168.1.13`).

## Running the Health Check

The health check is automated via a bash script. Run it from the repository root:

```bash
bash scripts/checks/check_k3s_stack.sh
```

## What It Checks

The script performs the following validations in order:

### 1. Cluster Connectivity
*   **Check:** Can `kubectl` talk to the API server?
*   **Failure:** Indicates network issues (VPN, firewall) or invalid kubeconfig.

### 2. Node Status
*   **Check:** Are all registered nodes in `Ready` state?
*   **Failure:** A node is down, K3s agent is stopped, or resource pressure (disk/memory) is high.

### 3. Critical Namespaces
*   **Check:** Do `kubeai-system`, `fluxibri-system`, and `kube-system` exist?
*   **Failure:** Cluster might be uninitialized or critical manifests were not applied.

### 4. KubeAI CRDs
*   **Check:** Is the `models.kubeai.org` Custom Resource Definition present?
*   **Failure:** KubeAI operator is not installed or failed to register CRDs.

### 5. Critical Deployments
*   **Check:** Are the following deployments running with >0 ready replicas?
    *   `traefik` (Ingress controller)
    *   `kubeai-operator` (Model orchestration)
    *   `coredns` (Cluster networking)
*   **Failure:** Pods are crashing, pending, or image pull failed.

## Troubleshooting Failures

### "Cannot connect to Kubernetes cluster"
*   **Verify VPN:** Are you connected to the Fluxibri VPN?
*   **Check IP:** Can you ping the master node?
*   **Check Config:** Is `KUBECONFIG` environment variable set correctly?

### "Node Not Ready"
*   **SSH into Node:** Check `systemctl status k3s-agent`.
*   **Check Logs:** `journalctl -u k3s-agent -f`.
*   **Disk Space:** Ensure `/var/lib/rancher/k3s` has space.

### "Deployment has 0 ready replicas"
*   **Describe Pod:** `kubectl describe pod -n <namespace> -l app=<name>`
*   **Check Events:** Look for `ImagePullBackOff`, `CrashLoopBackOff`, or `Insufficient cpu/memory`.

## Automated Usage

This script is designed to be CI-friendly. It exits with code `0` on success and `1` on failure, making it suitable for:
*   Pre-deployment checks
*   Cron-based monitoring
*   CI/CD pipelines

---
*For deep-dive debugging, refer to `COORDINATOR_RECOVERY_GUIDE.md`.*
