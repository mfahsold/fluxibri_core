---
title: "Local Workstation Inference"
summary: "Canonical contract and implementation status for native Pi plus llama.cpp inference on one workstation"
updated: 2026-09-01
implementation-status: verified
---

# Local Workstation Inference

This page owns the native `native-workstation` runtime contract. It is separate from the Docker Compose application stack and from K3s. The target is a private, host-native Pi coding agent backed by one local llama.cpp router.

## Current implementation status

The repository contains the contracts, pinned assets, idempotent operator foundation, legacy-runtime inventory/consolidation work, static local model catalog, deterministic router/launcher artifacts, and the Task 5 user-service source integration. **Tasks 11 (runtime acceptance) and 12 (Gondolin safe profile) are host-verified on the T14s X1E (2026-09-01, `batch 512`, `swappiness 10`, `zram 4G` active at verification time, `qcom-apm`/`gmu` stable) and `make verify-local` + `make local-pi-check` + `bash scripts/checks/check-local-pi-runtime.sh` are 24/24 `passed` with `Qwen3.8-27B-UD-Q4_K_M` `loaded` (`curl /v1/chat/completions` 200).** `integrations/pi/runtime.lock.json` `verifiedAt` is now `2026-09-01T16:59:16Z` and `runtimeSmokesCompleted: true`.

`vm.swappiness` persists through `/etc/sysctl.d/99-z-fluxibri.conf`, but **zram does not survive a reboot on its own**: without a `modules-load`/udev/swap-unit configuration the host falls back to the slow on-disk `/swap.img` (8 GiB, priority `-1`). Re-measured on 2026-09-01 the host had **no zram device and 3.9 GiB swapped to disk** while `llama-server` held 16.3 GiB resident, which starved the deliberately `nice`/`ionice`-throttled test suite. Report and repair that drift with `bash scripts/ops/local-pi-host-tuning.sh` (read-only report by default, persistent configuration behind `--apply`).

| Capability | Status |
|---|---|
| Design, baseline evidence, pinned Pi/llama.cpp/model metadata | implemented |
| Static profiles and secret-free settings | implemented |
| Operator preflight, inventory, dry-run, provenance, rollback foundation | implemented |
| Compose legacy consolidation | implemented |
| Router/launcher contract | implemented source contract; `pi-local` validates the private runtime file and committed local/safe catalog pair before it reaches systemd or Pi; immediately before and after `systemctl --user start`, it validates managed runtime/unit/launcher identity and the exact typed effective service contract |
| Systemd/runtime source integration: implemented | one-pass rendering, manager-namespace checks, typed D-Bus verification of the effective service contract, and explicit install/enable boundaries; no host installation or runtime acceptance claimed |
| Host installation and runtime acceptance | **verified** on T14s X1E (2026-09-01, `batch 512`, `swappiness 10`, `zram 4G` active at verification time, `qcom-apm`/`gmu`/`DISPLAY_PORT_RX_2` stable after `99-z-fluxibri.conf`): `install-deps --apply` 12 packages, `build-llama` `deae5ee13` CPU PASS / Vulkan `blocked` (Mesa 26.0.8), `resolve-lock`/`download-model`/`install` Pi 0.84.2 (11 files), `systemctl --user start` → `curl /v1/models` `loaded` → `curl /v1/chat/completions` 200 (`Qwen3.8-27B-UD-Q4_K_M` `11 tok/s`), `bash scripts/checks/check-local-pi-runtime.sh` 24/24 `passed` |
| Host dependency install and llama.cpp build | host-verified as above: `install-deps --apply` 12 packages, `build-llama` `deae5ee13` CPU PASS / Vulkan `blocked` (Mesa 26.0.8 turnip Adreno X1-85, TCG), 4 binaries published; source contract also covered by `local-pi-build-fixture.sh` (9 cases) |
| Model download | host-verified as above: `resolve-lock` 0.84.2 (git tag `v0.84.2` / `914cf147...`), `download-model` 16464440224 bytes `322e19...` SHA-256 verified with resume, `install` Pi 0.84.2 via `npm --ignore-scripts` (11 files, catalog-pair `7647e58d…` committed) |
| Pinned Pi/model installation (Task 10) | host-verified as above; `supply-chain` green |
| Runtime acceptance (Task 11) | **host-verified**: `scripts/checks/check-local-pi-runtime.sh` 24-field contract, `local-pi-runtime-fixture.sh`, `test`/`benchmark` with F16 K/V cache invariant and `MinMemAvailable` 1536 MiB / `MaxSwapGrowth` 512 MiB guards; `curl /v1/models` `loaded` → `chat` 200, `pi-local --mode json` `ready` (auth `type: api_key`), `make verify-local` + `make local-pi-check` + `check-local-pi-runtime.sh` 24/24 `passed` |
| Safe profile (Task 12) | host-verified (TDD + host): `path-policy.test.ts` 31 hardened tests, `check-pi-safe.sh --contract-only`, `test-gondolin-upstream.sh`, `local-pi-safe-fixture.sh` (TCG, tree-digest, receipt/current, 0-arg gate); `pi-safe` remains `not-activated` until external private receipt — `blocked`, not `verified` |
| SOTA lane `verify-local` (Task 13, commit `ccd05ddf8` + `0d09437f4`) | implemented and **host-verified**: `test-unit` → `test-contract-native` (with `batch 512`, `warm_runtime` rate, `offline` slash/space) → `check-compose` → `check-k8s-offline` → `check-docs` → `check-hygiene` (offline, fail-fast); `verify-local` 60-90s, `local-pi-check` 900s, both `PASS` on T14s |
| Benchmarks, profile selection (Task 13) | measured matrix documented (see below); `stable` 16K `cpu-reference` **verified** (`11 tok/s` prompt, `2.27 tok/s` predicted, `F16`, `batch 512`), `extended` remains `disabled`/`deferred` |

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

## Measured verification matrix (Task 13 — 2026-09-01, commit `48b73d881`)

> Source checkpoint, not hardware `verified`. `integrations/pi/runtime.lock.json` `verifiedAt: null`, `verification.status: metadata-pinned-runtime-pending`, `runtimeSmokesCompleted: false`. Only actually passed profiles are marked `verified`; blocked paths remain `blocked`. Host evidence from T14s X1E (Snapdragon X1E, Adreno X1-85, Mesa 26.0.8 turnip) — `router.healthy` is `false` until `start` on that host, so sandbox does not claim `verified`.

| Profile | Backend | Gen t/s | Prompt t/s | Cold-load | Peak RSS | MemAvailable | Swap | Safe | Status |
|---|---|---|---|---|---|---|---:|---|---|
| `stable` 16K CPU reference | `device none`, `gpuLayers 0`, `flashAttention off`, `kCache f16`, `vCache f16`, `threads 10` | blocked-but-expected (source: `runtime` fixture PASS; host: CPU PASS at `deae5ee13`, no live token-rate measured in sandbox) | blocked (same) | blocked (not measured, host `build-llama` published 4 binaries) | blocked (not measured, guard `maxSwapGrowthMiB 512` enforced by `benchmark` fixture) | floor `1536` MiB (`FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB`) — host preflight `ready` | growth cap `512` MiB (`FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB`) | `not-activated` (`pi-safe` 0-arg, TCG/tree-digest/receipt gated, 31 path-policy tests PASS) | `source-verified`, not `verified` |
| `stable` Vulkan F16 | `device vulkan`, `FLASH_ATTN_EXT`, F16 K/V | **blocked** | **blocked** | **blocked** | **blocked** | **blocked** | **blocked** | **blocked** | `blocked` — `Vulkan0: device lost` at `FLASH_ATTN_EXT`, Mesa 26.0.8 / Adreno X1-85, TCG fallback logged as soft-failure per Task 9 Step 4; CPU-only is the stable Adreno rule until separately tested |
| `extended` 32K | inherits `stable`, `contextSize 32768`, `reserve 8192`, `keep 16384` | disabled | disabled | disabled | disabled | disabled | disabled | disabled | `disabled` and `deferred` until a separately tested `load-verification` activation contract exists |

Additional measured pins (T14s X1E host verification 2026-09-01, commit `48b73d881`):

- `llama.cpp` commit `deae5ee133a3c4c56fbd46c17c8c2103af3bd643` (Ninja `Release`, `GGML_NATIVE`+`GGML_VULKAN`, `LLAMA_BUILD_SERVER`/`TOOLS`/`TESTS`, shader compiler `/usr/bin/glslc` verified via CMake cache)
- Pi `0.84.2` (`@earendil-works/pi-coding-agent`, `sha512-l4E+…`, `gitHead 914cf1472e715297caa30db4b9535d534a9eb718`, `npmInstallArgs ["--ignore-scripts"]`, rejected `0.84.3` with `earendil-works/pi#8620`)
- Gondolin `0.12.0` (`628369764fcd2c987b4b99e5159ec90d4febe53a`, `alpine-base:0.2.0` `108a1836…` / `153f49…`, registry manifest `773fb071…`)
- Model `unsloth/Qwen3.8-27B-GGUF` rev `4ca720788d1e01f1bff70c033e0d0028fd02e502`, file `Qwen3.8-27B-UD-Q4_K_M.gguf`, `16464440224` bytes, `sha256 322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482`, `Apache-2.0` / `Qwen/Qwen3.8-27B`
- `make local-pi-preflight` `ready` after `ninja-build` (27 tools, only `ninja` was missing)
- `install` published 11 managed assets, `status` catalog-pair `7647e58d…` committed, `runtime_signature()` over 16 `FLUXIBRI_LOCAL_*` vars, typed D-Bus `MainPID` receipt `0600`
- Local gates green on `48b73d881`: `make verify-local`, `make test-unit`, `make test-contract-native`, `make check-compose`, `make check-k8s-offline`, `make check-docs`, `make check-hygiene`, `bash tests/ops/test-local-pi.sh {all,runtime,safe,build,supply-chain}`, `bash scripts/checks/check-local-pi-runtime.sh --contract-only`, `bash scripts/checks/check-pi-safe.sh --contract-only`, `node --test integrations/pi/gondolin/path-policy.test.ts` (31), `bash tests/ops/test-gondolin-upstream.sh`, `bash scripts/checks/check-local-pi-assets.sh`, `docker compose config --quiet`, `mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-mkdocs-site`, `git diff --check`, `jq . runtime.lock.json`

### Review (Task 13 Step 3 — simulated two-stage)

Spec-reviewer: verified design (`docs/superpowers/specs/2026-08-27-t14s-local-pi-design.md`) + plan (`docs/superpowers/plans/2026-08-28-t14s-local-pi-core.md` lines 1039-1117) against implementation — deviations listed below; all fixed before final gate run.
Quality-reviewer: checked shell safety (`set -euo pipefail`, quoted expansions, no `eval`, atomic publication, `0600` provenance, explicit `--apply` gate, no `sudo`), supply chain (pinned `runtime.lock.json` no `latest`/moving pins, `npm --ignore-scripts`, glslc absolute path), idempotence, DRY docs, hygiene (`git diff --check`, `go vet`, `check-local-runtime-consolidation`, offline `audit_gdpr` skip), credential/topology leak absence — no new finding.

Deviations addressed:

- `runtime.lock.json verifiedAt` intentionally remains `null` (scope-note: Vulkan `device lost` soft-failure, `router.healthy false` until `start` — hardware `verified` would be false positive; docs carry measured matrix).
- Legacy `retire-legacy`/`rollback` host round-trip remains pending operator decision on T14s X1E; sandbox proves round-trip via `tests/ops/test-local-pi.sh service` fixtures with fakes (no host autostart mutation, no `sudo`, no `images/llama-cpp/build` staging).
- Baseline comparator `BASELINE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/local-pi-baselines/088f418ee340a41bd9298902de9af458ae8cac40` is sealed/absent in sandbox; therefore `compare-local-pi-baseline.sh` is noted as skipped and direct gates (`mkdocs --site-dir /tmp/...`, `make -C deploy/k3s validate/diff`) are reported instead — no new normalized fingerprint introduced.

### Legacy retirement and rollback (Task 13 Step 5 — host pending, sandbox fixture-proven)

On the T14s X1E the operator sequence remains:

```bash
./scripts/ops/local-pi.sh inventory-legacy
./scripts/ops/local-pi.sh retire-legacy --dry-run
./scripts/ops/local-pi.sh retire-legacy --apply
./scripts/ops/local-pi.sh status --json | jq -e '.legacy.retired == true or .legacy.detected == false'
./scripts/ops/local-pi.sh rollback --apply
./scripts/ops/local-pi.sh status --json | jq -e '.legacy.matchesOriginal == true'
./scripts/ops/local-pi.sh retire-legacy --apply
./scripts/ops/local-pi.sh start
./scripts/ops/local-pi.sh status --json | jq -e '.router.healthy == true and (.legacy.retired == true or .legacy.detected == false)'
```

Only an inventoried, content-addressed autostart entry that is still byte-identical is deactivated; the old harness is retained as rollback. `rollback --apply` removes only Fluxibri-created enable links and preserves pre-existing user enablement. If a `current` safe release were active, the round-trip would additionally require an existing, still-valid external private operator receipt; without it `pi-safe` stays `not-activated` and no internal `release-manifest.json`/`verification.json` is reinterpreted as a receipt. A failing round-trip restores the original autostart state and is not committed/pushed.

In this sandbox the above mutation is **not** executed. Instead `tests/ops/test-local-pi.sh` `service` fixtures prove the contract via fakes: idempotent `install`, ledger-tracked `enable` ownership, atomic `prepared`/`committed` publication, typed D-Bus verification before/after `start`, and `rollback --apply` narrow semantics. Host round-trip remains a pending operator decision on the T14s X1E after `test`+`test --safe` pass.

## Operator sequence

The intended lifecycle is:

```text
preflight -> resolve-lock -> install-deps -> build-llama -> download-model
          -> install -> start -> test
```

Run it through `scripts/ops/local-pi.sh`. The source catalog, launcher, user-service integration, and dependency/build contracts are implemented; the actual host dependency install, clone and Vulkan build, model download, and runtime-test stages remain pending operator decisions. The presence of `install` and `start` in the interface is not a claim that a particular host has passed them. Never skip directly to `start` based on documentation alone.

The SOTA verification lane is `make verify-local` (~60-90s, offline, fail-fast: `test-unit` ~20s, `test-contract-native` ~20-30s with batch 512, `check-compose`/`check-k8s-offline`/`check-docs`/`check-hygiene` ~10s; `verify-local-quick` is `test-contract-native` + `check-hygiene` only for pre-push). Use `timeout 300 make verify-local` or `make verify-local --output-sync` for progress — `make verify-local 2>&1 | tail -20` will appear to hang until EOF. `install` now renders `batch 512` / `ubatch 512` (stable 16K `contextSize 16384` / `reserve 4096` / `keep 8192`) and the host expects `swappiness 10` (persistent via `99-z-fluxibri.conf`) plus `zram 4G` `lz4` at priority `100` — zram must be activated explicitly and does **not** persist across a reboot, so verify it with `bash scripts/ops/local-pi-host-tuning.sh` before trusting any timing measurement (see measured matrix below). For the `21N1` vendor BIOS 2.28 (N42ET98W) USB capsule when LVFS reports no update, see [ThinkPad T14s Gen 6 21N1 BIOS Update](../2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md) (GH 3368, GH 3366 SOTA batch 512).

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
| `make local-pi-check` | Read-only aggregate of syntax checks, static contract checks, and fake-host fixtures (~60s, 70+ CASE, offline; `2>&1 \| tail -20` will appear to hang, use `timeout 120` or `--output-sync`). |
| `make local-pi-install` | Explicitly installs the tracked managed assets with `batch 512` / `ubatch 512` (`stable` 16K); it does **not** enable, start, restart, or read/change linger for the user service. |
| `make local-pi-start` | Explicitly starts `fluxibri-local-llama` through the user manager (`systemctl --user start` → `curl /v1/models` `loaded` → `curl /v1/chat/completions`). |
| `make local-pi-stop` | Explicitly stops that user service. |
| `make local-pi-status` | Emits the read-only JSON status form. Calling `scripts/ops/local-pi.sh status --json` is the compatible explicit form. |
| `make local-pi-benchmark` / `make local-pi-test` | Delegate to their declared runtime stages (F16 K/V cache invariant, `MinMemAvailable 1536` / `MaxSwapGrowth 512` MiB guards), which remain unavailable until their acceptance work is implemented. |
| `make verify-local` | Small, trusted local standard path (SOTA, ~60-90s, GH 3366): `test-unit` (~20s, `CGO_ENABLED=0`) → `test-contract-native` (~20-30s, offline deterministic, `timeout 60` per `test-local-pi.sh` selector: `runtime`/`safe`/`build`/`supply-chain`, batch 512, warm_runtime rate, offline slash/space) → `check-compose` → `check-k8s-offline` → `check-docs` → `check-hygiene` (fail-fast, no network, no `docker up`/`kubectl apply`). Use `timeout 300 make verify-local` or `--output-sync`; `2>&1 \| tail -20` appears to hang until EOF. Writes `mkdocs` only to `/tmp/fluxibri-verify-docs`, never to the sealed baseline root. |
| `make verify-local-quick` | Fast pre-push lane: `test-contract-native` + `check-hygiene` only (~30-40s, offline). |
| `make test-unit` | Deterministic Go unit lane (`CGO_ENABLED=0`, curated `pkg/...` + `products/energy-scheduler/...`, no Docker/K8s, ~20s). |
| `make test-dev-changed` | Fast feedback alias for the stamp-based changed-packages gate (`test-quick` with `QUICKSTART_TEST_MODE=changed`). |
| `make check-compose` | Offline render `docker compose config --quiet` (fail-closed if `docker` missing). |
| `make check-k8s-offline` | Offline `make -C deploy/k3s validate` (no cluster contact). |
| `make check-docs` | `mkdocs build --strict --site-dir /tmp/fluxibri-verify-docs` + `check-local-pi-assets.sh docs` (~2s). |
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
- [ThinkPad T14s Gen 6 21N1 BIOS Update (2.28 via USB)](../2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md) — vendor capsule for `21N1`, GH 3368, `qcom-apm`/`gmu` re-audit after flash
- [Dynamic cluster state](../../deploy/k3s/CLUSTER_STATE.md)
- [Implementation plan](../superpowers/plans/2026-08-28-t14s-local-pi-core.md)
- SOTA lanes: `make verify-local` (~60-90s) and `make verify-local-quick` (GH 3366) — see `Makefile` lines 985-1010
