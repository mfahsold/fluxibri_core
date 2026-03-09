---
title: "Montage AI Deployment Contract"
summary: "Delivery contract for the Montage AI team so Fluxibri can deploy the project via one canonical command"
updated: 2026-03-09
---

# Montage AI deployment contract

This document is the **handover contract** for the Montage AI team.

It is intentionally not a manual rollout guide. Its purpose is to define what Montage AI must deliver so Fluxibri can deploy it through one canonical command:

```bash
fluxibri deployment deploy montage-ai --source /path/to/montage-ai --tag <immutable-tag>
```

## Goal

Fluxibri should be able to:

- build an external Montage AI source tree
- push the image to the externally reachable cluster registry
- apply Fluxibri-owned Kubernetes manifests
- pin the deployment to an immutable tag
- repeat the same action idempotently
- roll back to a known-good tag when needed

## Team contract

### 1. Image contract

The Montage AI team must provide:

- a working container build from the project root or another explicitly documented source directory
- a multi-arch image (`linux/amd64`, `linux/arm64`) unless a service is explicitly single-arch
- deterministic image tags suitable for rollback
- no production dependency on mutable-only `latest`

If a component is single-arch, the team must also provide:

- the reason
- the required node architecture
- the scheduling constraint needed in Fluxibri manifests

### 2. Configuration contract

The project must not rely on hardcoded:

- registry URLs
- node names
- IP addresses
- credentials
- local filesystem paths outside the declared runtime paths

Required runtime settings must be injectable by:

- env vars
- ConfigMaps
- Secrets

### 3. Runtime contract

The project must work with these shared cluster paths:

- `/data/input`
- `/data/output`
- `/data/music`
- `/data/assets`

The application must also provide:

- readiness behavior that reflects real service readiness
- liveness behavior that does not flap during normal startup
- predictable startup for preview and worker modes

### 4. Performance contract

The project must expose the settings needed for Fluxibri-side tuning, especially:

- preview path quality/performance toggles
- ffmpeg hardware acceleration mode
- worker parallelism
- queue behavior
- cache directory locations

These settings must be externally configurable without rebuilding the image.

### 5. Observability contract

The project must emit or expose enough signals for Fluxibri to gate rollout quality:

- preview latency
- proxy cache hit rate
- worker failures
- queue depth
- MoE conflict/error/timeout metrics

For MoE-specific behavior, the team must define:

- conflict rate
- auto-apply rate
- pending review queue depth
- expert timeout/error counters
- fallback behavior when expert execution fails

### 6. Rollback contract

The team must always provide:

- a known-good image tag
- a new candidate image tag
- a short note on data or migration compatibility if relevant

Fluxibri owns rollout and rollback mechanics, but Montage AI owns release traceability.

## Persona responsibilities

### Platform engineer

- owns canonical command compatibility
- owns registry/image/tag contract
- owns multi-arch and manifest compatibility

### Storage and runtime operator

- owns RWX path assumptions
- owns bootstrap marker and PVC recreation behavior
- owns writeability and recovery checks

### SRE / rollout owner

- owns preview SLO gate
- owns canary scenarios
- owns rollback trigger policy

### AI/MoE owner

- owns MoE fallback semantics
- owns review/audit semantics
- owns MoE observability surface

## Canonical command patterns

### Full deploy of external source

```bash
fluxibri deployment deploy montage-ai \
  --source /path/to/montage-ai \
  --tag git-<sha>
```

### Apply a prebuilt image tag only

```bash
fluxibri deployment deploy montage-ai \
  --apply \
  --tag git-<sha>
```

## Fluxibri-owned artifacts

Fluxibri keeps ownership of:

- Kubernetes manifests under `deploy/k3s/apps/montage-ai/`
- rollout policy
- registry routing
- cluster-specific SLO and rollback docs

Montage AI keeps ownership of:

- application source
- image build correctness
- runtime knobs
- domain metrics and MoE semantics

## Acceptance for handover

The handover is complete when the Montage AI team can provide:

1. Source path for build
2. Immutable image tag
3. Multi-arch status
4. Required runtime env/config variables
5. Required storage paths
6. SLO-relevant metrics
7. Known-good rollback tag
