---
title: "Montage AI Rollout Gap Analysis"
summary: "Structured triage of open issues and issue #3354 against Fluxibri rollout, observability, and operations requirements"
updated: 2026-03-09
---

# Montage AI rollout gap analysis (2026-03-09)

## Scope

This note consolidates:

- the currently relevant open GitHub issues for Montage AI and adjacent rollout hygiene
- the requirements in GitHub issue `#3354`
- current repo state in Fluxibri
- external best practices from Kubernetes, Docker Buildx, KEDA, Argo Rollouts, Google SRE, and OpenTelemetry

The goal is not to re-state the issue, but to turn it into a persona-based execution path.

## Open issue triage

### `#3354` Montage AI cluster rollout requirements (MoE-ready)

Status: **valid and actionable**

Why it matters:

- It captures real production gates that are only partially present in the repo today.
- Several referenced files in the issue do not currently exist at the referenced paths:
  - `docs/cluster-deploy.md`
  - `deploy/k3s/pre-flight-check.sh`
  - `docs/operations/preview-slo.md`
  - `docs/operations/rollback.md`

Interpretation:

- The requirements are directionally correct.
- The implementation is fragmented across other files and scripts.
- The issue should be resolved by consolidation, not by adding another parallel doc tree.

### `#3353` `chess.fluxibri.lan` not reachable

Status: **likely environment / DNS path issue, not the main Montage blocker**

Current hypothesis:

- This looks more like local name resolution / ingress reachability than a Montage-specific rollout defect.
- It should be handled separately from `#3354`.

### `#3349` and `#3348` LiteLLM `health_check_interval`

Status: **duplicate / documentation-config hygiene**

Interpretation:

- These are important DRY fixes, but they do not block Montage rollout directly.
- They should be cleaned up to reduce operator confusion during rollout work.

### `#3347` Performance tier vision should be enabled

Status: **likely already resolved in docs**

Current evidence:

- `docs/2_how-to/dev/LLM_API_USAGE.md` describes the performance tier as `2B-VL (vision)`.
- `docs/2_how-to/dev/LLM_API_USAGE.md` explicitly says vision is supported.
- `DEVELOPER_QUICKSTART.md` describes the performance tier as vision-capable.

Interpretation:

- `#3347` now looks stale unless there is runtime evidence that vision is still disabled.

## Repo state vs. `#3354`

### Already present

- Multi-arch policy exists:
  - `docs/5_development/MULTIARCH_POLICY.md`
- Multi-arch image verification script exists:
  - `scripts/ops/check-image-multiarch.sh`
- Preview benchmark script exists:
  - `scripts/ci/preview-benchmark.sh`
- Cluster-specific preview SLO runbook exists, but under a different path:
  - `docs/2_how-to/deploy/montage-preview-slo.md`
- Montage AI manifests already declare mixed-arch scheduling and RWX PVC usage:
  - `deploy/k3s/apps/montage-ai/deployment.yaml`
  - `deploy/k3s/apps/montage-ai/workers.yaml`

### Partially present

- Preflight exists conceptually in Tekton and architecture docs, but not as the exact operator script named in `#3354`.
- SLO verification exists for preview latency, but the acceptance gate is incomplete:
  - no enforced cache-hit gate in the benchmark script
  - no canary asset/conflict scenario automation
- RWX storage manifests exist, but there is no single Montage rollout proof that PVC binding and writeability are validated end-to-end.
- KEDA exists in the cluster and Montage uses a Redis trigger, but safe defaults are not yet documented as a production policy.

### Missing or weak

- Immutable rollout tags are not enforced.
  - `montage-ai` manifests still use mutable image references without an explicit immutable rollout contract.
- Rollback drill documentation is missing at the canonical path referenced by `#3354`.
- MoE telemetry is not visible as a defined dashboard/logging contract.
  - No canonical metrics for conflict rate, auto-apply rate, review queue depth, or expert timeouts are wired here.
- Human-review persistence and auditability are not documented as an operational guarantee.
- Registry verification from every node is not represented as a single preflight artifact.

## External best practices

### 1. Immutable images and pull behavior

Best practice:

- Kubernetes recommends avoiding mutable-only `:latest` in production and using digests or immutable tags.
- Docker multi-platform builds should publish manifest lists / image indexes, not ad-hoc per-arch tags only.

Why it matters for Fluxibri:

- Mixed `amd64` / `arm64` nodes make mutable tags and weak manifest handling especially risky.
- `#3354` is correct to require immutable deployment tags for rollout and rollback.

Sources:

- Kubernetes images docs: https://kubernetes.io/docs/concepts/containers/images/
- Docker multi-platform builds: https://docs.docker.com/build/building/multi-platform/

### 2. RWX storage must be validated as behavior, not just YAML

Best practice:

- `ReadWriteMany` in a PVC is only meaningful if the storage backend actually supports concurrent multi-node semantics and the workload tests it.
- Community operator experience consistently points to NFS/RWX setups failing in practice because manifests validate while runtime permissions, locking, or path stability do not.

Why it matters for Fluxibri:

- Montage depends on shared `/data/input`, `/data/output`, `/data/music`, `/data/assets`.
- The acceptance criterion should be a write/read/bootstrap marker test across more than one node, not just PVC `Bound`.

Sources:

- Kubernetes persistent volumes / access modes: https://kubernetes.io/docs/concepts/storage/persistent-volumes/#access-modes
- Community discussion example: https://www.reddit.com/r/kubernetes/comments/1532xfs/how_do_you_handle_storage_for_workloads_that_need/

### 3. KEDA needs explicit safety defaults

Best practice:

- KEDA `pollingInterval`, `cooldownPeriod`, fallback behavior, and trigger semantics must be chosen deliberately.
- Prometheus- and queue-based scalers need null/empty metric handling and sensible activation thresholds to avoid thrash or silent under-scaling.

Why it matters for Fluxibri:

- Montage workers are heavy ffmpeg workloads; a queue scaler without explicit safety policy can either starve previews or explode resource use.
- `minReplicaCount: 1` in the current Montage `ScaledObject` is conservative, but that should be documented as an operator decision, not an accident.

Sources:

- KEDA ScaledObject spec: https://keda.sh/docs/2.18/reference/scaledobject-spec/
- KEDA Prometheus scaler: https://keda.sh/docs/2.18/scalers/prometheus/
- Community discussion example: https://github.com/kedacore/keda/discussions/5585

### 4. Canary + rollback should be metrics-driven

Best practice:

- Rollback readiness is not just `kubectl rollout undo`; it needs rollback triggers and an exercised drill.
- Canary analysis should use representative traffic/assets and objective thresholds.

Why it matters for Fluxibri:

- `#3354` already names the right triggers: SLO breach, high conflict/error rates, crashloop instability.
- The missing piece is an executable drill and artifact trail.

Sources:

- Argo Rollouts analysis: https://argo-rollouts.readthedocs.io/en/stable/features/analysis/
- Google SRE workbook, canarying releases: https://sre.google/workbook/canarying-releases/

### 5. MoE telemetry should follow standard observability vocabulary

Best practice:

- LLM and agent systems should emit metrics/traces using stable semantic naming where possible.
- Domain metrics should be added on top of standard request/model/error dimensions, not instead of them.

Why it matters for Fluxibri:

- Montage-specific MoE metrics are needed, but they should sit alongside standard dimensions like model, operation, latency, token usage, and error type.
- This keeps Grafana/Loki/OTel integration maintainable.

Sources:

- OpenTelemetry GenAI semantic conventions: https://opentelemetry.io/docs/specs/semconv/gen-ai/

## Persona-based execution path

### Persona 1: Platform engineer

Primary goal:

- make rollout artifacts deterministic across mixed nodes

Must own next:

1. Replace mutable-only Montage image usage with immutable tags or digests.
2. Add a canonical preflight script for operator use that checks:
   - cluster connectivity
   - required binaries
   - unresolved placeholders
   - registry reachability
   - multi-arch manifest presence
3. Add a node-by-node registry pull verification step.
4. Convert the current fragmented references into one canonical deploy path.

Definition of done:

- an operator can run one preflight command and get a pass/fail artifact

### Persona 2: Storage and runtime operator

Primary goal:

- prove that shared media state survives real rollout conditions

Must own next:

1. Validate RWX PVC binding for all Montage paths.
2. Run cross-node write/read/bootstrap marker checks.
3. Document PVC recreation and ready-marker recovery workflow.
4. Add an explicit smoke test for path writeability before worker scale-up.

Definition of done:

- storage is verified by behavior, not by manifest existence alone

### Persona 3: SRE / rollout owner

Primary goal:

- turn preview quality into a release gate

Must own next:

1. Extend the benchmark path so it validates:
   - p50 preview latency
   - p95 preview latency
   - proxy cache hit rate
2. Define representative canary assets and conflict scenarios.
3. Write and execute a rollback drill for web and worker deployments.
4. Persist known-good image references for immediate undo.

Definition of done:

- staging rollout either passes objective gates or rolls back on known triggers

### Persona 4: AI/MoE product owner

Primary goal:

- ensure MoE failures degrade safely and remain reviewable

Must own next:

1. Define the canonical MoE metrics:
   - `montage_moe_conflict_rate`
   - `montage_moe_auto_apply_rate`
   - `montage_moe_pending_review_queue_depth`
   - `montage_moe_expert_timeout_total`
   - `montage_moe_expert_error_total`
2. Define fallback behavior when experts fail or exceed timeout.
3. Ensure human-review decisions are persisted and auditable.
4. Add these metrics/logs to staging dashboards before production rollout.

Definition of done:

- MoE is observable, degradable, and auditable

## Recommended implementation order

### Phase 1: consolidate the operator contract

- Add canonical preflight script and wire existing checks into it.
- Create canonical rollback doc.
- Move / link SLO doc references so `#3354` points to real files.

### Phase 2: harden image and storage guarantees

- Enforce immutable tags.
- Add node-by-node registry pull verification.
- Add RWX runtime validation job.

### Phase 3: make the rollout measurable

- Extend preview benchmark to include cache-hit gating and artifacts.
- Add canary scenario set.
- Define rollback triggers in writing.

### Phase 4: make MoE production-safe

- Add telemetry surface.
- Add fallback path.
- Add review persistence / audit trail checks.

## Recommended immediate repo tasks

These are the highest-signal next tasks for Fluxibri:

1. Create `deploy/k3s/pre-flight-check.sh` as the canonical operator entrypoint, but reuse existing scripts and policies instead of duplicating logic.
2. Create `docs/operations/rollback.md` and point it to exact `kubectl rollout history/undo` and rollback-trigger policy for Montage.
3. Create or relocate `docs/operations/preview-slo.md` so the issue references a real canonical target.
4. Extend `scripts/ci/preview-benchmark.sh` to fail on missing cache-hit evidence, not just latency.
5. Replace mutable Montage rollout references with immutable tags or digests.

## Decision

`#3354` should be treated as the current primary rollout-hardening issue for Montage AI.

The correct response is not to add more parallel docs or one-off scripts. The correct response is to consolidate the existing Fluxibri building blocks into one deployable, testable, rollback-safe operator path.
