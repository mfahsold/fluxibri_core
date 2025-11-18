---
title: "Qdrant Helm Deployment Guide"
summary: Step-by-step instructions for installing, securing, and validating Qdrant via the upstream Helm chart for Fluxibri retrieval workloads.
updated: 2025-11-18
---

## Overview

This runbook operationalizes the plan captured in `CODEBASE_CONFIGURATION_INVENTORY.md`:

- Deploy Qdrant with the official Helm chart in the `fluxibri-data` namespace.
- Store TLS material and API keys in External Secrets (Vault/1Password/SOPS backed).
- Enable cluster mode + snapshot persistence so StatefulSets survive restarts and expandable PVCs.
- Document the immutable-field workflow (delete StatefulSet with `--cascade=orphan`, edit PVCs, reinstall) called out by the upstream maintainers.
- Validate with the retriever integration suite before switching traffic from Warp-Core.

## Prerequisites

1. External Secrets Operator configured with a `ClusterSecretStore` named `fluxibri-secrets`.
2. Storage class capable of dynamic provisioning (`local-path` in homelab, or CSI drivers in production).
3. `helm` and `kubectl` installed and targeting the same K3s cluster as the rest of Fluxibri Core.

## Step 1 – Seed secrets via External Secrets

```yaml
# deploy/k3s/qdrant/qdrant-external-secret.yaml
apiVersion: external-secrets.io/v1beta1
kind: ExternalSecret
metadata:
  name: qdrant-credentials
  namespace: fluxibri-data
...
```

Apply the manifest after ensuring the upstream secret store contains `tlsCrt`, `tlsKey`, `caCrt`, and `apiKey` fields:

```bash
kubectl apply -f deploy/k3s/qdrant/qdrant-external-secret.yaml
kubectl get secrets -n fluxibri-data qdrant-tls qdrant-api-key
```

## Step 2 – Customize values

Copy the template and adjust storage classes, replica count, and resource guarantees:

```bash
cp deploy/k3s/qdrant/values.template.yaml deploy/k3s/qdrant/values.dev.yaml
${EDITOR:-vim} deploy/k3s/qdrant/values.dev.yaml
```

Key sections:

- `persistence` + `snapshotPersistence`: match storage class + size, enable expansion.
- `config.cluster.enabled: true` with `replicaCount >= 3` for consensus safety.
- `config.service.api_key: ${QDRANT_API_KEY}` ensures API traffic is authenticated.
- `extraVolumes`/`extraVolumeMounts` mount the TLS secret created above.

## Step 3 – Install / upgrade via helper script

```bash
scripts/deploy/qdrant.sh deploy/k3s/qdrant/values.dev.yaml
```

The script wraps `helm upgrade --install`, pins the repo, and emits a reminder to watch the StatefulSet rollout:

```bash
kubectl rollout status statefulset/qdrant -n fluxibri-data
```

## Step 4 – Validate cluster health

1. Wait for pods to reach `1/1 Ready` and PersistentVolumes to bind.
2. Confirm metrics endpoint responds:

```bash
kubectl port-forward svc/qdrant -n fluxibri-data 6333:6333 &
curl -fsS http://localhost:6333/metrics | head -n 5
```

1. Run the retriever integration tests against the new endpoint:

```bash
QDRANT_ENDPOINT=http://qdrant.fluxibri-data.svc.cluster.local:6333 \
make test-quick TEST_PATTERN=./tests/retriever/...
```

## PVC expansion & immutable fields

When changing a field that Kubernetes considers immutable (PVC size, enabling snapshot PVCs, etc.), follow the upstream playbook:

```bash
kubectl delete statefulset --cascade=orphan qdrant -n fluxibri-data
kubectl edit pvc qdrant-storage-qdrant-0 -n fluxibri-data  # repeat per PVC
scripts/deploy/qdrant.sh deploy/k3s/qdrant/values.prod.yaml
kubectl rollout restart statefulset/qdrant -n fluxibri-data
```

## Snapshot restore switch

Populate `snapshotRestoration` in a throwaway values overlay, run `helm upgrade`, wait for the restore to finish, then remove the block and upgrade again so restarts don’t re-apply the same snapshot (matches upstream docs).

```yaml
snapshotRestoration:
  enabled: true
  pvcName: "qdrant-external-snapshots"
  snapshots:
    - /qdrant/snapshots/context_builder/context.snap:context_builder
```

## Next steps

- Wire the retriever service to accept `QDRANT_ENDPOINT` / `QDRANT_API_KEY` from Viper and add feature flags for phased rollout.
- Extend the CI integration suite to spin up a disposable Qdrant via `helm template` + `kind` for regression tests.
- Update `docs/technical/guides/Context_Builder_Workflow.md` once Warp-Core reads from Qdrant collections by default.
