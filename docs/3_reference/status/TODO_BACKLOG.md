---
title: "Status Backlog & TODO"
summary: "Single backlog for outstanding tasks, prioritized by strategic impact."
updated: 2026-01-10
---

# Status Backlog & TODO

This backlog consolidates outstanding tasks prioritized by strategic alignment. See `docs/5_development/STRATEGIC_ALIGNMENT_ANALYSIS.md` for context.

---

## 🔴 CRITICAL - MVP Blocker

### Code Cleanup

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Archive dead Go modules (pkg/latent, pkg/deepresearch, pkg/lora, pkg/evaluation, pkg/jobstatus, pkg/backchannel, pkg/flightrecorder, pkg/memorystore, pkg/stack, pkg/ringbuffer) | core | 1-2 days | TODO |
| Consolidate deployment to K3s only (archive compose, helm) | ops | 3-4 days | TODO |

### Documentation

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Merge `docs/index.md` with new structure | docs | 2h | TODO |
| Create role-based guides (DEPLOY.md, DEVELOP.md, OPERATE.md) | docs | 1 week | TODO |

---

## 🟠 HIGH - Enables MVP Launch

### Infrastructure

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Implement KEDA + Carbon-Aware Autoscaling | infra | 2-3 weeks | TODO |
| Implement Cloud GPU Burst (cgpu integration) | infra | 2-3 weeks | TODO |
| Debug GPU container healthcheck endpoint | infra | 2h | TODO |
| Verify `rocm-smi` inside GPU pod | infra | 1h | TODO |
| Uncordon/reprovision `codeai-fluxibriserver` after BIOS fix | infra | 2h | TODO |
| Implement model deployment strategy (local registry / offline pull) | infra | 4h | TODO |

### Quality

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Add pre-commit hook: go test + coverage check | qa | 2h | TODO |
| Setup GitHub Actions CI (test, lint, build, smoke test) | qa | 4h | TODO |
| Achieve 70% test coverage for core packages | qa | 1 week | TODO |

---

## 🟡 MEDIUM - Improves MVP Quality

### DevOps

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Consolidate scripts to Makefile entry-point | devops | 1-2 weeks | TODO |
| SSD rollout for GPU workers | infra | 2-3h | TODO |
| SSD rollout for CPU workers | infra | 2-3h | TODO |
| PVC cleanup CronJob | infra | 1h | TODO |
| Migrate registry to dedicated node | infra/ops | 4h | TODO |

### Documentation

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Create `service.build.yaml` example for montage-ai | docs | 1-2h | TODO |
| Create `docs/2_how-to/deploy/Flux_Automation_Template.md` | docs | 2-3h | TODO |
| Add `docs/3_reference/Environment_Variables.md` | docs | 30m | TODO |
| Add `make setup-builder` to DX quick-ref | docs | 30m | TODO |
| Finish `BUILD_AND_DEPLOY.md` validation | docs | 2h | TODO |
| Document AMD64 Exo limitation clearly | docs | 2-3h | TODO |

### Product

| Task | Owner | Effort | Status |
|------|-------|--------|--------|
| Create Energy Efficiency Demo (tutorial + script + dashboard) | product | 1 week | TODO |
| Decide: live test status page vs. archived snapshots | ops/docs | 2h | TODO |

---

## 🟢 LOW - Backlog (Q2 2026+)

### Features

| Task | Owner | Effort | Timeline |
|------|-------|--------|----------|
| Multi-Tenancy (RBAC, namespace isolation, billing) | platform | 3-4 weeks | Q2 2026 |
| Contextual Retrieval RAG | ml | 1-2 weeks | Q1/Q2 2026 |
| n8n Agentic Workflows (pre-built templates) | ml | 2-3 weeks | Q2 2026 |
| GraphRAG / Knowledge Graphs | ml | TBD | Q2+ 2026 |

### Infrastructure

| Task | Owner | Effort | Timeline |
|------|-------|--------|----------|
| AMD64 Exo Support (pending upstream fix) | infra | TBD | Q2 2026 |
| Integration testing with AI agents | ops | TBD | Phase 3 |
| Prometheus metrics + Grafana dashboards expansion | monitoring | TBD | Ongoing |

---

## Completed (2026-01-10)

- [x] Archive redundant documentation structure (docs/archive → docs/7_archive)
- [x] Consolidate duplicate directories in docs/2_how-to/
- [x] Remove root-level duplicate folders (/1_tutorials, /4_explanation)
- [x] Archive stub files to docs/7_archive/stubs_archived/
- [x] Archive redundant scripts (setup-ssh-ca-simple, 6 setup wrappers, cleanup_dev_stack)

---

## Notes

- Use labels `status/backlog` and `status/priority` when creating GitHub issues
- When an item is done, move to Completed section with date
- See `STRATEGIC_ALIGNMENT_ANALYSIS.md` for full context and rationale
