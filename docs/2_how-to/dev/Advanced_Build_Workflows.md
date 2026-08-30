---
title: "Advanced Build and Deployment Boundaries"
summary: "Current supported build entrypoints and historical treatment of unaccepted automation"
updated: 2026-08-30
---

# Advanced Build and Deployment Boundaries

This page distinguishes supported entrypoints from exploratory automation.
It is not evidence that a CI pipeline, registry endpoint, or Cluster service is
currently running. Read [`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md)
for dynamic Cluster facts.

## Supported image build and push entrypoint

The repository-owned CLI command builds and pushes an image when invoked with
`--build`:

```bash
go run ./cmd/fluxibri deployment deploy <service> --build
```

It is not the canonical Cluster apply path. The CLI's default and `--apply`
modes invoke an imperative `kubectl apply` without the required K3s
context/validate/diff sequence.

For a Cluster change, use the scoped K3s Makefile and only continue to the
explicitly approved mutation after context, validation, and diff review:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating. A service-specific rollout needs its own
approved declarative K3s target or change contract; do not substitute the CLI
apply mode for one.

## Registry client configuration

`scripts/ops/push-registry-config.sh` is the implemented registry-client
configuration entrypoint. Start with its non-mutating checks:

```bash
bash scripts/ops/push-registry-config.sh --check
bash scripts/ops/push-registry-config.sh --dry-run
```

Only use a write mode after confirming the target nodes and the current
registry state. It generates containerd `hosts.toml` client configuration; it
does not make an unverified registry or deployment healthy.

## Historical and experimental automation

Earlier revisions described manual Tekton PipelineRuns, a legacy registry
helper, fixed cluster sizing, and copied SSH-secret instructions. Those are
not current operational contracts. Do not recreate their paths or infer that
nightly CI is enabled from their presence in old documentation.

Any future Cluster-native CI must have an owned manifest, explicit trigger,
credential boundary, health/rollback evidence, and an accepted operator
runbook before it becomes a supported workflow.

## Related documentation

- [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md)
- [Local workstation inference](../../3_reference/Local_Workstation_Inference.md)
- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [Canonical deployment](../deploy/CANONICAL_DEPLOYMENT.md)
- [Local registry architecture](../../4_explanation/Local_CI_Registry_Concept.md)
