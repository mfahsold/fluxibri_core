---
title: "Local Workstation Inference"
summary: "Canonical contract and implementation status for native Pi plus llama.cpp inference on one workstation"
updated: 2026-08-31
implementation-status: partial
---

# Local Workstation Inference

This page owns the native `native-workstation` runtime contract. It is separate from the Docker Compose application stack and from K3s. The target is a private, host-native Pi coding agent backed by one local llama.cpp router.

## Current implementation status

The repository contains the contracts, pinned assets, idempotent operator foundation, legacy-runtime inventory/consolidation work, static local model catalog, deterministic router/launcher artifacts, and the Task 5 user-service source integration. It does **not** contain evidence that a host has an installed, model-backed, accepted end-to-end inference runtime. A tracked unit template or launcher is source code, not a host deployment claim.

| Capability | Status |
|---|---|
| Design, baseline evidence, pinned Pi/llama.cpp/model metadata | implemented |
| Static profiles and secret-free settings | implemented |
| Operator preflight, inventory, dry-run, provenance, rollback foundation | implemented |
| Compose legacy consolidation | implemented |
| Router/launcher contract | implemented source contract; `pi-local` validates the private runtime file and committed local/safe catalog pair before it reaches systemd or Pi; immediately before and after `systemctl --user start`, it validates managed runtime/unit/launcher identity and the exact typed effective service contract |
| Systemd/runtime source integration: implemented | one-pass rendering, manager-namespace checks, typed D-Bus verification of the effective service contract, and explicit install/enable boundaries; no host installation or runtime acceptance claimed |
| Host installation and runtime acceptance: pending | Host dependency/build/model materialization, unit/Vulkan smoke, and end-to-end acceptance evidence are still required |
| Host dependency install and llama.cpp build | implemented source contract (`install-deps --apply`, `build-llama`) with fake-command coverage; the actual host clone and Vulkan build remain pending operator decisions |
| Model download | pending |
| Benchmarks, profile selection, local extensions, safe-profile activation | pending |

Commands that belong to a pending row must fail explicitly or report `not installed`; documentation does not treat their presence in the operator interface as proof that the runtime works.

## Runtime contract

- The inference listener is loopback-only: `http://127.0.0.1:8080` and OpenAI-compatible `/v1` routes.
- The router admits at most one loaded model and never downloads or autoloads models.
- `integrations/pi/runtime.lock.json` pins Pi, Gondolin, llama.cpp, and the GGUF artifact.
- `config/local/pi-agent.env.example` and `config/local/pi-agent-profiles.json` are the secret-free configuration sources.
- Runtime data, cache, and state use private XDG-derived roots. The installer creates and verifies the canonical cache root as private before it can publish a unit that grants it write access. Generated machine state is never committed.
- The operator mutates only after an explicit mutating subcommand. `preflight`, `status`, `make local-pi-check`, fixture tests, and all dry-runs are read-only. `inventory-legacy` without `--dry-run` is the narrow exception: it creates immutable inventory and sidecar evidence only inside private Fluxibri state, never changes an external autostart. `rollback --dry-run` is also read-only, but requires an existing valid inventory; it never creates one. `inventory-legacy --dry-run` is fully read-only.

The selected Phase-A model is `Qwen3.8-27B-UD-Q4_K_M`. It is a workstation-specific quality choice, not a replacement for the cluster model fleet.

## Context and backend profiles

| Profile | Context | Backend baseline | State |
|---|---:|---|---|
| `stable` | 16,384 | CPU reference, F16 K/V cache | only Phase-A acceptance profile |
| `extended` | 32,768 | inherits stable | disabled and deferred until a separately tested activation contract exists |

Phase A never silently promotes `extended`. CPU correctness is measured first. Vulkan, Flash Attention, and partial GPU-layer offload are accepted only after backend, response, memory, swap, and tool-call checks pass. Quantized V cache is not part of the stable Adreno path; V cache remains F16.

## Operator sequence

The intended lifecycle is:

```text
preflight -> resolve-lock -> install-deps -> build-llama -> download-model
          -> install -> start -> test
```

Run it through `scripts/ops/local-pi.sh`. The source catalog, launcher, user-service integration, and dependency/build contracts are implemented; the actual host dependency install, clone and Vulkan build, model download, and runtime-test stages remain pending operator decisions. The presence of `install` and `start` in the interface is not a claim that a particular host has passed them. Never skip directly to `start` based on documentation alone.

The installed artifacts are derived from these roots when an operator explicitly runs `install`:

| Purpose | Default root |
|---|---|
| Operator input | `${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri` |
| Runtime/model data | `${XDG_DATA_HOME:-$HOME/.local/share}/fluxibri` |
| Source/build/cache | `${XDG_CACHE_HOME:-$HOME/.cache}/fluxibri` |
| Inventory, receipts, reports | `${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri` |

The installer resolves and records canonical absolute roots. The rendered user manager consumes a sanitized runtime environment and must not reinterpret `HOME` or `XDG_*`.

## User-service source contract and operator interface

`infra/systemd/fluxibri-local-llama.service.in` is a source template for a
systemd **user** service, not a declaration that the unit is loaded on the
current machine. The installer renders it once, validates the temporary unit
against the live user-manager namespace before publication, and verifies the
effective loaded contract after `daemon-reload`. The unit binds only the
canonical data and state roots read-only and the private cache root read-write.
Its `EnvironmentFile=` is the generated private runtime file, never the broader
operator configuration file.

The pre-publication check rejects a user-manager search path that cannot resolve
the bounded unit location, a foreign fragment, or any drop-in. After reload,
the implementation checks the loaded fragment identity and uses typed
`org.freedesktop.systemd1.Service` D-Bus values—not display-string
containment—to compare the exact `ExecStart` argv, environment-file and path
arrays, restart/termination/resource limits, hardening flags, resolved
`@mount` deny list, output settings, and `PrivateDevices=no`. That proves the
manager accepted this source contract; it does not prove that Vulkan/DRM or the
model works on this host.

The generated runtime file is regular, user-owned, mode `0600`, and contains
only the exact sorted launcher allowlist. `pi-local` does not source it or
inherit `FLUXIBRI_LOCAL_*` values from the caller. It parses and validates that
file, then validates both installed `models.json` targets, their private owner
ledgers, the private committed-pair marker, and the absence of a prepared pair.
The verified committed local/safe catalog pair is required before pi-local starts the service or Pi.
Immediately before `systemctl --user start`, and again before Pi is invoked
after that start, `pi-local` validates the owner ledgers for the runtime file,
rendered unit, and llama launcher. It requires a manager `UnitPath` containing
the bounded unit parent, `LoadState=loaded`, the exact bounded `FragmentPath`,
and no `DropInPaths`; then it compares the typed D-Bus effective contract: exact
`ExecStart` argv, `EnvironmentFiles`, read-only/read-write path arrays, service
lifecycle/resource limits, hardening values, resolved `@mount` deny list,
output, and `PrivateDevices=no`. Any mismatch fails before Pi is invoked. The
two observations deliberately do not claim atomicity against a malicious
same-UID user-manager mutation. This is a source-level fail-closed gate; it
does not by itself prove that the model, llama.cpp, Vulkan/DRM access, or the
unit has passed host acceptance.

The catalog pair is first assembled and validated in a private staging
directory; the final `prepared` state appears only after that directory is
published create-exclusively. If the final `prepared` state exists, an
interrupted or contested publication remains sealed rather than being silently
discarded. A retry may use it only while the tracked catalog bytes and ownership
evidence still match its journal. A changed `integrations/pi/models.json` also
fails closed when a committed marker already exists: the installer does not
silently replace the installed catalog pair. Controlled catalog upgrade/recovery
is future work; automatic cleanup or re-staging without recovery evidence is
deliberately not implemented.

The supported Make surface deliberately keeps lifecycle decisions separate:

| Target | Effect |
|---|---|
| `make local-pi-preflight` | Read-only prerequisite report. |
| `make local-pi-check` | Read-only aggregate of syntax checks, static contract checks, and fake-host fixtures. |
| `make local-pi-install` | Explicitly installs the tracked managed assets; it does **not** enable, start, restart, or read/change linger for the user service. |
| `make local-pi-start` | Explicitly starts `fluxibri-local-llama` through the user manager. |
| `make local-pi-stop` | Explicitly stops that user service. |
| `make local-pi-status` | Emits the read-only JSON status form. Calling `scripts/ops/local-pi.sh status --json` is the compatible explicit form. |
| `make local-pi-benchmark` / `make local-pi-test` | Delegate to their declared runtime stages, which remain unavailable until their acceptance work is implemented. |
| `make verify-local` | Small, trusted local standard path (SOTA): `test-unit` → `test-contract-native` → `check-compose` → `check-k8s-offline` → `check-docs` → `check-hygiene` (fail-fast, no network, no `docker up`/`kubectl apply`). Writes `mkdocs` only to `/tmp/fluxibri-verify-docs`, never to the sealed baseline root. |
| `make test-unit` | Deterministic Go unit lane (`CGO_ENABLED=0`, curated `pkg/...` + `products/energy-scheduler/...`, no Docker/K8s). |
| `make test-dev-changed` | Fast feedback alias for the stamp-based changed-packages gate (`test-quick` with `QUICKSTART_TEST_MODE=changed`). |
| `make check-compose` | Offline render `docker compose config --quiet` (fail-closed if `docker` missing). |
| `make check-k8s-offline` | Offline `make -C deploy/k3s validate` (no cluster contact). |
| `make check-docs` | `mkdocs build --strict --site-dir /tmp/fluxibri-verify-docs` + `check-local-pi-assets.sh docs`. |
| `make check-hygiene` | `git diff --check` + `check-local-runtime-consolidation` + `go vet` + `check-prereqs` (+ offline `audit_gdpr` skip when no cluster). |
| `make acceptance-cluster` / `make acceptance-native-hardware` | Explicit opt-in acceptance lanes; require `ACCEPTANCE=1` (and `STATE_ROOT` for hardware) and fail closed otherwise. No `|| true`. |

`bash scripts/ops/local-pi.sh install --enable` is a separate opt-in from
`make local-pi-install`: it may enable the user unit but never starts or
restarts it, uses no `--now`, and neither reads nor changes linger. This source interface
does not authorize an unreviewed host mutation; complete preflight and the
pending host dependency/build/model work first.

## Agent paths and trust boundary

### `pi-local`

`pi-local` is the trusted workstation path. Pi and its built-in file and shell tools execute on the host, so use it only in repositories you trust. Its tracked launcher validates the generated private runtime environment and committed local/safe catalog pair, then the three managed runtime/unit/launcher ledgers and full typed effective service contract immediately before and after it starts the owned loopback service. It does not invoke Pi when either observation differs, but that two-step check is not an atomic defense against a malicious same-UID manager mutation. It then verifies the owned router, converges it to the pinned local model, removes its own `--` separator, and appends the forced offline provider/model arguments last. The gate must be installed with the source assets before it can succeed; source presence is not a runtime claim.

### `pi-safe`

`pi-safe` is the isolated path for untrusted projects. Its tracked Phase-A launcher accepts zero arguments only and remains fail closed without invoking Pi until Gondolin, the ARM64 guest, escape tests, and an external private operator activation receipt all match. Receipt and report each have to be exactly one JSON object with semantically valid UTC RFC3339 timestamps; an inconclusive release-tree traversal is rejected. A release cannot authorize itself. The safe runtime remains pending at this checkpoint.

## Network and data semantics

Model inference, Pi sessions, indexes, and memories remain local by default. The router never binds to a LAN address. Router lifecycle calls explicitly bypass inherited proxies, and `PI_OFFLINE=1` prevents Pi catalog network access during normal operation.

Local-first is not a claim that every optional workflow is offline. Web search is controlled egress: it occurs only after an explicit tool invocation, uses the configured local search boundary, and must identify outbound dependencies. `pi-safe` starts with browser, audio, and unrestricted network extensions disabled.

## Status, tests, and rollback

- Bare `status` emits JSON and `status --json` is a compatible spelling; both distinguish router, model, Pi, safe-profile, and legacy state. Absence is not success.
- `test` must prove cold router start, exact model identity, context size, inference, tool calls, resource bounds, and no cloud fallback before runtime verification can be recorded.
- `inventory-legacy` captures immutable, content-addressed pre-existing startup state before retirement.
- `rollback --dry-run` is read-only but requires the valid immutable `inventory-legacy` snapshot first; it previews exact managed targets and origin evidence. Rollback --apply removes only recorded Fluxibri-created enable links; full asset restoration remains deferred. It preserves pre-existing user enablement, never stops or starts the service, never issues a blanket `systemctl --user disable`, does not delete model data, and refuses to guess about concurrent foreign changes.

## Related sources

- [Supported runtimes](Supported_Runtimes.md)
- [Pinned Pi assets](../../integrations/pi/README.md)
- [Local application stack](../../deploy/compose/README.md)
- [Local runtime consolidation inventory](Local_Runtime_Consolidation_Inventory.md)
- [Dynamic cluster state](../../deploy/k3s/CLUSTER_STATE.md)
- [Implementation plan](../superpowers/plans/2026-08-28-t14s-local-pi-core.md)
