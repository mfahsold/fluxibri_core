# Deployment Status - 2025-11-03

This document outlines the current status of the multi-node Kubernetes deployment. The work was paused on the laptop and is intended to be continued on the Raspberry Pi coordinator node.

## Accomplishments

1.  **K3s Cluster Initialized**: A two-node K3s cluster is running.
    *   **Coordinator**: `raspillm8850` (`192.168.1.13`)
    *   **Worker**: `codeai-thinkpad-x1-carbon-5th` (`192.168.1.37`)
2.  **Worker Node Joined**: The laptop has successfully joined the cluster as a worker node.
3.  **Node Labeled**: The worker node has been correctly labeled: `worker=true`, `hardware=laptop`, `accelerator=cpu`.
4.  **Resource Naming Corrected**: All Kubernetes manifests in `deploy/k3s/` have been updated to use the `fluxibri-` prefix instead of `flux-`, and these have been deployed.
5.  **Local Storage Provisioned**: `PersistentVolumeClaim`s for `fluxibri-model-cache` and `fluxibri-logs` have been created.
6.  **Redis Deployed**: The `fluxibri-redis` pod is `Running` successfully.

## Current Blocking Issue

The primary issue is that the application pods (`orchestrator`, `worker-small`, `voice-service`) are unable to start due to image pull errors (`ErrImagePull` / `ImagePullBackOff`).

### Root Causes

1.  **`ghcr.io` Authentication Failure**: Pods attempting to pull images from the GitHub Container Registry (e.g., `ghcr.io/fluxibri-orchestrator:latest`) are failing with an authorization error. The cluster does not have the required credentials to pull these private images.
    *   **Error Message**: `failed to authorize: failed to fetch anonymous token: unexpected status from GET request to https://ghcr.io/token?scope=repository%3Afluxibri-orchestrator%3Apull&service=ghcr.io: 400 Bad Request`

2.  **Local Registry Image Not Found**: The `voice-service` pod is failing to pull its image from the configured local registry (`localhost:5000`).
    *   **Error Message**: `Failed to pull image "localhost:5000/fluxibri-voice_service:latest": rpc error: code = NotFound desc = failed to pull and unpack image ... not found`
    *   **Configuration Applied**: A `registries.yaml` file has been created on the worker node (`/etc/rancher/k3s/registries.yaml`) to configure `http://192.168.1.37:5000` as an insecure registry, and the `k3s-agent` has been restarted. Despite this, the image cannot be found, suggesting it was never pushed to the local registry.

## Next Steps (To be performed on the Raspberry Pi)

1.  **Create `ghcr.io` Image Pull Secret**:
    *   Generate a GitHub Personal Access Token (PAT) with `read:packages` scope.
    *   Create a Kubernetes `docker-registry` secret using the PAT.
    *   Example command:
        ```bash
        kubectl create secret docker-registry ghcr-creds \
          --docker-server=ghcr.io \
          --docker-username=<YOUR_GITHUB_USERNAME> \
          --docker-password=<YOUR_PAT> \
          --namespace=default
        ```
2.  **Patch Service Accounts**:
    *   Patch the `default` service account to use the newly created `ghcr-creds` secret for pulling images.
    *   Example command:
        ```bash
        kubectl patch serviceaccount default -p '{"imagePullSecrets": [{"name": "ghcr-creds"}]}'
        ```
3.  **Verify Local Registry**:
    *   Ensure the local Docker registry is running on the laptop (`192.168.1.37:5000`).
    *   Verify that the required images (like `fluxibri-voice_service:latest`) have been built and pushed to this local registry. The `./scripts/quickstart.sh` script should handle this if the `REGISTRY` environment variable is set correctly.
4.  **Restart Failed Pods**:
    *   After applying the image pull secret, delete the failed pods to force the scheduler to recreate them. Kubernetes will then attempt to pull the images again using the new credentials.
    *   Example command:
        ```bash
        kubectl delete pods --selector=app --field-selector=status.phase!=Running
        ```

This should resolve the image pull issues and allow the deployment to proceed.
