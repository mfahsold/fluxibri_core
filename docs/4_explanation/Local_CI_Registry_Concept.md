---
title: "Local Build, Registry, and Cluster Automation Architecture"
summary: "Why Fluxibri uses a local registry, local execution, and optional cluster-native automation instead of GitHub Actions."
updated: 2026-08-30
---

# Fluxibri Build, Registry, and Automation Architecture (The Canonical Way)

This document explains **how** we build/deploy software and **why** we chose this specific approach, in simple terms.

## 1. The Container Registry (The "Bookshelf")

**The Problem:**
We work with massive AI models (Gigabytes in size). Using a cloud registry (like Docker Hub) requires uploading/downloading these huge files over the internet every time we change one line of code. This is slow and wastes bandwidth.

**The Canonical Solution:**
We host our own **Local Registry** inside the cluster.
*   **Address:** `registry.registry.svc.cluster.local:5000` (LAN) or `10.43.x.x` (Internal Cluster)
*   **Protocol:** HTTP (Not HTTPS)

**Why HTTP (Insecure)?**
*   **Simple:** Setting up valid SSL certificates (HTTPS) for a local-only IP address is complex and prone to breaking.
*   **Fast:** No encryption overhead needed for trusted local traffic.

**How we make it work:**
Since Docker defaults to requiring secure HTTPS, every approved node needs an
explicit registry client configuration for the Cluster's HTTP endpoint.
*   **The mechanism:** `scripts/ops/push-registry-config.sh` renders and aligns
    containerd `hosts.toml` configuration for the configured nodes. Use its
    `--check` or `--dry-run` mode before an approved write. It supersedes the
    removed `push-registries.sh` / `registries.yaml` workflow.

---

## 2. Access boundary

The checked-in registry manifest does **not** configure registry
authentication, credential mounts, or an authorization policy. Do not claim
that pushes are restricted to a CI pipeline or administrators based on the
current repository configuration.

Registry reachability and any network/RBAC boundary must be verified in the
selected Cluster context. An authenticated registry endpoint, credential
lifecycle, and push authorization policy require a separate owned design and
implementation before they can be documented as enforced.

---

## 3. The Build and Automation Path (The "Factory")

**The Problem:**
Standard CI tools (GitHub Actions) run in the cloud. They cannot "see" our local cluster to deploy apps or access our local registry.

**The Canonical Solution:**
We use a **local-first build path** and only optional **cluster-native automation** where it adds value.
*   **Primary path:** Local `docker buildx` or `fluxibri deployment deploy --build`
    for image build/push, followed by the scoped K3s `make` workflow for an
    approved Cluster mutation.
*   **Optional path:** Cluster-native jobs or pipelines running *inside* the cluster, never GitHub-hosted runners.

**Why this path?**
1.  **Local Access:** Build and deploy logic stays next to the registry and cluster.
2.  **Hardware Access:** Native ARM64/AMD64 builds remain possible without slow emulation.
3.  **Sovereignty:** No dependency on GitHub Actions for canonical build, validation, or rollout workflows.

---

## 4. Historical CI trigger proposal

> **Historical / non-operational.** Earlier versions proposed a manual Tekton
> PipelineRun trigger after a Git push. The referenced manifest is not a
> supported repository entrypoint, and its former command must not be used.

The current project has no canonical GitHub-webhook or manual-PipelineRun
workflow. Do not create an untracked trigger manifest or open an inbound tunnel
to recreate this proposal. A future Cluster-native CI path needs an owned
manifest, explicit trigger, credential boundary, health/rollback evidence, and
operator acceptance before it is documented as available.

For the current build and deployment boundary, use the build-only Fluxibri CLI
and the K3s validation/diff workflow described in
[Advanced build and deployment boundaries](../2_how-to/dev/Advanced_Build_Workflows.md)
and [Canonical deployment](../2_how-to/deploy/CANONICAL_DEPLOYMENT.md).

---

## 5. Build/push versus Cluster reconciliation

**The Problem:**
Different services had different build commands, registry endpoints, and deployment steps. This caused confusion and errors.

**The supported image entrypoint:**
The Fluxibri CLI build-only mode:
1. **Auto-detects** the registry endpoint (tries NodePort on known cluster nodes)
2. **Auto-creates** the buildx builder if missing
3. **Auto-selects** platforms (multi-arch for CPU, amd64-only for ROCm)
4. **Builds and pushes** an image without applying Cluster manifests

```bash
# Build and push an image without applying Cluster manifests
go run ./cmd/fluxibri deployment deploy <service> --build [--variant <variant>]

# Examples:
go run ./cmd/fluxibri deployment deploy birefnet --build --variant cpu
go run ./cmd/fluxibri deployment deploy llama-cpp --build
go run ./cmd/fluxibri deployment deploy pxltshirt --build
```

The CLI default and `--apply` modes use imperative apply and are not the
canonical Cluster rollout path. Before an approved Cluster mutation, run:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating. A service rollout must use an approved scoped
K3s Make target or declarative change contract after this sequence.

---

## Summary for Developers

| Feature | The "Canonical Way" | Why? |
| :--- | :--- | :--- |
| **Build/push** | `go run ./cmd/fluxibri deployment deploy <service> --build` | Build a tagged image without bypassing Cluster gates. |
| **Cluster mutation** | `make -C deploy/k3s ...` after context, validate, and diff | Keeps the declarative approval boundary explicit. |
| **Registry** | Local HTTP (auto-detected NodePort) | Speed, Simplicity (No TLS headaches). |
| **Config** | `buildkitd.concrete.toml` + generated containerd `hosts.toml` | Aligns the approved registry client path. |
| **Build System**| Docker Buildx (local) or optional cluster-native automation | Native multi-arch builds without GitHub Actions. |
| **Trigger** | Approved K3s Make/declarative change after preflight | No unowned webhook or PipelineRun path. |
