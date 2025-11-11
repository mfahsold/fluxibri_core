---
title: "K3s Production Deployment Guide"
summary: "Canonical guide for deploying Fluxibri on a K3s cluster, including Open WebUI and SearxNG with idempotent configuration."
updated: 2025-11-04
---

# K3s Production Deployment Guide

This is the canonical, end-to-end guide for deploying the Fluxibri stack in a production-ready, multi-node K3s environment. It consolidates all best practices and troubleshooting steps discovered during the setup process.

## 1. Architecture Overview

The final architecture consists of:
- A **K3s Kubernetes Cluster** spanning multiple nodes (e.g., Raspberry Pi 5, x86 laptops).
- **KubeAI Operator** managing the lifecycle of LLM models.
- **Fluxibri Services** (Orchestrator, API Server, etc.) deployed via Helm.
- **Open WebUI** providing the user interface, configured to use KubeAI as its backend.
- **SearxNG** deployed as a separate Helm chart within the cluster to provide web search capabilities.

```mermaid
graph TD
    subgraph User Access
        A[User's Browser]
    end

    subgraph Kubernetes Cluster (kubeai-system)
        B(Ingress/NodePort) --> C{Open WebUI Service};
        C --> D[Open WebUI Pod];
        D -- Reads config --> E(ConfigMap: webui-config.json);
        D -- API Calls --> F{KubeAI Service};
        F --> G[Model Pods: Qwen, Llama, etc.];
        D -- Web Search --> H{SearxNG Service};
        H --> I[SearxNG Pod];
    end

    A -- HTTPS --> B;
```

## 2. Open WebUI: Idempotent Configuration (The Right Way)

A key challenge with Open WebUI is its `PersistentConfig` pattern, where it saves settings to a database on first launch and then ignores subsequent environment variable changes. This breaks the "Infrastructure as Code" principle.

The correct, idempotent solution is to force Open WebUI to read from a file at every startup.

### Step 2.1: Create the Configuration File

Create a file named `open-webui-config.json` that contains all necessary settings. This file becomes the single source of truth.

```json
{
  "openai_api_base_url": "http://kubeai/openai/v1",
  "openai_api_key": "not-used",
  "enable_openai_api": true,
  "enable_ollama_api": false,
  "web_search_enabled": true,
  "web_search_engine": "searxng",
  "web_search_searxng_base_url": "http://searxng:8080"
}
```
*File location: `deploy/k3s/open-webui-config.json`*

### Step 2.2: Create a Kubernetes ConfigMap

Load this file into a Kubernetes `ConfigMap`. This makes the configuration a manageable object within the cluster.

```bash
kubectl create configmap open-webui-config \
  --from-file=deploy/k3s/open-webui-config.json \
  -n kubeai-system
```

### Step 2.3: Mount the ConfigMap via Helm

Update the `kubeai` Helm release to mount the `ConfigMap` as a file into the Open WebUI pod and set the environment variable that tells the application to use it.

This is the most critical step. Add the following to your `helm upgrade` command or `values.yaml`:

```bash
helm upgrade kubeai kubeai/kubeai -n kubeai-system \
  --reuse-values \
  --set open-webui.extraVolumes[0].name=config-json \
  --set open-webui.extraVolumes[0].configMap.name=open-webui-config \
  --set open-webui.extraVolumeMounts[0].name=config-json \
  --set open-webui.extraVolumeMounts[0].mountPath=/app/backend/data/config.json \
  --set open-webui.extraVolumeMounts[0].subPath=open-webui-config.json \
  --set-string open-webui.extraEnv[0].name=OLLAMA_WEBUI_CONFIG_FILE \
  --set-string open-webui.extraEnv[0].value=/app/backend/data/config.json
```

### Step 2.4: Force a Pod Restart

Changes to `ConfigMaps` or `Secrets` mounted as files do not automatically trigger a pod restart. You must force one to ensure the new configuration is loaded.

```bash
kubectl rollout restart statefulset/open-webui -n kubeai-system
```

## 3. SearxNG Web Search Integration

To provide web search, we deploy SearxNG as a separate, self-contained application within the cluster.

### Step 3.1: Create a Local Helm Chart

Since the official SearxNG Helm repository was unavailable, a local chart provides a stable and version-controlled alternative.

1.  **Create the chart structure:**
    ```bash
    helm create deploy/k3s/searxng
    ```

2.  **Configure `values.yaml`:**
    Modify `deploy/k3s/searxng/values.yaml` to use the correct image and expose the service.

    ```yaml
    # deploy/k3s/searxng/values.yaml

    image:
      repository: searxng/searxng
      pullPolicy: IfNotPresent
      tag: "latest"

    service:
      type: NodePort # Or ClusterIP if only internal access is needed
      port: 8080
    ```

### Step 3.2: Deploy the Chart

Install the local Helm chart into your cluster.

```bash
helm install searxng deploy/k3s/searxng --namespace kubeai-system
```

The SearxNG instance is now available at the internal Kubernetes DNS address `http://searxng:8080`, which is what we used in the `open-webui-config.json` file.

## 4. Network Access (NodePort)

To make Open WebUI accessible from your local network (not just `localhost` via port-forwarding), the service type must be changed from `ClusterIP` (the default) to `NodePort`.

This was also done via a Helm upgrade:

```bash
helm upgrade kubeai kubeai/kubeai -n kubeai-system \
  --reuse-values \
  --set open-webui.service.type=NodePort
```

To get the access URL, run:
```bash
export NODE_PORT=$(kubectl get -n kubeai-system -o jsonpath="{.spec.ports[0].nodePort}" services open-webui)
export NODE_IP=$(kubectl get nodes -o jsonpath="{.items[0].status.addresses[0].address}")
echo "Access Open WebUI at: http://$NODE_IP:$NODE_PORT"
```

## 5. Archiving Old Documentation

The following documents have been superseded by this canonical guide and can be considered for archiving:

- `Open_WebUI_KubeAI_Configuration_Guide.md`: The content has been integrated and improved here.
- `OPEN_WEBUI_KubeAI_Configuration.md`: Replaces the old llm-d guide.
- `KubeAI_Cluster_Status_2025_11_04.md`: A status snapshot, now outdated.

This guide now serves as the single source of truth for production deployment.
