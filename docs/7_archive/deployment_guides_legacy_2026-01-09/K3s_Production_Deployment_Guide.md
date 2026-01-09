---
title: "K3s Production Deployment Guide"
summary: "Canonical guide for deploying Fluxibri on a K3s cluster, including Open WebUI and SearxNG with idempotent configuration."
updated: 2025-11-18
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

## 2. Open WebUI: Idempotent Configuration (Kustomize-Managed)

Open WebUI still persists settings to SQLite, but we now manage the seed state entirely through the Open WebUI Kustomize base. The base wires:

- `openwebui-config-seed.json` (desired defaults)
- ConfigMaps generated from that JSON + the seeder script
- A `Job` (`openwebui-config-seed`) that mounts the PVC and applies the seed into `webui.db`

### Step 2.1: Edit the Seed JSON

Update `deploy/k3s/bases/openwebui/openwebui-config-seed.json` with the defaults you want each time the stack comes up. Example:

```json
{
  "ui": {
    "enable_raptor_mini_preview": true,
    "enable_signup": false
  },
  "providers": {
    "kubeai": {
      "type": "openai",
      "name": "KubeAI",
      "base_url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1",
      "api_key": ""
    }
  },
  "models": [
    {
      "name": "raptor-mini",
      "meta": {
        "provider": "openai",
        "provider_model_id": "qwen2.5:1.5b-instruct-q4_K_M",
        "provider_name": "kubeai"
      },
      "params": {
        "context_window": 16384
      }
    }
  ]
}
```

### Step 2.2: Apply the Overlay (ConfigMaps + Job auto-generated)

`deploy/k3s/bases/openwebui/kustomization.yaml` includes two `configMapGenerator` blocks (seed + script) and the seeding `Job`. Simply apply the overlay of your choice and the manifests are reconciled:

```bash
kubectl apply -k deploy/k3s/overlays/prod
# or scripts/ops/service_config_apply.sh --overlay prod
```

Kustomize will build:
- `ConfigMap/openwebui-config-seed`
- `ConfigMap/openwebui-config-seeder-script`
- `Job/openwebui-config-seed` (mounts the `open-webui` PVC and rewrites `webui.db`)

### Step 2.3: Re-run the Seeder Manually (Optional)

If you modify the JSON and want to re-apply without a full overlay rollout, run the helper script:

```bash
scripts/ops/seed_openwebui_config.sh deploy/k3s/bases/openwebui/openwebui-config-seed.json
```

This script recreates both ConfigMaps, patches the Job with the cluster-specific node name when needed, and tails the Job logs until completion.

> Legacy note: `deploy/configs/open-webui-config.json` still exists for docker-compose workflows, but the K3s path described above is now canonical.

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

The SearxNG instance is now available at the internal Kubernetes DNS address `http://searxng:8080`, which matches the provider entry in `deploy/k3s/bases/openwebui/openwebui-config-seed.json`.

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
