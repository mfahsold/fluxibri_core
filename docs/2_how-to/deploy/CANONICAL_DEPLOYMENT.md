---
title: "Canonical Deployment: Build & Release (Buildx + BuildKit)"
summary: "Canonical multi-arch build and deploy flow using Buildx + BuildKit with a Kaniko fallback."
updated: 2026-01-13
---

## Overview

This is the canonical deployment path for building, pushing, and deploying container images for Fluxibri.
All developers and automation must use this process; other deployment methods exist only as an absolute exception and are archived in `docs/7_archive/`.

## Canonical flow (high level)

1. Use Buildx (BuildKit) with a distributed builder cluster to produce multi-arch images and push a single manifest index.
2. If the distributed builder is unavailable for any architecture, a controlled Kaniko fallback runs per-arch builds and creates a manifest index (fallback is only used when necessary).
3. Tekton Pipelines orchestrate the above: tests → buildx → (conditional) kaniko fallback → deploy → smoke-test → report status.

## Why Buildx + BuildKit (canonical)

- True multi-arch images with manifest lists
- Native builds when nodes have matching architectures (fast and accurate)
- Supports secure forwarding (SSH, cache exporters) and integrates with BuildKit cache

## Fallback

- Kaniko is the robust fallback for single-arch builds when a native builder is temporarily unavailable; it requires a node running the desired architecture or QEMU support.

## Tekton integration (how to run)

- Pipeline: `ci/buildx-multiarch-pipeline` (namespace: `ci`)
- Trigger: GitHub push/PR triggers create a PipelineRun via the `github-build-listener` TriggerTemplate
- Example (manual run):

  ```bash
  kubectl -n ci apply -f deploy/ci/tekton/pipelines/pipeline-buildx-fallback.yaml
  # create a PipelineRun that points to image mfahsold/fluxibri_core:canary
  cat <<EOF | kubectl -n ci apply -f -
  apiVersion: tekton.dev/v1beta1
  kind: PipelineRun
  metadata:
    generateName: buildx-multiarch-run-
  spec:
    pipelineRef:
      name: buildx-multiarch-pipeline
    params:
      - name: REPO_URL
        value: https://github.com/mfahsold/fluxibri_core.git
      - name: REVISION
        value: main
      - name: IMAGE
        value: 192.168.1.12:30500/mfahsold/fluxibri_core:canary
    workspaces:
      - name: source
        volumeClaimTemplate:
          spec:
            accessModes:
              - ReadWriteOnce
            resources:
              requests:
                storage: 1Gi
      - name: kubeconfig
        secret:
          secretName: ci-kubeconfig
      - name: dockerconfig
        secret:
          secretName: ci-registry-dockercfg
  EOF
  ```

## Required secrets & config

- `ci-kubeconfig` (kubeconfig secret for deploy task)
- `ci-registry-dockercfg` (dockerconfigjson for Kaniko/Buildx to push)
- BuildKit: ensure distributed builder is installed (see `deploy/k3s/Makefile` target `build-setup` and `scripts/setup-distributed-buildkit.sh`)

## Verification

- Smoke test: `deploy/ci/tekton/scripts/run_smoke_test.sh` posts a signed test webhook to Trigger and validates that a PipelineRun was created.
- After successful run: verify image in registry and that deployment rollouts succeed.

## Exceptions & archival

- Other deployment paths are archived under `docs/7_archive/` and must not be used unless approved; any ad-hoc process must be accompanied by a documented reason and an owner.

---

Guidelines: keep this document English-only and canonical; update it only after successful verification of the build pipeline in-cluster.
