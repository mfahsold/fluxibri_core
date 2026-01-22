---
title: "Developer One-Stop Guide"
summary: "The single entry point for building, deploying, and debugging on Fluxibri."
updated: 2026-01-13
---

# Advanced Build & Deployment Workflows

This guide covers advanced and experimental workflows, including in-cluster CI with Tekton.
**For most development tasks, use the [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md).**

---

## 1. Experimental: In-Cluster CI (Tekton)

We are testing **Tekton** running *inside* the cluster to build code automatically. This is currently used for automated nightly builds.

### Triggering a Build Manually (Alpha)

If you want to test the in-cluster builder:

```bash
# From the root of the repo
kubectl create -f manual_pipelinerun.yaml
```

### Monitoring Progress

To see the build progress:

```bash
# List runs
kubectl get pipelineruns -n ci

# Watch logs (replace <run-name> with the name from above)
kubectl logs -n ci -f -l tekton.dev/pipelineRun=<run-name> --all-containers
```

**Note on Performance:**

Build tasks are configured with **High Performance** tier resources (8 CPU / 16Gi Memory Burst).

---

## 2. Infrastructure Basics

### Registry (Where images live)

* **Internal URL (CI):** `registry.registry.svc.cluster.local:5000`
* **Why HTTP?** See [Local CI Registry Concept](../../4_explanation/Local_CI_Registry_Concept.md)
* **Troubleshooting:** If you see `ImagePullBackOff` or `x509: certificate signed by unknown authority`:
  * Run: `bash scripts/ops/push-registries.sh`
  * This forces all nodes to trust the insecure local registry.

### Kustomize: Important Note

When defining image overrides in `kustomization.yaml`, the `name` field **must exactly match** the image reference in your `deployment.yaml`.

* **Wrong:** Deployment has `my-app:latest`, Kustomization has `name: my-app`.
* **Right:** Deployment has `my-app`, Kustomization has `name: my-app`.
* **Right:** Deployment has `example.com/app:v1`, Kustomization has `name: example.com/app`.

If they don't match, Kustomize ignores the override (silently!) and your specialized image won't be deployed.

### Repository Cloning (Private Repo)

* **Method:** SSH
* **Key:** `~/.ssh/id_rsa` (Host) -> `github-ssh-key` (Secret in `ci` namespace)
* **Git URL:** `git@github.com:mfahsold/fluxibri_core.git`

### Storage (Where data lives)

* **StorageClass:** `local-path`
* **How to use:** Just requests a PVC with `storageClassName: local-path`. It will be provisioned on the node running the pod.

### Networking (How to reach apps)

* **ClusterIP:** Stable internal IP.
* **NodePort:** Open a port on any cluster node (e.g., 30000-32767).
* **Ingress:** Use Traefik IngressRoute. See [Traefik Quick Start](../networking/Traefik_Ingress_Quick_Start.md).

---

## 3. Common Advanced Tasks

### How do I check cluster health?

```bash
make health
```

*(Runs a script to check nodes, pods, and core services)*

### How do I build locally (without Tekton)?

```bash
# Canonical way: unified deploy script
./scripts/deploy.sh <service> --build
```

---

### Other Resources

* **Concepts:** `docs/4_explanation/`
* **Architecture:** `AGENTS.md` (The "Bible" for AI Agents and Humans)
* **Troubleshooting:** `docs/2_how-to/troubleshooting/`
