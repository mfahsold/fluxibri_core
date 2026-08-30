---
title: "Canonical Build and Cluster Reconciliation"
summary: "Approved boundaries for image build/push and deliberate K3s mutation"
updated: 2026-08-30
---

# Canonical Build and Cluster Reconciliation

This is the repository's current operational boundary. It separates image
build/push from Cluster mutation so an imperative convenience command cannot
bypass context inspection, offline validation, or diff review. It is not a
live Cluster-status report; read
[`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md) for
dynamic facts.

## 1. Build and push an image

Use the Fluxibri CLI in build-only mode:

```bash
go run ./cmd/fluxibri deployment deploy <service> --build
```

This resolves the build/push registry and produces an image without applying
Kubernetes manifests. Use an explicit immutable tag and source directory when
the service contract requires them:

```bash
go run ./cmd/fluxibri deployment deploy montage-ai \
  --build \
  --source /path/to/montage-ai \
  --tag git-<sha>
```

The CLI's default and `--apply` modes technically invoke an imperative
`kubectl apply`. They are **not** the canonical Cluster rollout path because
they bypass the required K3s context/validate/diff sequence. The same applies
to its imperative `undeploy` command.

## 2. Inspect, validate, and reconcile Cluster state

Before any approved Cluster mutation, work from the repository root in this
order:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is the explicitly mutating baseline step. It is
idempotent, but it does change Cluster state. Stop after `diff` if the target
context, rendered change, ownership, or rollback boundary is unclear.

The validation gate renders the repository offline. Some checked-in
placeholder and Helm-backed inputs are explicitly skipped; a renderer or YAML
failure is not a successful validation. See the K3s Makefile output for the
exact skip list.

## 3. Service-specific rollout

After the baseline sequence, choose an approved, scoped declarative target
from the K3s Makefile:

```bash
make -C deploy/k3s help
```

The selected target must name its manifest owner, expected image reference,
preflight, post-rollout health check, and rollback. If no such target or
change contract exists, do not substitute `kubectl apply`, the CLI apply mode,
or a copied command. Create or update the owning issue and implement the
missing contract first.

## 4. Registry-client configuration

The implemented registry-client entrypoint is
`scripts/ops/push-registry-config.sh`. Begin with non-mutating checks:

```bash
bash scripts/ops/push-registry-config.sh --check
bash scripts/ops/push-registry-config.sh --dry-run
```

The script aligns containerd `hosts.toml` configuration for explicitly
configured nodes. A successful configuration check does not prove registry
availability, image correctness, or a successful rollout.

## 5. Data transfer boundary

There is currently no supported, repository-owned PVC sync entrypoint. The
former `scripts/ops/fluxibri-sync.sh` command was removed and must not be
copied from historical guides. Its replacement, including rsync/kubectl
argument separation, resume/compression behavior, and an exercised push/pull
dry-run, is tracked in GitHub issue #3335.

Do not substitute an ad-hoc `kubectl cp`, direct node login, or volume deletion
for that missing contract. For a time-sensitive transfer, obtain an
operator-approved procedure that names the data class, target PVC,
rollback/cleanup behavior, and validation evidence.

## 6. Related current documentation

- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [Local workstation inference](../../3_reference/Local_Workstation_Inference.md)
- [Open WebUI deployment](Open_WebUI_Deployment.md)
- [Advanced build and deployment boundaries](../dev/Advanced_Build_Workflows.md)
- [K3s state and ownership](../../../deploy/k3s/CLUSTER_STATE.md)
- [K3s Makefile](../../../deploy/k3s/Makefile)

Historical deployment snapshots are retained only for provenance. They do not
authorize an operational command or establish current Cluster state.
