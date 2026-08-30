---
title: "Local Workstation Inference"
summary: "Canonical contract and implementation status for native Pi plus llama.cpp inference on one workstation"
updated: 2026-08-30
implementation-status: partial
---

# Local Workstation Inference

This page owns the native `native-workstation` runtime contract. It is separate from the Docker Compose application stack and from K3s. The target is a private, host-native Pi coding agent backed by one local llama.cpp router.

## Current implementation status

The feature branch contains the contracts, pinned assets, the idempotent operator foundation, and the legacy-runtime inventory/consolidation work. It does **not** yet contain a runnable end-to-end inference installation.

| Capability | Status |
|---|---|
| Design, baseline evidence, pinned Pi/llama.cpp/model metadata | implemented |
| Static profiles and secret-free settings | implemented |
| Operator preflight, inventory, dry-run, provenance, rollback foundation | implemented |
| Compose legacy consolidation | implemented |
| Router/launcher: pending | Task 4 |
| Systemd/runtime installation: pending | Tasks 5 and 9 |
| Host dependency install, llama.cpp build, model download | pending |
| Benchmarks, profile selection, local extensions, safe-profile activation | pending |

Commands that belong to a pending row must fail explicitly or report `not installed`; documentation does not treat their presence in the operator interface as proof that the runtime works.

## Runtime contract

- The inference listener is loopback-only: `http://127.0.0.1:8080` and OpenAI-compatible `/v1` routes.
- The router admits at most one loaded model and never downloads or autoloads models.
- `integrations/pi/runtime.lock.json` pins Pi, Gondolin, llama.cpp, and the GGUF artifact.
- `config/local/pi-agent.env.example` and `config/local/pi-agent-profiles.json` are the secret-free configuration sources.
- Runtime data, cache, and state use private XDG-derived roots. Generated machine state is never committed.
- The operator mutates only after an explicit mutating subcommand. `preflight`, `status`, tests, and all dry-runs are read-only. `inventory-legacy` is the narrow exception: it creates immutable inventory and sidecar evidence only inside private Fluxibri state, never changes an external autostart. `inventory-legacy --dry-run` is fully read-only.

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

Run it through `scripts/ops/local-pi.sh`. At this checkpoint only the operator foundation is implemented; launcher, service, dependency, build, download, and runtime-test stages remain pending. Never skip directly to `start` based on documentation alone.

The future installed artifacts are derived from these roots:

| Purpose | Default root |
|---|---|
| Operator input | `${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri` |
| Runtime/model data | `${XDG_DATA_HOME:-$HOME/.local/share}/fluxibri` |
| Source/build/cache | `${XDG_CACHE_HOME:-$HOME/.cache}/fluxibri` |
| Inventory, receipts, reports | `${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri` |

The installer resolves and records canonical absolute roots. The future user manager consumes a sanitized runtime environment and must not reinterpret `HOME` or `XDG_*`.

## Agent paths and trust boundary

### `pi-local`

`pi-local` is the trusted workstation path. Pi and its built-in file and shell tools execute on the host, so use it only in repositories you trust. It will force the pinned local provider/model and offline catalog after any permitted user arguments. The launcher is pending at this checkpoint.

### `pi-safe`

`pi-safe` is the isolated path for untrusted projects. Phase A accepts zero arguments and must fail closed until Gondolin, the ARM64 guest, escape tests, and an external private operator activation receipt all match. A release cannot authorize itself. The launcher and safe runtime are pending at this checkpoint.

## Network and data semantics

Model inference, Pi sessions, indexes, and memories remain local by default. The router never binds to a LAN address. `PI_OFFLINE=1` prevents Pi catalog network access during normal operation.

Local-first is not a claim that every optional workflow is offline. Web search is controlled egress: it occurs only after an explicit tool invocation, uses the configured local search boundary, and must identify outbound dependencies. `pi-safe` starts with browser, audio, and unrestricted network extensions disabled.

## Status, tests, and rollback

- `status --json` distinguishes router, model, Pi, safe-profile, and legacy state; absence is not success.
- `test` must prove cold router start, exact model identity, context size, inference, tool calls, resource bounds, and no cloud fallback before runtime verification can be recorded.
- `inventory-legacy` captures immutable, content-addressed pre-existing startup state before retirement.
- `rollback --dry-run` previews exact managed targets. Rollback restores only owner-ledger-backed files and the captured prior enablement state; it never guesses, deletes model data, or rewrites concurrent foreign changes.

## Related sources

- [Supported runtimes](Supported_Runtimes.md)
- [Pinned Pi assets](../../integrations/pi/README.md)
- [Local application stack](../../deploy/compose/README.md)
- [Local runtime consolidation inventory](Local_Runtime_Consolidation_Inventory.md)
- [Dynamic cluster state](../../deploy/k3s/CLUSTER_STATE.md)
- [Implementation plan](../superpowers/plans/2026-08-28-t14s-local-pi-core.md)
