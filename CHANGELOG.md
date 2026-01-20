---
title: "Changelog"
summary: "Canonical changelog for Fluxibri Core — keep this in root"
updated: 2026-01-13
---

# Changelog

*Feathered scribes track each shimmer of progress.*

All notable changes to this project will be documented in this file.

<!-- markdownlint-disable MD007 MD025 MD030 -->

# Unreleased

### 2026-01-20 — Android emulator PoC (staging)

#### Added

- `deploy/k3s/android-emulator`: kustomize **base** + **secure** overlay (NetworkPolicy, ServiceAccount/RBAC, resource limits, pod‑security annotations) — PoC for running containerized Android emulators with adb exposed via ClusterIP.
- `scripts/ops/android-emulator-smoke.sh` (improved): namespace auto‑create, adb‑race resilience, CI/IDEMPOTENT mode and clearer logging.
- `deploy/k3s/Makefile` targets: `deploy-android-emulator`, `smoke-android-emulator` for DX convenience.
- Optional CI smoke workflow: `.github/workflows/android-emulator-smoke.yml` (runs only when `KUBE_CONFIG` secret is present).

#### Changed

- Emulator runtime hardened for headless clusters: set `QT_QPA_PLATFORM=offscreen` and added a more tolerant readinessProbe to avoid X11/Qt failures in headless environments.
- Documentation: `deploy/k3s/android-emulator/README.md` extended with deployment and hardening steps (node‑isolation, RBAC, PVC guidance).

#### Fixed

- Smoke test race conditions where `adb` or the emulator device were not yet responsive — smoke runner now waits and emits structured diagnostics on failure.
- Live cluster: applied a targeted StatefulSet patch (env + readiness) to recover a stuck emulator pod (KVM acceleration was available; Qt plugin required offscreen mode).

#### Impact

- ✅ PoC deployed and verified in-cluster (adb device visible; smoke test passed).  
- ⚠️ PoC image remains unapproved for production — replace with curated, SBOMed image before promoting to prod.  
- ⚠️ Pod requires privileged access to `/dev/kvm` — keep on tainted/isolated nodes only.

## [2026-01-13-III] - Codebase Stabilization & Canonical CI/CD

### Added

- **Tekton CI:** Implemented optimized in-cluster CI pipeline with shallow clone (`--depth 1`) support for fast checkout of 3GB+ repo.
- **Tekton CI:** Multi-arch build pipeline with Buildx + Kaniko fallback logic for robust image generation.

### Changed

- **Codebase:** Stabilized Go imports by redirecting raw `proto/` references to generated `internal/gen/proto/go/` packages.
- **Cleanup:** Mass-archived 27+ legacy/outdated deployment documents to `docs/7_archive/deployment_outdated_2026-01-13/`.
- **Cleanup:** Consolidated `tests/` and `scripts/` directories, moving hundreds of legacy benchmarks, experimental tests, and one-off operations scripts to `archive/`.
- **Cleanup:** Removed root-level clutter (ISO images, logs, Redundant Dockerfiles) to `archive/`.
- **Cleanup:** Archived broken/experimental packages (`parallel_orchestrator.go`, `warpstore`) to `archive/` to ensure `go mod tidy` and Docker builds succeed.
- **Dockerfile:** Optimized with multi-stage builds, `golang:1.24-alpine` base, and mandatory `build-base` for CGO reliability.

### Fixed

- **Go Mod:** Fixed dependency chain and tidied `go.mod` after removing unreachable unreachable packages.
- **Gitignore:** Updated to preserve archival structure while ignoring heavy artifacts.

## [2026-01-13-II] - Distributed Builds & Documentation Cleanup

### Changed

- **Registry:** Reverted to HTTP-only on port 30500 (KISS: no TLS complexity)
- **buildkitd.toml:** Updated to use `http = true` for plain HTTP registry
- **Distributed Builder:** 4-node `fluxibri` builder now functional (local, cp, gpu, worker)
- **AGENTS.md:** Added hardcoded values elimination guidance (Section 5)
- **AGENTS.md:** Added programming style principles to persona
- **README.md:** Added "Programming Style & Code Quality" section

### Documentation Cleanup

- **Archived:** `Developer_Build_Quickstart.md` (content duplicated in other guides)
- **Archived:** `Registry_TLS_Distributed_Build_Guide.md` (TLS no longer used)
- **Updated:** `Developer_Onboarding.md` - Removed TLS section, updated to HTTP-only
- **Updated:** `Registry_TLS_Distributed_Build_Guide.md` - Now redirect to HTTP guide

### Impact

- ✅ Multi-arch builds work end-to-end (amd64 + arm64 → manifest merge)
- ✅ Reduced documentation duplication (2 files archived)
- ✅ TLS-related confusion eliminated from developer docs

## [2026-01-13-I] - Infrastructure Repair (Node .157 & Registry)

### Fixed

- **Node Connectivity:** Resolved TCP packet drop issue on node `<NODE_IP>` (codeai-thinkpad-t14s-gen-6) via kernel networking stack reset (reboot).
- **Registry TLS:** Restored trust chain by updating `registry-tls` secret with correct certs from control plane; verified with `curl` and `crictl pull`.
- **Cluster Health:** All 8 nodes confirmed READY; Workloads (`mcp-searxng`, `exo-node`) restarted and pulling images successfully.

### Impact

- ✅ Full cluster capacity restored (all nodes participating in overlay network).
- ✅ Trusted registry pulls enabled for secure operations.

## [2026-01-11-VII] - HTTP Registry + ClusterIP Image Pulls

### Changed
- **Registry configuration** switched from TLS to HTTP-only for simplicity (no certificates needed)
- **Image references** updated to use ClusterIP `registry.registry.svc.cluster.local:5000` for internal pod pulls instead of NodePort
- **Registries.yaml** updated across all nodes to allow HTTP pulls with `tls: {}` config
- **CronJob images** now reference ClusterIP for reliable internal access
- **Documentation** consolidated registry information in AGENTS.md, removed duplication from DX guide

### Impact
- ✅ Pods can reliably pull images internally without external network dependencies
- ✅ Simplified registry setup (no TLS certificate management)
- ✅ Reduced documentation duplication while maintaining single source of truth

## [2026-01-09-VI] - Cluster Stabilization + Exo-Only Inference

### Changed
- **Node baseline DaemonSet** installs missing packages via host chroot (adds `nfs-common`) and uses higher resource limits for apt operations
- **Monitoring stack** consolidated to the `monitoring` Helm release; operator affinity removed to allow scheduling on non-GPU nodes
- **Cleanup CronJob** now uses local registry image `registry.registry.svc.cluster.local:5000/fluxibri/kubectl:v1.31.1` (config-global updated)
- **n8n scheduling** pinned to non-GPU nodes (`fluxibri.ai/gpu-enabled=false`) and labels aligned with the existing selector set
- **Exo-only inference** cleanup: removed Ollama CPU deployment + test script; updated Exo kustomization/docs and app configs to target `exo-api.exo-system:52415`
- **Montage AI** now points to Exo OpenAI-compatible API and drops legacy Ollama env var

### Impact
- ✅ Shared NFS storage mounts reliably (model storage init completes)
- ✅ Monitoring + Prometheus schedule cleanly on non-GPU nodes
- ✅ Single inference endpoint aligned to Exo across active configs

<!-- Truncated for brevity in this file; full changelog previously archived -->
