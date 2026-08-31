---
title: "Fluxibri Developer Quickstart"
summary: "Outcome-first onboarding for native workstation, local application, and K3s profiles"
updated: 2026-08-30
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

The current repository checkpoint implements contracts, pinned assets, the local operator foundation, legacy-runtime inventory/consolidation, the static local catalog, and deterministic router/launcher source artifacts. The source artifacts are not installed and do not prove a runnable router; user service, dependency installation, llama.cpp build, model download, runtime acceptance, benchmarks, extensions, and safe activation are pending.

Run only the available read-only checks until those tasks land:

```bash
bash scripts/checks/check-local-pi-assets.sh docs
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh
bash scripts/ops/local-pi.sh preflight
```

The target lifecycle is:

```text
preflight -> resolve-lock -> install-deps -> build-llama -> download-model
          -> install -> start -> test
```

That sequence describes the completed design, not the current executable milestone. The catalog and launcher source contracts exist, but pending commands must not be presented as successful setup. Once the service/runtime is accepted, `pi-local` will run trusted host tools against the loopback model; `pi-safe` will require a separately verified Gondolin receipt and zero user arguments.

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
pi-local            -> native workstation llama.cpp (source launcher; installation pending)
pi-safe             -> isolated native workstation path (pending acceptance)
```

Install or inspect `claude-local` with `scripts/ops/harmonize-claude.sh`; it is not part of the native Pi lifecycle.

## Repository development loop

```bash
make test-quick
make test
make precommit
```

Use component-specific tests while iterating, then the relevant full gates. For local runtime assets and shell behavior:

```bash
bash -n scripts/ops/local-pi.sh
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh
```

`make local-pi-check` is planned as the aggregate after launcher/service integration; it is not an available root target at this checkpoint.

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
