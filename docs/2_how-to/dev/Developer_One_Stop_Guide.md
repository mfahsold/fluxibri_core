---
title: "Developer One-Stop Guide"
summary: "The single entry point for building, deploying, and debugging on Fluxibri."
updated: 2026-01-13
---

# Fluxibri Developer One-Stop Guide

This guide consolidates the "Canoncial Way" to work with the cluster. 
**Ignore older guides that mention `setup-buildkit.sh` or manual `docker buildx` unless you are debugging infrastructure.**

## 1. The Development Loop (Build & Deploy)

We use **Tekton** running *inside* the cluster to build your code. This ensures it works on the actual hardware (ARM64/AMD64).

### Step A: Push your code
Push your changes to the `main` branch on GitHub.
```bash
git add .
git commit -m "feat: amazing new feature"
git push origin main
```

### Step B: Trigger the Build (Manually)
Since GitHub cannot reach our local cluster, you must tell the cluster "Go pull my code now".
```bash
# From the root of the repo
kubectl create -f manual_pipelinerun.yaml
```

### Step C: Watch it happen
To see the build progress:
```bash
# List runs
kubectl get pipelineruns -n ci

# Watch the active run (replace <run-name> with the name from above)
kubectl logs -n ci -f -l tekton.dev/pipelineRun=<run-name> --all-containers
```

**Note on Performance:** 
Build tasks (`kaniko-fallback`, `build-and-push-kaniko`) are configured with **High Performance** tier resources:
*   **Requests:** 2 CPU / 4Gi Memory (Guaranteed)
*   **Limits:** 8 CPU / 16Gi Memory (Burst)
This ensures fast multi-arch builds but requires healthy worker nodes. If you see OOMKilled pods, check your Dockerfile efficiency.

---

## 2. Infrastructure Basics

### Registry (Where images live)
*   **Internal URL (CI):** `10.43.173.243:5000` (Use this in Tekton/BuildKit to avoid timeouts)
*   **Internal URL (Node):** `registry.registry.svc.cluster.local:5000` (HTTP)
*   **Why HTTP?** See `docs/4_explanation/Local_CI_Registry_Concept.md`
*   **Troubleshooting:** If you see `ImagePullBackOff` or `x509: certificate signed by unknown authority`:
    *   Run: `bash scripts/ops/push-registries.sh`
    *   This forces all nodes to trust the insecure local registry.

### Kustomize: Important Note
When defining image overrides in `kustomization.yaml`, the `name` field **must exactly match** the image reference in your `deployment.yaml`.
*   **Wrong:** Deployment has `my-app:latest`, Kustomization has `name: my-app`.
*   **Right:** Deployment has `my-app`, Kustomization has `name: my-app`.
*   **Right:** Deployment has `example.com/app:v1`, Kustomization has `name: example.com/app`.

If they don't match, Kustomize ignores the override (silently!) and your specialized image won't be deployed.

### Repository Cloning (Private Repo)
*   **Method:** SSH
*   **Key:** `~/.ssh/id_rsa` (Host) -> `github-ssh-key` (Secret in `ci` namespace)
*   **Git URL:** `git@github.com:mfahsold/fluxibri_core.git`

### Storage (Where data lives)
*   **StorageClass:** `local-path`
*   **How to use:** Just requests a PVC with `storageClassName: local-path`. It will be provisioned on the node running the pod.

### Networking (How to reach apps)
*   **ClusterIP:** Stable internal IP.
*   **NodePort:** Open a port on `<CONTROL_PLANE_IP>` (e.g., 30500). Use sparingly.
*   **Ingress:** (Future standard). Currently, most apps use NodePort or raw ClusterIP.

---

## 3. Common Tasks

### How do I check cluster health?
```bash
make health
```
*(Runs a script to check nodes, pods, and core services)*

### How do I restart the Energy Manager?
```bash
kubectl rollout restart deployment energy-manager -n energy-system
```

### How do I build locally (without Tekton)?
*Not recommended for final images, but good for quick checks.*
```bash
# Requires docker buildx
bash scripts/ops/build-local.sh <image_name>
```

---

## 4. Where to find more info?

*   **Concepts:** `docs/4_explanation/`
*   **Architecture:** `AGENTS.md` (The "Bible" for AI Agents and Humans)
*   **Troubleshooting:** `docs/2_how-to/troubleshooting/`
