---
title: "K3s Deployment: Best Practices and Troubleshooting Guide"
summary: Secure registry authentication and common deployment issues for multi-node K3s clusters
updated: 2025-11-03
---

# K3s Deployment: Best Practices and Troubleshooting Guide

This document provides a set of best practices and solutions for common issues encountered when deploying applications to a multi-node K3s cluster, with a focus on image management.

## 1. Authenticating with Private Container Registries (e.g., ghcr.io)

When pods fail to start with `ErrImagePull` and an `authorization` error from a private registry like `ghcr.io`, it means the cluster lacks the necessary credentials.

**Best Practice: Use `ImagePullSecrets` Attached to a Service Account.**

This is the standard, secure, and most flexible Kubernetes-native approach. By linking the secret to a namespace's `default` service account, all pods created in that namespace will automatically have the credentials to pull images.

### Quick Implementation Guide

1.  **Create a GitHub Personal Access Token (PAT)**:
    *   Go to your GitHub Developer settings.
    *   Generate a new token with only the `read:packages` scope. This follows the principle of least privilege.

2.  **Create a Kubernetes `docker-registry` Secret**:
    *   Execute the following `kubectl` command, replacing the placeholders with your details.
    ```bash
    kubectl create secret docker-registry ghcr-credentials \
      --docker-server=ghcr.io \
      --docker-username=<YOUR_GITHUB_USERNAME> \
      --docker-password=<YOUR_PAT> \
      --namespace=default
    ```

3.  **Patch the Default Service Account**:
    *   This crucial step links the secret to all new pods in the `default` namespace.
    ```bash
    kubectl patch serviceaccount default -p '{"imagePullSecrets": [{"name": "ghcr-credentials"}]}'
    ```

4.  **Restart Failed Pods**:
    *   The change will only apply to new pods. Delete the existing failed pods to have them recreated with the new pull secret.
    ```bash
    kubectl delete pod <pod-name-1> <pod-name-2>
    ```

### Alternative (K3s-Specific): `registries.yaml`

K3s offers a node-level configuration file (`/etc/rancher/k3s/registries.yaml`) that can also manage authentication credentials.

*   **Example Configuration**:
    ```yaml
    mirrors:
      "ghcr.io":
        endpoint:
          - "https://ghcr.io"
    configs:
      "ghcr.io":
        auth:
          username: <YOUR_GITHUB_USERNAME>
          password: <YOUR_PAT>
    ```
*   **Trade-offs**: This method is simpler if all pods on a node need the same credentials, but it is less flexible than `ImagePullSecrets`. It also requires distributing this configuration file to every node in the cluster and restarting the K3s service. **The `ImagePullSecrets` approach is generally recommended for its portability and alignment with Kubernetes standards.**

---

## 2. Using a Local Docker Registry in a Multi-Node Cluster

When working in a development environment, using a local registry is common. A `NotFound` error when pulling from `localhost:5000` is a classic sign of a multi-node networking misconfiguration.

**Best Practice: Run a Central, Network-Accessible Registry.**

Do not run a separate registry on each node. Instead, run a single registry instance on one machine (e.g., the coordinator node) that is accessible over the LAN by all other nodes.

### Quick Implementation Guide

1.  **Start the Registry on the Coordinator Node**:
    *   Use the official Docker `registry` image. This command starts a registry that will persist across reboots.
    ```bash
    docker run -d -p 5000:5000 --restart=always --name registry registry:2
    ```

2.  **Configure All K3s Nodes to Trust the Registry**:
    *   On **every node** in the cluster (both coordinator and workers), create or edit the `/etc/rancher/k3s/registries.yaml` file.
    *   Point the endpoint to the **LAN IP address** of the machine running the registry.
    *   **Example for a registry on `192.168.1.13`**:
        ```yaml
        mirrors:
          "localhost:5000":
            endpoint:
              - "http://192.168.1.13:5000"
        ```
    *   **Important**: After creating or changing this file, you must restart the K3s service on each node for the changes to take effect.
        ```bash
        # On the coordinator node
        sudo systemctl restart k3s

        # On each worker node
        sudo systemctl restart k3s-agent
        ```

3.  **Tag and Push Images Correctly**:
    *   Your build process must tag images with the registry's network address.
    *   **Example Workflow**:
        ```bash
        # 1. Tag the image with the registry's address
        docker tag my-app:latest 192.168.1.13:5000/my-app:latest

        # 2. Push the image to your central registry
        docker push 192.168.1.13:5000/my-app:latest
        ```
    *   Ensure your project's build scripts (e.g., `docker-bake.hcl`, `quickstart.sh`) are configured to use this registry address when building and pushing images.
