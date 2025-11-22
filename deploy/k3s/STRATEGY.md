# Fluxibri Cluster Deployment Strategy (SOTA)

**Date:** November 22, 2025
**Target:** Heterogeneous K3s Cluster (ARM64/AMD64)
**Domain:** `*.fluxibri.lan`

## 1. Executive Summary
The goal is to establish a robust, "State-of-the-Art" (SOTA) deployment for a suite of AI and automation tools: **n8n** (Workflow Automation), **Open WebUI** (LLM Interface), **ComfyUI** (Generative AI Workflows), and **Depth Anything V3** (Monocular Depth Estimation). The architecture leverages Kubernetes (K3s) for orchestration, Traefik for ingress routing, and GitOps-style manifest management.

## 2. Architecture Overview

### 2.1. Ingress & Networking
*   **Controller:** Traefik (K3s default).
*   **DNS Strategy:** `*.fluxibri.lan` mapped to the cluster ingress IP (e.g., `192.168.1.12`).
*   **Consolidated Ingress:** A single `ingress-services-consolidated.yaml` manages routing to keep configuration centralized and visible.
*   **TLS:** Optional self-signed or Let's Encrypt staging for local development.

### 2.2. Service Stack
| Service | Role | Deployment Strategy | Status |
| :--- | :--- | :--- | :--- |
| **Open WebUI** | LLM Chat Interface | Helm (KubeAI Chart) | ✅ Deployed |
| **n8n** | Workflow Automation | Raw Manifests (StatefulSet/Deployment) | ⚠️ Manifests exist, Service missing |
| **ComfyUI** | Image Generation | Custom Deployment + KEDA Scaling | ⚠️ Pending Verification |
| **SearXNG** | Privacy Search | Raw Manifests | ⚠️ Service missing |
| **Depth Anything** | Vision Model API | Custom Container (Python/ONNX) | ❌ New Requirement |

### 2.3. Storage
*   **Provisioner:** `rancher.io/local-path` (Default K3s).
*   **Persistence:** Critical for n8n (workflows/sqlite), ComfyUI (models/outputs), and Open WebUI (chat history).

## 3. Deployment Strategy per Component

### 3.1. n8n (Workflow Automation)
*   **Strategy:** Deployment with a PersistentVolumeClaim for `/home/node/.n8n`.
*   **Configuration:** Environment variables via ConfigMap/Secret for database and encryption keys.
*   **Scaling:** Single replica (SQLite limitation) or Postgres backend for multi-replica (SOTA). *Current plan: Single replica for simplicity on edge.*

### 3.2. Open WebUI (LLM Interface)
*   **Strategy:** Leverage the `kubeai` Helm chart which includes Open WebUI as a dependency or integrated service.
*   **Integration:** Connects to KubeAI/Ollama backend for inference.

### 3.3. ComfyUI (Generative AI)
*   **Strategy:**
    *   **Base:** Docker container with PyTorch + ComfyUI.
    *   **Optimization:** Mount model directories from host (HostPath) or shared volume to avoid massive container images.
    *   **Scaling:** KEDA (Kubernetes Event-driven Autoscaling) to scale to zero when unused (SOTA for resource-constrained edge clusters).

### 3.4. Depth Anything V3 (Vision)
*   **Strategy:**
    *   **Model:** Depth Anything V3 (DA3-Small/Base).
    *   **Source:** `github.com/ByteDance-Seed/Depth-Anything-3`.
    *   **Runtime:** PyTorch (CUDA/CPU).
    *   **API:** Lightweight Python wrapper (FastAPI) to expose an HTTP endpoint (`POST /depth`).
    *   **Deployment:** Stateless Deployment behind a Service.

## 4. Current Issues & Remediation Plan

1.  **n8n Service Missing:**
    *   *Issue:* `kubectl get svc n8n` fails.
    *   *Fix:* Apply `deploy/k3s/apps/n8n/n8n.yaml`.

2.  **SearXNG Service Missing:**
    *   *Issue:* Ingress points to `searxng` service, but it doesn't exist.
    *   *Fix:* Locate or create `searxng.yaml` and apply.

3.  **ComfyUI Deployment:**
    *   *Issue:* Need to verify if KEDA scalers and deployments are active.
    *   *Fix:* Audit `deploy/k3s/apps/comfyui/` and apply.

4.  **Depth Anything Implementation:**
    *   *Issue:* No existing deployment.
    *   *Fix:* Create `Dockerfile` and K8s manifests for a Depth Anything API service.

## 5. Execution Steps
1.  **Fix n8n:** Apply manifests.
2.  **Fix SearXNG:** Apply manifests.
3.  **Deploy ComfyUI:** Apply manifests.
4.  **Implement Depth Anything:** Build & Deploy.
5.  **Verify All:** Check "Splash Screen" links.
