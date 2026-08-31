---
description: "Fluxibri repository guidance for GitHub Copilot"
applyTo: "**/*"
---

# Fluxibri Copilot Instructions

Read [AGENTS.md](../AGENTS.md) and the nearest scoped instructions before changing files.

## Runtime map

- `native-workstation`: Pi plus loopback llama.cpp for a trusted developer; partially implemented.
- `compose-apps`: lean local application integration with explicit optional profiles.
- `cluster-k3s`: shared inference and applications; dynamic status in `deploy/k3s/CLUSTER_STATE.md`.

`pi-local` means native workstation inference. `claude-local` means Cluster LiteLLM. Never conflate them.

## Current native boundary

Contracts, pins, operator foundations, legacy consolidation, the static local catalog, and deterministic router/launcher source artifacts exist. The source artifacts are not installed and do not prove a runnable router; user service, dependencies/build/model, runtime tests, benchmarks, extensions, and safe activation are pending. Do not generate documentation or code that treats pending stages as verified.

## Commands

```bash
# Repository code
make test-quick
make test
make precommit

# Native local contracts (current checkpoint)
bash scripts/checks/check-local-pi-assets.sh docs
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh

# Cluster
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s health
```

There are no root `make validate`, `make diff`, or `make deploy-core` contracts. Use the K3s Makefile for cluster work. The aggregate `make local-pi-check` is planned but not yet present.

## Change discipline

- Search for the canonical owner before adding configuration or documentation.
- Do not hardcode credentials, machine paths, node IPs, dynamic endpoints, or cluster topology.
- Preserve the intentional native loopback contract `127.0.0.1:8080`.
- Keep generated host state and secrets out of Git.
- For behavior changes, add a failing test first and verify the failure cause.
- Use table-driven Go tests and wrap errors with context.
- Shell must use strict mode, quoted expansions, explicit mutation gates, and deterministic diagnostics.
- Prefer Kustomize/Make contracts over ad-hoc `kubectl apply` sequences.
- Update the canonical documentation and rollback instructions with operational changes.

## Model caveat

The historical Cognee `cognify` failure involved Qwen3-30B tool calling through an earlier llama.cpp path. It is not a blanket ban on Qwen3 models: the native workstation design pins Qwen3.8 and must prove its own tool-call acceptance. Cluster ingest follows its current configured runtime.

## Canonical references

- [Supported Runtimes](../docs/3_reference/Supported_Runtimes.md)
- [Local Workstation Inference](../docs/3_reference/Local_Workstation_Inference.md)
- [LLM Inference Guide](../docs/3_reference/LLM_Inference_Stack_Guide.md)
- [Documentation Sources](../docs/5_development/Documentation_Sources.md)
