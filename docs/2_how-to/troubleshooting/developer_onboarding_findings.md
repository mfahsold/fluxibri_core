---
title: "Developer Onboarding Findings and Fixes"
summary: "Documented quickstart onboarding issues, root causes, and mitigations for reliable first-run setup."
updated: 2026-03-07
---

This page captures recurring issues found while debugging onboarding flows around `quickstart.sh` and related setup scripts.

## Issues and Resolutions

### 1) Missing model configuration variables

- **Problem:** `quickstart.sh` reported missing model configuration for recently added models.
- **Root cause:** New model repository variables were added without matching `*_PATH` variables.
- **Affected areas:** `.env.example`, `.env`, `scripts/quickstart/prepare.sh`.
- **Resolution:** Added missing `*_PATH` variables and aligned variable pair handling in the prepare step.
- **Result:** New developer setup no longer fails on incomplete model mappings.

### 2) Incorrect model repository mapping

- **Problem:** Alternate coder model repository pointed to a non-existent upstream path.
- **Root cause:** Repository identifier drifted from actual published model naming.
- **Affected areas:** `.env.example`, `.env`.
- **Resolution:** Corrected repository location and corresponding model path.
- **Result:** Model downloads complete without 404 failures.

### 3) Missing debug logging function in prepare script

- **Problem:** `prepare.sh` called `flux_log_debug` even when unavailable in the current shell context.
- **Root cause:** Missing fallback function definition for debug logging.
- **Affected area:** `scripts/quickstart/prepare.sh`.
- **Resolution:** Added safe fallback behavior when debug logger is not defined.
- **Result:** Preparation script no longer fails with `command not found`.

### 4) ONNX Runtime install collisions

- **Problem:** ONNX runtime installation failed due to overwrite collisions in include directories.
- **Root cause:** Install step wrote headers into existing paths without cleanup/normalization.
- **Affected area:** `scripts/install_onnxruntime.sh`.
- **Resolution:** Added deterministic cleanup and consistent header destination handling.
- **Result:** ONNX installation succeeds more reliably across architectures.

### 5) Slow and unstable CGO-heavy build phase

- **Problem:** Build phase intermittently timed out or stalled during CGO-heavy compilation.
- **Root cause:** Overly aggressive parallelism for CPU/memory-constrained environments.
- **Affected area:** `scripts/quickstart/build.sh`.
- **Resolution:** Reduced parallelism for CGO-heavy build sections while keeping non-CGO steps efficient.
- **Result:** Faster and more predictable onboarding builds.

## Operational Insights for New Developers

### Environment precedence

Use this precedence when debugging setup values:

1. `.env.example` (template)
2. `.env` (project defaults)
3. `.env.local` (developer overrides, highest priority)

If behavior is unexpected, inspect all three and confirm effective values.

### Model variable pattern

For every model entry, keep repository and path variables aligned:

- `*_MODEL_REPO`
- `*_MODEL_PATH`

Mismatched pairs are the most common source of onboarding model failures.

### Practical first-run checklist

- Run `make check-prereqs` before first `quickstart.sh` execution.
- Confirm required model variables exist in `.env`/`.env.local`.
- Re-run quickstart only after fixing configuration drift; avoid partial manual edits mid-run.

## Scope

This document focuses on onboarding issues observed in local developer setup flows. For cluster deployment and production-grade operations, use the canonical runbooks in the Diátaxis documentation tree.
