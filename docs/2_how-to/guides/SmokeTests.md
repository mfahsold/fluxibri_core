---
title: "Local Contract Checks"
updated: 2026-08-30
---

# Local Contract Checks

This page replaces the retired, undocumented \`devstack\` smoke sequence. It
documents checks that exist in the repository today; it does not claim that a
native Pi/llama.cpp runtime, an end-user Cognee/MCP surface, or a Cluster
installation is already running.

GitHub Actions are intentionally disabled for this repository. Run the
deterministic checks locally. Cluster checks are a separately authorized,
self-hosted operation and must not be inferred from a local result.

## Choose the boundary first

| What changed | Run | What it proves |
|---|---|---|
| Native Pi assets, lock files, or runtime documentation | \`bash scripts/checks/check-local-pi-assets.sh docs\` and \`bash tests/ops/test-local-pi-assets.sh\` | Pinned assets, static documentation claims, Compose profile boundary, and supported operator surface |
| Native Pi operator behavior | \`bash tests/ops/test-local-pi.sh\` | Fake-host lifecycle, provenance, dry-run, rollback-dry-run contract, and fail-closed behavior; it does not install software on the laptop |
| Baseline-comparator changes | \`bash tests/ops/test-local-pi-baseline.sh\` | Comparator fixtures and immutable-baseline handling |
| Compose contract | \`bash scripts/checks/check-local-runtime-consolidation.sh\` and \`docker compose -f deploy/compose/docker-compose.yml config --quiet\` | Static Compose rendering and retired-local-runtime inventory |
| K3s manifests | \`bash tests/ops/test-k3s-validate-offline.sh\` and \`make -C deploy/k3s validate\` | Offline Kustomize/YAML validation; supported placeholders and Helm-backed aggregates are reported as explicit skips |
| Local Go changes in the workstation scope | \`go test ./pkg/envcompose ./cmd/fluxibri/commands/...\` | Deterministic behavior of the touched local Go packages |

Run the commands from the repository root. They are read-only apart from
their documented temporary directories. A command that requires Docker,
Kustomize, or a compiler reports the missing prerequisite rather than
silently substituting a live service.

## Compose smoke boundary

The Compose \`ui\` profile is limited to Open WebUI, LiteLLM, and the embedding
server. It provides built-in document RAG, but no end-user Cognee graph,
persistent memory, MCP proxy, or web-search tool.

\`\`\`bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
docker compose -f deploy/compose/docker-compose.yml --dry-run --profile ui up -d open-webui
\`\`\`

Use the commands above only to validate the Compose plan. Starting containers
is an explicit operator decision; see [Local application stack](../../../deploy/compose/README.md)
for the supported profile and runtime contract.

## Native workstation boundary

The native workstation path is deliberately partial at this checkpoint. The
operator foundation and deterministic router/launcher source contracts are
implemented; their host installation, systemd integration, host dependency
installation, llama.cpp build, model download, and runtime acceptance remain
pending. Its current status and the distinction from Compose and K3s are owned
by [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md).

\`\`\`bash
bash scripts/ops/local-pi.sh preflight
bash tests/ops/test-local-pi.sh
\`\`\`

\`preflight\` is read-only. Do not treat a listed future command such as
\`start\` or \`test\` as proof that a runtime is installed; pending commands
must report that state explicitly.

## Full-suite status

\`make test\` currently aliases the incremental \`test-quick\` target. It is
useful feedback during development, but it is **not** a complete repository
test gate because its stamp-based selector can skip unchanged packages.
\`make test-all\` likewise builds on that quick target. Until the test
consolidation plan is implemented, choose the specific boundary command from
the table above and record any broader, host-dependent evidence separately.

The following former commands are intentionally not documented because they
have no supported implementation in the current tree: \`make smoke\`,
\`scripts/run_smoke_tests.sh\`, \`scripts/check_rs_index.sh\`, and
\`scripts/quickstart/test_quick.sh\`.

## Cluster and performance checks

Live MCP/Cognee tests, Cluster rollout probes, GPU/backend acceptance, and
benchmarks are not local smoke checks. They require an explicit self-hosted
Cluster target, valid kubecontext, secrets, and a named acceptance contract.
They remain outside the default local gate and must fail closed once their
dedicated Cluster test lane is introduced.

For the canonical Cluster mutation sequence, use
[Canonical Deployment](../deploy/CANONICAL_DEPLOYMENT.md), not an arbitrary
\`kubectl apply\` or the build-only deployment CLI.
