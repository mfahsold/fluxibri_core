---
title: "Local Runtime Consolidation Inventory"
summary: "Executable decisions for consolidating the workstation runtime without changing the K3s cluster runtime."
updated: 2026-08-28
---

# Local Runtime Consolidation Inventory

This inventory separates the native workstation runtime from the K3s cluster
runtime. Task 6 executed only the repository cleanup proven below. No item in
this inventory authorizes a running-container, named-volume, host, or cluster
change.

## Remove in the workstation consolidation

### `deploy/compose/entrypoint-openwebui.sh`

- status: removed
- evidence: no raw or fully resolved Compose manifest referenced this legacy entrypoint before deletion
- replacement: native-workstation
- rollback: restore the file from the consolidation parent commit
- verification: require the path to remain absent and run `bash scripts/checks/check-local-runtime-consolidation.sh`
- cluster-action: none

### `deploy/compose/init-models.py`

- status: removed
- evidence: no raw or fully resolved Compose manifest referenced this legacy initializer before deletion
- replacement: native-workstation
- rollback: restore the file from the consolidation parent commit
- verification: require the path to remain absent and run `bash scripts/checks/check-local-runtime-consolidation.sh`
- cluster-action: none

### Compose volume `n8n-data`

- status: removed
- evidence: the declaration had no service mount in raw or fully resolved Compose configuration
- replacement: none; n8n remains outside the consolidated workstation stack
- rollback: restore the volume declaration from the consolidation parent commit
- verification: require no raw or resolved `n8n-data` Compose volume; no named volume was deleted
- cluster-action: none

## Archived after link proof

### `docs/5_development/Development_Environment_Setup.md`

- status: archived
- evidence: the final pre-move search found no active inbound documentation link outside the inventory and approved implementation plan
- replacement: `docs/7_archive/2026-08-28-Development_Environment_Setup.md`; canonical workstation guidance is maintained by the local runtime documentation set
- rollback: move the byte-identical archived snapshot back to its original path if historical tooling proves to depend on it
- verification: require the live path absent, the archive path present, and Git to detect a history-preserving rename
- cluster-action: none

## Retain for compatibility until smoke migration

### Compose `llama-box` service

- status: retain-compatibility
- evidence: current LiteLLM application routes still target the internal Compose DNS endpoint `llama-box:8080`
- replacement: native-workstation
- rollback: keep the Compose service and its loopback-only host publication as the compatibility fallback
- verification: require exactly `127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}:8080` on the host while preserving internal `llama-box:8080`; migrate application smokes before removal
- cluster-action: none

### `deploy/compose/litellm-config.yaml`

- status: retain-compatibility
- evidence: Compose LiteLLM routes still name the `llama-box` backend
- replacement: native-workstation
- rollback: retain the current route file until migrated smokes pass
- verification: exercise the migrated application smokes against a safe native-host adapter before removal
- cluster-action: none

## Retain

### `deploy/k3s/llama-box/`

- status: retain
- evidence: authoritative K3s inference manifests are independent of workstation consolidation
- replacement: none
- rollback: not applicable; no change is authorized
- verification: keep K3s baseline comparison evidence unchanged
- cluster-action: none

### `images/llama-cpp/Dockerfile*`

- status: retain
- evidence: CUDA, ROCm, RPC, and Vulkan Dockerfiles provide active multi-architecture build inputs
- replacement: none
- rollback: not applicable; no change is authorized
- verification: preserve every tracked `images/llama-cpp/Dockerfile*` path
- cluster-action: none

### `deploy/config/backends.yaml`

- status: retain
- evidence: `pkg/config/config.go` selects this singular-path file as `BACKEND_CONFIG_PATH`
- replacement: none
- rollback: not applicable; no change is authorized
- verification: retain the configured singular path and its consumer
- cluster-action: none

## Defer to a separate cleanup

### `deploy/configs/backends.yaml`

- status: defer-separate-cleanup
- evidence: plural-path duplicate requires consumer and history analysis outside this task
- replacement: undecided
- rollback: leave the file unchanged
- verification: resolve ownership in a dedicated configuration cleanup
- cluster-action: none

### `deploy/config/backends.yaml.example`

- status: defer-separate-cleanup
- evidence: example-file relevance is separate from executable runtime consolidation
- replacement: undecided
- rollback: leave the file unchanged
- verification: compare the example with the retained canonical configuration
- cluster-action: none

### Inconsistent `local_env/llama_env.sh` references

- status: defer-separate-cleanup
- evidence: Makefile and documentation use repository-relative and home-qualified paths inconsistently
- replacement: undecided
- rollback: leave all path references unchanged
- verification: define one canonical generated-environment path in a dedicated cleanup
- cluster-action: none

### `scripts/setup/fluxibri-watchdog.service` and watchdog setup

- status: defer-host-state-proof
- evidence: the unit embeds a host path, but installed host state has not been proven
- replacement: undecided
- rollback: leave watchdog files and host state unchanged
- verification: collect read-only host-state proof before any cleanup decision
- cluster-action: none

## Never touch

### `images/llama-cpp/build`

- status: never-touch-untracked
- evidence: pre-existing user-owned untracked file exists only in the primary checkout
- replacement: none
- rollback: not applicable because this task must never read, alter, remove, or stage it
- verification: exact staging must exclude this path and all unrelated files
- cluster-action: none
