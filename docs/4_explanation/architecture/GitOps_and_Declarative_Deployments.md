---
title: "GitOps and Declarative Deployments"
summary: "Explanation of Fluxibri's move from imperative bash to declarative Make/Kustomize patterns"
updated: 2026-03-13
---

# GitOps and Declarative Deployments (SOTA 2026)

To minimize operational friction and adhere to Kubernetes best practices, the Fluxibri Core repository enforces a strict **Declarative Deployment Model**. 

## The Downfall of Imperative Bash Loops

Historically, the project contained monolithic bash scripts (e.g., `reconcile_cluster_baseline.sh`, `cluster-harmonize.sh`, `push-registries.sh`) that executed sequential `kubectl apply -f` loops. Over time, this imperative approach led to:

1. **Drift & Addition Bias**: Scripts accumulated isolated edge-cases, workarounds, and legacy targets without cleanly removing old state.
2. **Brittle Execution**: A failure in the middle of a script often left cluster states hanging, necessitating complex retry logic.
3. **Hardcoded Overrides**: Imperative scripts encouraged inline patching rather than tracking configurations natively in Kustomize.

## The GitOps Standard (SOTA 2026)

Fluxibri now fully leverages **Make + Kustomize**.

### 1. `make` as the Entrypoint

The `deploy/k3s/Makefile` serves as the singular executor for operations, replacing standalone `*.sh` orchestrator wrappers.

**Examples:**
- `make mcp-deploy` - Applies MCP Servers (via Kustomization).
- `make deploy-cognee` - Applies Cognee components.

*By standardizing on Make, developers possess a self-documenting list of commands natively mapped to operational requirements.*

### 2. Pure Declarative Baselines

The `scripts/ops/reconcile_cluster_baseline.sh` is now strictly restricted to checking registry health, CRDs, and cluster state validation. It explicitly **does not** inject dynamic configs using `kubectl apply`. 

Application deployments fall entirely under declarative constructs:
- Kustomize `kustomization.yaml` binds ConfigMaps to Deployments.
- Services define their bounds structurally without CLI overrides.

### 3. Deletion of Legacy Shims

To enforce clean cognitive boundaries ("Anti-Addition Bias"), obsolete redirect scripts (e.g. `cluster-harmonize.sh` -> `harmonize-claude.sh`) have been actively deleted from the repository. This aligns with the canonical requirement: **Archive and Delete aggressively**.

## Summary for Developers and AI Agents
- **Avoid:** Writing scripts featuring `kubectl apply -f <file>`.
- **Use:** Kustomize bases/overlays executed through `make`.
- **Enforce:** If a script essentially acts as a wrapper for Kustomize, it should be a Make target instead.

