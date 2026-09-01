---
title: "Fluxibri Developer Quickstart"
summary: "Outcome-first onboarding for native workstation, local application, and K3s profiles"
updated: 2026-09-01
---

# Fluxibri Developer Quickstart

Start by choosing the runtime profile that owns your task. Do not boot the whole platform for a one-machine agent workflow, and do not use a laptop runtime as a substitute for K3s operations.

## 1. Choose a profile

| Goal | Profile | Canonical guide |
|---|---|---|
| Develop with a private Pi coding agent | `native-workstation` | [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md) |
| Develop Open WebUI/LiteLLM/Cognee integration locally | `compose-apps` | [Compose README](deploy/compose/README.md) |
| Develop or operate shared fleet services | `cluster-k3s` | [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) |

## Prerequisites

All profiles require Git, Bash, `curl`, and `jq`. Verify only the tools needed for the chosen profile:

| Profile/work | Required checks |
|---|---|
| Repository and native contract work | `git --version`, `bash --version`, `curl --version`, `jq --version` |
| Compose applications | `docker --version`, `docker compose version` |
| Multi-architecture builds | `docker buildx version` |
| K3s operations | `kubectl version --client`, `kubectl config current-context`, `kubectl cluster-info` |

For K3s, a reachable cluster and an explicitly selected kubeconfig/context are prerequisites. A successful client-version check alone does not authorize a mutation. Install host dependencies through the operating system's supported package source; do not paste moving download URLs into project configuration.

## 2. Clone and inspect

```bash
git clone <approved-fluxibri-core-url>
cd fluxibri_core
git status --short
```

Read [AGENTS.md](AGENTS.md), [Supported Runtimes](docs/3_reference/Supported_Runtimes.md), and the profile guide before installing anything.

## Native workstation: current checkpoint

The current repository checkpoint implements contracts, pinned assets, the local operator foundation, legacy-runtime inventory/consolidation, the static local catalog, deterministic router/launcher artifacts, and the Task 5 user-service source contract. The source contract contains the rendered service template, sanitized runtime environment, transactional local/safe catalog pair, and `pi-local` fail-closed gate. It does not prove that this checkout's host has installed a service, materialized a model, or accepted a runnable router. Dependency installation, llama.cpp build, model download, runtime acceptance, benchmarks, extensions, and safe activation remain pending.

Run the available read-only source-contract checks before considering a host mutation:

```bash
make local-pi-preflight
make local-pi-check
bash scripts/checks/check-local-pi-assets.sh docs
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh
```

The target lifecycle is:

```text
preflight -> resolve-lock -> install-deps -> build-llama -> download-model
          -> install -> start -> test
```

That sequence describes the design, not a claim of host acceptance. The service integration is available as an explicit source-managed operation, but dependency/build/download and runtime-test stages remain pending. `pi-local` runs trusted host tools only after its generated private runtime file and committed local/safe catalog pair validate; `pi-safe` still requires a separately verified Gondolin receipt and zero user arguments.

### Native operator surface

The Make targets intentionally map one-to-one to the operator verbs:

| Target | Contract |
|---|---|
| `make local-pi-preflight` | Read-only prerequisite report. |
| `make local-pi-check` | Read-only syntax, static-contract, and fake-host fixture aggregate; it does not install or start a real service. |
| `make local-pi-install` | Explicitly publishes managed native assets, but neither enables nor starts the user service. |
| `make local-pi-start` / `make local-pi-stop` | Separate explicit `systemctl --user` lifecycle actions. |
| `make local-pi-status` | Read-only bare JSON status. Direct `status --json` remains a compatible spelling. |
| `make local-pi-benchmark` / `make local-pi-test` | Delegate to their explicit runtime stages, which are not yet installed or accepted. |

`bash scripts/ops/local-pi.sh install --enable` is the supported explicit Fluxibri enable path; it still does not start or restart the service. `rollback --apply` is not a full uninstall or restoration command: it removes only recorded, still-identical Fluxibri-created enable links and preserves user enablement that already existed before Fluxibri acted. Use the [canonical native guide](docs/3_reference/Local_Workstation_Inference.md) for prerequisites and failure boundaries.

Native configuration is secret-free and versioned under `config/local/` and `integrations/pi/`. Machine data is derived from private XDG config/data/cache/state roots outside Git.

## Local applications with Compose

Start the lean core first:

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose ps
```

Opt into only what you need:

```bash
docker compose --profile ui up -d open-webui
docker compose --profile cognee up -d
```

The `ui` profile provides Open WebUI and built-in document RAG through the health-gated default embedding server. The local `cognee` profile is backend-only and does not register web search or persistent memory in the UI; use the accepted Cluster path for those end-user capabilities. Read `deploy/compose/README.md` for environment and lifecycle commands.

## K3s cluster

Topology changes. Read [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) instead of relying on copied node counts, addresses, models, or health claims.

Inspect the active context, then validate and review the diff before the explicit apply gate:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating: it calls `reconcile_cluster_baseline.sh --apply`. Run it only after context, current-state, validation, and diff review. Cluster deployments are scoped to the K3s Makefile:

```bash
make -C deploy/k3s deploy-core
make -C deploy/k3s deploy-llama-box
make -C deploy/k3s deploy-cognee
```

Never invent root aliases for these targets. Verify kube-context and the diff before mutations.

## Distributed Buildx (Cluster Build Pool)

Distributed multi-architecture builds are optional and independent of runtime selection. Each participating builder needs a reachable SSH endpoint, a running Docker daemon, and an approved non-root Docker user. Preview the current topology in `deploy/k3s/CLUSTER_STATE.md`, then let the versioned setup script resolve configured nodes:

```bash
bash scripts/setup-distributed-buildkit.sh
docker buildx inspect fluxibri --bootstrap
```

The script creates or refreshes Docker contexts and the `fluxibri` builder; it is therefore mutating local Docker state. `make dev-setup` wraps the same repository-owned setup, while `make dev-check` verifies the resulting builder and registry access. Do not copy node IPs from old output into scripts.

## Agent commands

```text
claude              -> configured Anthropic account
claude-local        -> Cluster LiteLLM
pi-local            -> native workstation llama.cpp (strict source launcher; host acceptance pending)
pi-safe             -> isolated native workstation path (pending acceptance)
```

Install or inspect `claude-local` with `scripts/ops/harmonize-claude.sh`; it is not part of the native Pi lifecycle.

## Repository development loop

The small trusted local standard path is `make verify-local` (~60-90s, offline, fail-fast: `test-unit` ~20s, `test-contract-native` ~20-30s with batch 512, `check-compose`/`check-k8s-offline`/`check-docs`/`check-hygiene` ~10s). Use `timeout 300 make verify-local` or `make verify-local --output-sync` for progress — `make verify-local 2>&1 | tail -20` will appear to hang until EOF because `go test` + `test-local-pi.sh` take 40-60s. For fast feedback use `make test-unit` (deterministic, `CGO_ENABLED=0`) or `make test-dev-changed` (stamp-based changed packages); `make verify-local-quick` (`test-contract-native` + `check-hygiene`) is the pre-push quick lane (~30-40s).

Legacy aliases `make test-quick`/`make test`/`make precommit` remain for compatibility but are not the SOTA gate:

```bash
make test-unit
make test-dev-changed
timeout 300 make verify-local
make verify-local-quick  # pre-push: test-contract-native + check-hygiene
make precommit
```

Use component-specific tests while iterating, then the relevant full gates. For local runtime assets and shell behavior:

```bash
make local-pi-check          # ~60s, 70+ CASE, offline fakes (read-only)
timeout 60 bash tests/ops/test-local-pi.sh runtime   # 10s, single selector
```

`make local-pi-check` is read-only and uses isolated/fake-host fixtures for service behavior. It is not evidence that a real user service or model is running. `make local-pi-check 2>&1 | tail -20` will appear to hang until the full 60s run completes — use `timeout 120 make local-pi-check` or `--output-sync`.

### T14s local Pi

T14s Gen 6 (X1E, 21N1) measured contract: `stable` 16K, `batch 512`/`ubatch 512`, `zram 4G`, `swappiness 10` via `99-z-fluxibri.conf`, F16 K/V cache, `device none`, `MinMemAvailable 1536 MiB`, `MaxSwapGrowth 512 MiB`. The `install` now renders `batch 512`; see [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md) for the full matrix.

```bash
timeout 300 make verify-local        # SOTA: test-unit → test-contract-native → check-compose/k8s/docs/hygiene
timeout 120 make local-pi-check      # read-only aggregate, 70+ CASE
timeout 60 bash tests/ops/test-local-pi.sh runtime   # 10s isolated selector
timeout 60 bash tests/ops/test-local-pi.sh safe      # 10s
```

Isolated runtime smoke (requires host `install` + `start`; no `sudo`, no network fetch — `PI_OFFLINE=1`):

```bash
systemctl --user start fluxibri-local-llama.service
curl --noproxy '*' http://127.0.0.1:8080/v1/models | jq '.data[] | select(.id=="Qwen3.8-27B-UD-Q4_K_M") | .status.value'
# → "loaded" (exactly one model, loopback-only 127.0.0.1:8080)
curl --noproxy '*' http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"Qwen3.8-27B-UD-Q4_K_M","messages":[{"role":"user","content":"hello"}],"max_tokens":16}' \
  | jq '.choices[0].message.content'
```

For the `21N1` BIOS 2.28 (N42ET98W) USB capsule (LVFS has no `21N1` cab, `fwupdmgr` `FuStructCabHeader.signature was not valid`) see [ThinkPad T14s Gen 6 21N1 BIOS Update](docs/2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md) (GH 3368). `runtime.lock.json` `verifiedAt: null`, `runtimeSmokesCompleted: false` until host `loaded` + `test` 24/24 pass.

## Configuration management

| Fact | Owner |
|---|---|
| Native pins and artifact identities | `integrations/pi/runtime.lock.json` |
| Native profile defaults | `config/local/pi-agent-profiles.json` |
| Compose services/profiles | `deploy/compose/docker-compose.yml` and README |
| Stable cluster config | `deploy/k3s/config-global.yaml` |
| Dynamic cluster facts | `deploy/k3s/CLUSTER_STATE.md` |
| Runtime support/status narrative | `docs/3_reference/Supported_Runtimes.md` |

Never commit credentials, generated model data, user service state, benchmark output, or machine-specific paths.

## Troubleshooting route

1. Identify `native-workstation`, `compose-apps`, or `cluster-k3s`.
2. Read its canonical status source.
3. Run that profile's non-mutating status/config gate.
4. Fix the root cause without changing another profile's ownership boundary.
5. Re-run targeted tests and the documented rollback/diff check.

For documentation ownership, see [Documentation Sources](docs/5_development/Documentation_Sources.md).
