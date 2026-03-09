---
title: "Rollback"
summary: "Stable operator rollback reference for canonical Fluxibri deployments"
updated: 2026-03-09
---

# Rollback

## Principle

Rollbacks are done to a **known-good immutable image tag**, not to a mutable moving target.

For Montage AI, Fluxibri owns the cluster-side rollback mechanics, while the Montage AI team must always provide:

- the candidate tag
- the known-good tag
- any migration compatibility warning

## Canonical rollback flow

### Inspect rollout history

```bash
kubectl rollout history deployment/montage-ai-web -n montage-ai
kubectl rollout history deployment/montage-ai-worker -n montage-ai
```

### Re-apply a known-good tag through the canonical path

```bash
fluxibri deployment deploy montage-ai --apply --tag <known-good-tag>
```

### Emergency Kubernetes-native undo

```bash
kubectl rollout undo deployment/montage-ai-web -n montage-ai
kubectl rollout undo deployment/montage-ai-worker -n montage-ai
```

## Rollback triggers

Roll back when one or more of these conditions hold:

- preview SLO breach
- crashloop instability
- sustained worker failure spike
- MoE conflict/error rates exceed accepted rollout threshold
- fallback path fails to preserve user-facing edit flow

## Notes

- Prefer tag-based re-apply over history-only undo when you need deterministic reproducibility.
- Keep the known-good tag in the issue/PR/release note for the handover.
