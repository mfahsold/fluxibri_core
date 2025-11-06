# Comprehensive Deployment Guide

This guide provides a consolidated overview of all deployment methods for Fluxibri, from local development with Docker Compose to production-ready Kubernetes (K3s) clusters.

## 1. Local Development with Docker Compose

This is the recommended method for getting started quickly on a local machine.

### Prerequisites
- Git
- Docker and Docker Compose
- A Hugging Face account with an access token.

### Installation Steps

1.  **Clone the repository:**
    ```bash
    git clone https://github.com/mfahsold/fluxibri_core.git
    cd fluxibri_core
    ```

2.  **Configure your Hugging Face Token:**
    Create a `.env.local` file and add your token. This file is git-ignored and will not be committed.
    ```bash
    echo "HF_TOKEN=hf_your_token_here" >> .env.local
    ```

3.  **Run the Quickstart Script:**
    This script automates the entire setup process, including downloading models, building Docker images, and starting the services.
    ```bash
    ./scripts/quickstart.sh --start-stack
    ```

### Accessing the Services
- **Open Web UI**: `http://localhost:3000`
- **API Endpoint**: `http://localhost:8100/v1` (OpenAI-compatible)

### Docker Compose Variants
The project includes several `docker-compose` files for different scenarios, located in `deploy/compose/`:
- `docker-compose.yml`: The main configuration for a full local stack.
- `docker-compose.minimal.yml`: A minimal setup for core services.
- `docker-compose.multinode.yml`: For setting up a multi-node cluster.

---

## 2. Production Deployment with Kubernetes (K3s)

For a scalable and robust production environment, deploying on Kubernetes (specifically K3s) is the recommended path.

### Prerequisites
- One or more servers (Raspberry Pi, VMs, or bare-metal) with a Linux-based OS.
- `kubectl` installed on your local machine.

### K3s Cluster Setup

1.  **Install K3s on the first (master) node:**
    ```bash
    curl -sfL https://get.k3s.io | sh -
    ```

2.  **Get the join token:**
    Retrieve the token from the master node. You will need this to join worker nodes.
    ```bash
    sudo cat /var/lib/rancher/k3s/server/node-token
    ```

3.  **Join worker nodes (optional):**
    On each additional node, run the following command, replacing `<master_ip>` and `<token>`:
    ```bash
    curl -sfL https://get.k3s.io | K3S_URL=https://<master_ip>:6443 K3S_TOKEN=<token> sh -
    ```

### Deploying Fluxibri

1.  **Apply the Kubernetes Manifests:**
    The core manifests for running Fluxibri on K3s are located in `deploy/k3s/`.
    ```bash
    kubectl apply -f deploy/k3s/redis.yaml
    kubectl apply -f deploy/k3s/orchestrator.yaml
    kubectl apply -f deploy/k3s/worker-small.yaml
    ```
    *(Note: These are example files. The actual deployment may involve a Helm chart as mentioned in other documents.)*

2.  **Configure a Local Docker Registry (Optional but Recommended):**
    To avoid pulling images from public registries on every deployment, you can set up a local registry mirror.
    - Copy the registry configuration:
      ```bash
      sudo cp deploy/k3s/registries.yaml /etc/rancher/k3s/registries.yaml
      ```
    - Restart K3s to apply the changes:
      ```bash
      sudo systemctl restart k3s
      ```
    - Ensure your `.env` file points to the local registry so that build scripts push images to the correct location.

### Persistent Storage for Models and Logs
To ensure that models are not re-downloaded and logs are not lost when pods restart, you should configure persistent storage. This can be done using a `PersistentVolume` or a `hostPath` mount.

**Example `hostPath` configuration in a worker manifest:**
```yaml
spec:
  containers:
  - name: worker-small
    # ... other container config
    volumeMounts:
    - mountPath: /root/fluxibri-models
      name: model-cache
    - mountPath: /app/logs
      name: logs
  volumes:
  - name: model-cache
    hostPath:
      path: /mnt/fluxshare/models # Or any other persistent path on the host
      type: DirectoryOrCreate
  - name: logs
    hostPath:
      path: /mnt/fluxshare/logs
      type: DirectoryOrCreate
```

This consolidated guide now serves as the single source of truth for deployment. Old, scattered documentation will be archived.
