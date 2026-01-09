# CRDs overlay (optional)

Purpose: stage CRDs (e.g., Prometheus Operator, Tekton, ESO) before core/apps deploys.

Usage:

- Add CRD manifests or kustomization references here.
- Update `kustomization.yaml` resources accordingly.
- Apply via `make -C deploy/k3s namespaces-crds` or as part of `bootstrap-full`.
