---
title: "Local Build, Registry, and Cluster Automation Architecture"
summary: "Why Fluxibri uses a local registry, local execution, and optional cluster-native automation instead of GitHub Actions."
updated: 2026-03-09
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
Since Docker defaults to requiring secure HTTPS, we must explicitly tell every node in the cluster "It's okay to trust `registry.registry.svc.cluster.local:5000` via HTTP".
*   **The Mechanism:** We deploy a `registries.yaml` config file to every node using the script `scripts/ops/push-registries.sh`. This ensures all nodes (RPis, Laptops, Jetson) strictly use the HTTP path and don't get stuck trying to do a secure handshake (which causes `ImagePullBackOff` errors).

---

## 2. The Login/Authentication

**The Problem:**
We are a private project. We don't want to type passwords in every script.

**The Canonical Solution:**
*   **No Auth for Pulling:** The registry allows pulling images without a password (inside the LAN).
*   **Auth for Pushing:** Only the CI pipeline/admins push.

---

## 3. The Build and Automation Path (The "Factory")

**The Problem:**
Standard CI tools (GitHub Actions) run in the cloud. They cannot "see" our local cluster to deploy apps or access our local registry.

**The Canonical Solution:**
We use a **local-first build path** and only optional **cluster-native automation** where it adds value.
*   **Primary path:** Local `docker buildx`, `fluxibri deployment deploy`, and K3s `make` targets.
*   **Optional path:** Cluster-native jobs or pipelines running *inside* the cluster, never GitHub-hosted runners.

**Why this path?**
1.  **Local Access:** Build and deploy logic stays next to the registry and cluster.
2.  **Hardware Access:** Native ARM64/AMD64 builds remain possible without slow emulation.
3.  **Sovereignty:** No dependency on GitHub Actions for canonical build, validation, or rollout workflows.

---

## 4. triggering the Build (The "Start Button")

**The Problem:**
Usually, when you `git push` to GitHub, GitHub sends a "Webhook" signal to the CI server to start building.
*   **Issue:** GitHub (Public Internet) cannot send a signal to `<CONTROL_PLANE_IP>` (Private Home Network). It hits your router firewall and stops.

**The Canonical Solution (Workaround):**
We use a **Manual Trigger** (specifically `PipelineRun` YAMLs).

1.  **You push code** to GitHub.
2.  **You run a command** locally: `kubectl create -f manual_pipelinerun.yaml`.
3.  **The Cluster** pulls the *public* code from GitHub (Outbound traffic is allowed!) and builds it.

**Why not a tunnel (ngrok etc)?**
We want to keep the cluster **secure and isolated**. Opening tunnels creates a permanent hole into our private network. The "Pull" model (Cluster pulls code when told) is safer than the "Push" model (Internet pushes commands to cluster).

---

## 5. The Unified Deploy Command (January 2026)

**The Problem:**
Different services had different build commands, registry endpoints, and deployment steps. This caused confusion and errors.

**The Canonical Solution:**
A single `./scripts/deploy.sh` command that:
1. **Auto-detects** the registry endpoint (tries NodePort on known cluster nodes)
2. **Auto-creates** the buildx builder if missing
3. **Auto-selects** platforms (multi-arch for CPU, amd64-only for ROCm)
4. **Builds, pushes, and deploys** in one command

```bash
# Deploy any service with one command
./scripts/deploy.sh <service> [variant]

# Examples:
./scripts/deploy.sh birefnet cpu     # Build + push BiRefNet CPU
./scripts/deploy.sh llama-cpp        # Build + push llama.cpp
./scripts/deploy.sh pxltshirt       # Build + push + deploy
```

---

## Summary for Developers

| Feature | The "Canonical Way" | Why? |
| :--- | :--- | :--- |
| **Deploy** | `./scripts/deploy.sh <service>` | One command, auto-detects everything. |
| **Registry** | Local HTTP (auto-detected NodePort) | Speed, Simplicity (No TLS headaches). |
| **Config** | `buildkitd.concrete.toml` + `registries.yaml` | Prevents HTTPS/HTTP errors. |
| **Build System**| Docker Buildx (local) or optional cluster-native automation | Native multi-arch builds without GitHub Actions. |
| **Trigger** | `./scripts/deploy.sh` or `make deploy` | Simple, no webhook needed. |
