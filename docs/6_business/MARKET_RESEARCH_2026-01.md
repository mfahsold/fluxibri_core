---
title: "Market Research Update (2026-01)"
summary: "Competitive refresh vs. Ollama, KubeAI, vLLM, SageMaker with audit/observability angle"
updated: 2026-01-05
---

## Scope
- Re-evaluate core competitors (Ollama, KubeAI, vLLM, SageMaker) with focus on observability, compliance, and multi-arch builds.
- Highlight differentiators added this cycle: audit dashboard + alerts, DRY build manifests, preflight checks.

## Findings (snapshot)
- **Ollama:** Excellent DX, but no cluster-grade observability or audit logging; single-node bias remains. Limited multi-arch build story beyond prebuilts.
- **KubeAI:** Strong Kubernetes-native operator, but heterogeneous GPU mix and energy-aware scheduling are still community-managed. Audit/alerts depend on user setup; no turnkey dashboard.
- **vLLM:** Best-in-class single-node throughput; lacks MCP, audit logging, and heterogeneous orchestration out-of-the-box. Observability requires custom Prometheus wiring.
- **SageMaker:** Managed compliance and CloudTrail, but no local-first privacy. Cost and latency remain the key drawbacks for on-prem workloads.

## Fluxibri position (delta this iteration)
- **Audit visibility:** Loki-backed audit logs with Grafana dashboard and PrometheusRule alerts (Forbidden spike, anonymous access, high secret reads).
- **Build DX:** Manifest-driven multi-arch builds (`service.build.yaml`), preflight checks, and builder/registry validation.
- **Privacy/local-first:** No external data egress; audit trail covers API interactions for forensics/compliance.

## Risks / Gaps
- Alerting: Alertmanager delivery is opt-in; ensure receivers/rotations are documented.
- Dashboard coverage: Audit board is minimal; consider panels for top verbs, top users, and geo/time clustering.
- Benchmark currency: Refresh performance numbers quarterly (vLLM may ship improvements).

## Next research actions
1) Add two niche competitors for edge (e.g., BentoML, mlc-llm) and reevaluate edge latency/footprint.
2) Validate cost model assumptions with updated energy metrics (Kepler) and 2026 GPU pricing.
3) Extend observability comparison to include tracing (OTel) once Jaeger integration ships.
