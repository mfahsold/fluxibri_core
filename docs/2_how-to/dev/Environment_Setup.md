---
title: "Environment Setup"
summary: "Setting up your workstation for Fluxibri development"
updated: 2026-01-23
---

# Fluxibri Environment Setup

This guide walks you through setting up your local machine to interact with the Fluxibri cluster and build multi-arch images.

**Quick path:** If you just want the commands, see the [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md).

---

## 1. Prerequisites

Ensure your local machine (Debian/Ubuntu recommended) has the following:

* **Docker 24+** with Buildx support.
* **kubectl 1.28+** for cluster management.
* **make**, **git**, **curl**, **jq**.

### Installation (Ubuntu/Debian)

```bash
# Docker
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
```

---

## 2. Cluster Access (kubeconfig)

The cluster uses self-signed certificates. To avoid SSL issues, we use `insecure-skip-tls-verify`.

### Fetch kubeconfig

Replace `<user>` and `<IP>` with your cluster details (see [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md)).

```bash
ssh <user>@<CONTROL_PLANE_IP> 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<CONTROL_PLANE_IP>/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Verify
kubectl get nodes
```

---

## 3. Registry CA Trust

Since the registry is HTTP-only or uses self-signed certs on NodePort, you might need to tell Docker to trust it.

```bash
# Force nodes to trust the registry (if you have SSH access)
bash scripts/ops/push-registries.sh
```

---

## 4. Multi-Arch Builder Setup

We use `docker buildx` with a `docker-container` driver to support distributed builds.

```bash
# Automated setup
make dev-setup

# Verification
make dev-check
```

---

## Next Steps

Once your environment is ready, head over to the [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md) to deploy your first service.
```

### Cluster-Wide Access

If you need to configure kubectl on all 8 cluster nodes:

```bash
bash /tmp/update-kubeconfig-all-nodes.sh
```

Note: Jetson node uses username `codeaijetson`, all others use `codeai`.

**Reference:** [DX_Quick_Reference section 1](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster) has the exact commands and explains the sed transformations.

See also: AGENTS.md section "Deployment Workflows".

## 3.5) Cluster Harmonization (Automated)

**Status:** ✅ Complete - All 8 nodes fully harmonized

The cluster maintains consistent configuration across all nodes through automated harmonization:

- **Passwordless SSH:** Shared SSH keys distributed to all nodes
- **Passwordless Sudo:** NOPASSWD sudo for all users (automation-friendly)
- **Baseline Packages:** Identical system packages on all nodes (curl, git, htop, jq, etc.)
- **Automated Updates:** Daily CronJob handles system updates and health checks

**For cluster administrators:** See [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) for complete harmonization details.

---

## 4) Summary of Endpoints

| Resource | Endpoints | Access |
| :--- | :--- | :--- |
| **Registry** | `http://registry.registry.svc.cluster.local:5000` | Dev machine builds/pushes |
| **K3s API** | `https://<CONTROL_PLANE_IP>:6443` | kubectl access |
| **LLM API** | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1` | OpenAI-compatible inference |

---

## 5) Distributed Multi-Arch Builds

Fluxibri uses distributed BuildKit nodes to build `amd64` and `arm64` images natively.

* **AMD64 nodes** build `linux/amd64` natively (fast)
* **ARM64 nodes** build `linux/arm64` natively (fast)
* **Both architectures** in parallel (~5 min total)
* **Cache shared** across cluster nodes via local registry

---

## 6) Next Steps

Once your environment is ready, head over to the [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md) to deploy your first service.

* Install GitHub Copilot and configure MCP servers as in `AGENTS.md`.
* Get started with [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md).
