# Next Cycle Plan: Operational Excellence & Automation (January 2026)

## Overview

This plan outlines the next phase of development for Fluxibri Core, focusing on stabilizing the infrastructure, automating CI/CD workflows, and ensuring cluster-wide configuration consistency (DRY).

## Core Objectives

### 1. Cluster Drift Detection & Audit (Operational Excellence)

**Goal:** Ensure that `config-global.yaml`, `CLUSTER_STATE.md`, and the actual Kubernetes cluster stay in sync.

- **Action:** Implement a `cluster-audit` tool/script.
- **Verification:** Compare node IPs, labels, and roles between documentation and live state.
- **Outcome:** A CronJob that alerts on architectural drift.

### 2. Fluxibri-Native Ingress (Traefik Hardening)

**Goal:** Transition from K3s default Traefik to a tailored, multi-tier Ingress configuration.

- **Action:** Refactor `deploy/k3s/core/traefik/` to include IngressRoutes and custom Middlewares.
- **Feature:** Support for hardware-aware routing (e.g., routing inference requests to specific GPU nodes via Ingress).
- **Outcome:** More robust, configurable entry point for cluster services.

### 3. CI/CD Pipeline Scaffolding (Tekton)

**Goal:** Automate the multi-arch build and deploy cycle for core services.

- **Action:** Create Tekton Tasks and Pipelines in `deploy/tekton/` for:
  - Lean Orchestrator
  - MCP Servers
  - llama-box components
- **Outcome:** Reliable, reproducible builds directly within the cluster registry.

### 4. Mesh Networking Integration (Netbird)

**Goal:** Enable secure, zero-trust connectivity between heterogeneous nodes.

- **Action:** Finalize `deploy/k3s/core/networking/netbird/` deployment.
- **Outcome:** Unified network layer across local and cloud burst workloads.

## Implementation Phases

| Phase | Task | Priority | Status |
| :--- | :--- | :--- | :--- |
| P1 | Cluster Drift Auditor | High | Planned |
| P2 | Traefik Config Consolidation | High | Planned |
| P3 | Tekton Pipeline Scaffolding | Medium | Planned |
| P4 | Netbird Mesh Pilot | Low | Planned |

## Success Criteria

- [ ] Zero hardcoded IP drift between `config-global.yaml` and live nodes.
- [ ] All core services reachable via Traefik IngressRoutes with defined SLOs.
- [ ] Multi-arch build triggered via Tekton for at least one core component.
