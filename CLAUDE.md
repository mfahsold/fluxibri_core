# CLAUDE.md

Read [AGENTS.md](AGENTS.md) first. This file only maps Claude-oriented entrypoints onto the canonical runtime contracts.

## Inference entrypoints

```text
claude-local -> Cluster LiteLLM
pi-local -> native workstation llama.cpp
```

- Plain `claude` uses the configured Anthropic account.
- `claude-local` is installed by `scripts/ops/harmonize-claude.sh` and points to the K3s LiteLLM service. Its tiers and availability are dynamic Cluster state.
- `pi-local` is the trusted native Pi path to `127.0.0.1:8080`; it does not use LiteLLM.
- `pi-safe` is the zero-argument, receipt-gated isolated native path. Its runtime is still pending in the current iteration.

Do not describe `claude-local` as native workstation inference or use cluster aliases to test the Pi router.

## Current native status

Contracts, pinned assets, the operator foundation, legacy consolidation, the static local catalog, deterministic router/launcher artifacts, and the Task 5 user-service source contract are implemented. The source contract renders a sanitized runtime environment, installs a committed local/safe catalog pair, and makes `pi-local` fail closed without that pair. It is not evidence of an installed service, model, or accepted host runtime. Host build/model materialization, benchmarks, runtime acceptance, extensions, and safe activation remain pending.

Available non-mutating checks:

```bash
make local-pi-preflight
make local-pi-check
bash scripts/checks/check-local-pi-assets.sh docs
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh
```

`make local-pi-preflight` and `make local-pi-check` are read-only. `make local-pi-install` is an explicit managed-file installation and neither enables nor starts the user service. Direct `bash scripts/ops/local-pi.sh install --enable` is the separate opt-in enable action and still does not start it; `make local-pi-start` and `make local-pi-stop` are separate lifecycle actions. `rollback --apply` only removes provenance-recorded Fluxibri-created enable links and does not restore all installed assets. See the canonical native guide for the complete operator contract.

## Core development commands

```bash
make test-quick
make test
make precommit

make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s health
```

Cluster deployment commands must also use `make -C deploy/k3s ...`.

## Operating rules

- Verify current source and state before editing.
- Use `runtime.lock.json` and profile configuration; do not duplicate moving versions.
- Keep native listeners on loopback and do not introduce cloud fallback.
- Treat `pi-local` host tools as trusted-repository execution.
- Keep `pi-safe` closed without its external private activation receipt.
- Never copy cluster node counts, IPs, endpoints, or workload status out of `CLUSTER_STATE.md`.
- Diagnose root causes, preserve user changes, and provide a tested rollback path.

See [Supported Runtimes](docs/3_reference/Supported_Runtimes.md) and [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md).
