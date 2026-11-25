# Fluxibri Agent Guidelines

This file is the canonical repository policy for coding agents. Read it before changing Fluxibri. Use [llms.txt](llms.txt) for the curated documentation map and the nearest scoped instructions for component details.

## Mission

Fluxibri provides sovereign, sustainable AI inference and applications across one workstation and a heterogeneous K3s fleet. The project prefers explicit ownership, pinned artifacts, local-first data handling, measured performance, and subtraction of obsolete paths.

## Runtime model

Fluxibri has exactly two runtime families and three supported profiles:

| Family | Profile | Purpose | Status owner |
|---|---|---|---|
| Local | `native-workstation` | Pi plus private loopback llama.cpp | `docs/3_reference/Local_Workstation_Inference.md` |
| Local | `compose-apps` | local application/integration stack | `deploy/compose/README.md` |
| Cluster | `cluster-k3s` | shared inference, apps, scheduling, observability | `deploy/k3s/CLUSTER_STATE.md` |

Current native checkpoint: design/contracts, pins, operator foundation, legacy consolidation, the static local model catalog, deterministic router/launcher artifacts, and the Task 5 user-service source contract are implemented. The latter includes the rendered user-unit template, a sanitized runtime environment, a transactional local/safe catalog pair, and the strict `pi-local` gate. None of that is evidence that a host has installed or accepted a runnable router. Host dependencies/build/model materialization, end-to-end runtime acceptance, benchmarks, extensions, and safe activation remain pending. Do not convert source integration or roadmap text into a completion claim.

```text
Developer -> pi-local / pi-safe -> 127.0.0.1 llama.cpp -> workstation model

End user -> Open WebUI -> Compose adapter or Cluster LiteLLM -> app/RAG fleet
```

`pi-local` is native workstation inference. `claude-local` is Cluster LiteLLM. They never alias one another.

## Retired surfaces

- The Go control plane (`cmd/`, `pkg/`, `internal/`, `proto/`, `hack/`, `testhelpers/`, `products/energy-scheduler/`, `go.mod`) is archived under `_archive/go-control-plane/`. It is not built, tested, or supported. Do not resurrect it without an explicit decision; the Local and Cluster paths use Compose, K3s, and off-the-shelf inference services.
- There is no Go test lane any more. `make verify-local` renders Compose, runs hygiene, and runs the docs and K8s checks when their tools are installed. Do not reintroduce `go test`, `go vet`, or `go build` targets as a side effect of another change.

## Sources of truth

| Subject | Canonical source |
|---|---|
| Product entry paths | `README.md` |
| Architecture boundaries | `ARCHITECTURE.md` |
| Developer workflow | `DEVELOPER_QUICKSTART.md` |
| Runtime family/profile matrix | `docs/3_reference/Supported_Runtimes.md` |
| Native contract/status | `docs/3_reference/Local_Workstation_Inference.md` |
| Native pins | `integrations/pi/runtime.lock.json` |
| Compose stack | `deploy/compose/docker-compose.yml` and README |
| Cluster stable config | `deploy/k3s/config-global.yaml` |
| Cluster dynamic topology/status | `deploy/k3s/CLUSTER_STATE.md` |
| Security policy and vulnerability reporting | `SECURITY.md` |
| Documentation ownership | `docs/5_development/Documentation_Sources.md` |

Never duplicate node counts, IPs, endpoints, workload health, current model inventory, or moving dependency versions. Link to the owner.

## Core rules

1. Verify the source of truth before acting. Summaries and plans are not runtime state.
2. Diagnose root causes. Do not hide a broken contract behind retries, fallbacks, or ad-hoc patches.
3. Write a failing test before behavior changes; observe the expected failure, then implement the minimum fix.
4. Preserve unrelated user changes and stage only intended files.
5. Make mutations explicit, idempotent, and rollback-aware. Read-only inspection does not imply permission to deploy.
6. Keep credentials, generated state, models, private receipts, and machine-specific paths outside Git.
7. Prefer configuration and discovery over copied values. Intentional protocol constants such as native loopback are validated exceptions, not general hardcoding precedent.
8. Do not add `-v2`, `-tmp`, `-old`, duplicate active guides, or speculative infrastructure.
9. Treat archives as history, not active runbooks. Do not bulk-delete them or manually edit `docs/.index_manifest.json`.
10. Update documentation and verification whenever an external contract or operator workflow changes.

## Native workstation safety

- llama.cpp must bind exactly to `127.0.0.1:8080`, stay offline after artifact installation, and admit at most one model.
- `runtime.lock.json` is the artifact identity source. A moving branch, tag, `latest`, or unverified model is invalid.
- Phase A accepts only the `stable` 16K profile. `extended` remains disabled/deferred.
- `pi-local` runs built-in tools on the host and is only for trusted repositories.
- `pi-safe` accepts zero user arguments in Phase A and fails closed without the exact external private activation receipt.
- An internal release manifest cannot authorize itself.
- The rendered user-service source contract receives only a sanitized environment and must not rederive XDG paths. Its host systemd/Vulkan effectiveness still requires separate acceptance evidence.
- Install, enable, start, retirement, and rollback are separate operator decisions. `install` neither enables nor starts; only explicit `install --enable` may enable, and it still does not start. `rollback --apply` is deliberately narrow: it removes only recorded Fluxibri-created enable links, preserves pre-existing user enablement, and does not restore all installed assets.
- CPU correctness precedes Vulkan/Flash Attention/offload tuning. F16 V cache remains the stable Adreno rule until tested otherwise.
- Web search is controlled egress, not proof of an air-gapped workflow.

## Compose boundary

Compose is the local application surface, not the native Pi runtime. Start the lean core and opt into profiles explicitly. `ui` provides Open WebUI plus built-in document RAG through the health-gated default embedding server. `cognee` retains backend components only; it does not register web search or persistent-memory tools in Open WebUI. Those end-user capabilities are accepted only on the configured Cluster path. Validate before any `up`:

```bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
```

Do not restore retired startup wrappers or duplicate native model ownership in Compose.

## Cluster boundary

All K3s commands are scoped to `deploy/k3s/Makefile`:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating: it calls the baseline reconciler with `--apply`. There are no root `make validate`, `make diff`, or `make deploy-core` contracts. Deployment targets use `make -C deploy/k3s ...` after kube-context, preflight, current state, validation, and diff review. Prefer declarative Kustomize/Make paths over imperative loops.

## Repository verification

Use the smallest relevant loop while editing, then the full relevant gates:

```bash
make verify-local        # compose render + hygiene, docs/k8s when the tools exist
make check-compose
make check-hygiene
bash scripts/ops/audit_gdpr.sh   # cluster reachable only
```

There is no Go or native-Pi test lane; see [Retired surfaces](#retired-surfaces).

For cluster-only changes also run `make -C deploy/k3s validate` and `make -C deploy/k3s diff`. For Compose changes run `docker compose ... config --quiet`. For documentation run strict MkDocs and link/path checks.

## Language and component conventions

### Go

- Use explicit errors with context and `%w` wrapping.
- Prefer small interfaces, table-driven tests, and `t.Parallel()` only when shared state is safe.
- Load application configuration through the established Viper/config layer; do not scatter environment reads.
- Keep hot-path telemetry non-blocking and bounded.

### Python

- Pin runtime dependencies and keep import-time side effects minimal.
- Make network timeouts and failure classifications explicit.
- Preserve tenant/user isolation at data boundaries; prompts are not an authorization layer.

### Shell

- Use `set -euo pipefail`, quote expansions, validate before mutation, and provide deterministic diagnostics.
- Do not `eval` project input or source arbitrary configuration.
- Use atomic publication, private permissions, and provenance for managed files.
- Require an explicit apply gate for privilege escalation or destructive operations.

### Kubernetes and Compose

- Use centralized configuration, Kustomize overlays, Secrets, and service discovery.
- Do not hardcode live node addresses or duplicate manifests by hardware variant.
- Validate rendered configuration before apply and document rollback.

### Documentation

- Follow Diátaxis and write one canonical page per topic.
- Use repository-relative links and commands that exist at the documented scope.
- Distinguish implemented, verified, pending, experimental, and historical states.
- Do not promote an optional profile capability to a base-profile promise.

## Qwen and tool-calling scope

The historical failure was Qwen3-30B tool calling through an earlier llama.cpp Cognee `cognify` route. It justified moving that ingestion path to its validated configured runtime; it is not a blanket ban on Qwen3. The native workstation design pins Qwen3.8 and must pass its own tool-call, memory, and isolation acceptance. Never generalize one backend/model/version result to another.

## Definition of done

A change is done only when:

- the intended behavior and relevant failure path are tested;
- no new credential, topology, generated-state, or ownership leak is introduced;
- configuration/rendering gates pass for the affected runtime;
- operational status and rollback are documented accurately;
- static and runtime claims are backed by fresh evidence;
- the diff is scoped, reviewed, and free of stale alternate paths.

See [Project Definition of Done](docs/5_development/Project_Definition_of_Done.md) for persona-specific details.
