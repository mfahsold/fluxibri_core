---
title: "K3s Deployment Best Practices: GitOps with FluxCD"
summary: Modern GitOps workflow for K3s using FluxCD for declarative cluster management
updated: 2025-11-03
---

# K3s Deployment Best Practices: GitOps with FluxCD

This document expands on the best practices for K3s by introducing GitOps, a modern paradigm for managing your cluster's lifecycle declaratively.

## 3. Managing Deployments with GitOps

As your project scales, manually applying YAML files with `kubectl apply` becomes error-prone and difficult to track. GitOps is a modern paradigm for continuous deployment that uses a Git repository as the single source of truth for your infrastructure and applications.

### Why GitOps with K3s?

*   **Declarative**: Your entire cluster state is described in Git. What you see in your repository is what is running in your cluster.
*   **Versioned & Auditable**: Every change to the cluster is a Git commit, giving you a complete audit trail. You can easily revert to a previous state by reverting a commit.
*   **Automated**: An operator running in the cluster, like FluxCD, automatically synchronizes the cluster state with the Git repository. This eliminates the need for manual `kubectl` commands for deployment.
*   **Developer-Centric**: Developers can manage infrastructure and applications by making pull requests, using a familiar and powerful workflow.

### FluxCD: The GitOps Tool for Kubernetes

FluxCD is a CNCF (Cloud Native Computing Foundation) graduated project that is particularly well-suited for K3s due to its lightweight nature and powerful feature set. It is a set of controllers that run in your cluster and watch your Git repository for changes.

### How It Works: A Practical Guide for Your Project

Here’s how you could integrate FluxCD into your current workflow:

1.  **Bootstrap FluxCD**:
    *   You would run a single command on your machine to install FluxCD into your K3s cluster. This command points to your `fluxibri_core` GitHub repository.
    *   FluxCD will create a `flux-system` namespace and deploy its controllers. It will also generate a deploy key in your GitHub repository, giving it read-only access.
    *   **Example Command**:
        ```bash
        flux bootstrap github \
          --owner=mfahsold \
          --repository=fluxibri_core \
          --branch=main \
          --path=./deploy/k3s \
          --personal
        ```

2.  **Create a `Kustomization`**:
    *   FluxCD uses a Kubernetes manifest called a `Kustomization` to know which YAML files to apply. The bootstrap command would create an initial one for you.
    *   This `Kustomization` would live in your repository (e.g., in `deploy/k3s/flux-system/`) and would tell Flux to apply all the YAML files within the `deploy/k3s/` directory.

3.  **The GitOps Workflow**:
    *   **To make a change**: Instead of using `kubectl`, you would edit a YAML file locally (e.g., change the replica count in `orchestrator.yaml`).
    *   **Commit and Push**: You commit the change to your `main` branch and push it to GitHub.
    *   **Automatic Sync**: FluxCD, running in your cluster, constantly monitors your repository. Within a few minutes, it will detect the new commit, see the change in `orchestrator.yaml`, and automatically apply it to the cluster.

### Benefits for Your Current Situation

*   **Consistency**: Whether you are working from your laptop or directly on the Raspberry Pi, the deployment process is the same: `git push`.
*   **Solving the Image Pull Issue**: You can declaratively manage the `ImagePullSecret` for `ghcr.io`. You would create a `Secret` manifest (encrypted with Mozilla SOPS for security) and commit it to your repository. Flux would apply it, ensuring all nodes can pull the required images.
*   **Disaster Recovery**: If your cluster ever fails, you can bring up a new K3s cluster, run the `flux bootstrap` command, and Flux will redeploy your entire application stack automatically from what's defined in Git.

By adopting a GitOps workflow, you would be implementing a robust, automated, and scalable solution for managing your application deployments, which is a significant step up from manual `kubectl` commands.
