---
title: Test Documentation
summary: Overview of the test suite and its structure.
updated: 2025-07-20
---

# Test documentation

This file collects all information about the **Fluxibri** test suite. It serves for analysis and traceability. Results of local test runs can be found in [LocalEnvResults.md](LocalEnvResults.md) including details about the container environment used.

Tests assume the environment from the [Quickstart section](../../../README.md#quickstart).

## Running tests

A quick flap of our wings and the suite lifts off.

Before executing Go tests ensure the environment
from [LlamaCPP Setup](../guides/LlamaCPP_Setup.md) is loaded. Build
the library once for your architecture and export the flags in every shell:

```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

A clear path keeps our tiny bird from getting lost. CI runners also export:

```bash
export PKG_CONFIG_PATH="$(go env GOPATH)/pkg/mod/pkgconfig:$(pkg-config --variable pc_path pkg-config)"
```

Run the setup script once after cloning to build `libllama.a` for your current
architecture. The export step
also writes `local_env/llama_env.sh` so new shells can reuse the CGO flags.

Then run the suite:

### Quick communication suite

A nimble hum checks each perch without straining the wings.

Run the fast communication pass with:

```bash
make test-quick
# or
go test ./...
```

The default `TestMain` keeps `CI=1`, loads `.env`, and skips anything tagged for
smoke so these tests finish quickly while still exercising command wiring and
component handshakes. Use `NO_DOTENV=1` inside individual tests when they expect
a clean environment.

**Takeaway:** the quick suite validates surface communication in minutes and
remains the default for `make test` and CI.

### CGO quick pass

A brisk hover exercises native-gated paths without diving into the storm.

Run the CGO-enabled quick pass with:

```bash
make test-quick-cgo
```

This compiles and runs tests that are gated by `//go:build cgo` (e.g. small/micro
worker and simpleworker tests) but still avoids the heavy `smoke` tag. No `llama`
or vendor-specific tags are set here, so external C libraries are not required.

**Takeaway:** use this pass when you want confidence across CGO codepaths while
keeping turnaround fast.

### Smoke resilience suite

A deeper buzz dives into turbulent air to prove the flock can endure it.

Run the heavy smoke checks once Docker and Redis are reachable:

```bash
make test-smoke
# or manually
RUN_DEVSTACK_TESTS=1 go test -tags smoke ./tests -run Smoke
```

The smoke-specific `TestMain` unsets `SKIP_INTEGRATION_TESTS`, primes
`RUN_DEVSTACK_TESTS=1`, and reuses `.env` so orchestrator/worker round trips,
Redis startup, and builder flows execute under real conditions.
`make smoke` chains this suite before `scripts/run_smoke_tests.sh` for full
system verification.

Helpers in `tests/smoke_helpers.go` now simulate workers by acknowledging
Redis jobs and publishing streamed tokens directly, which keeps the suite fast
while still exercising the orchestration control plane.

**Takeaway:** keep the heavy suite in your rotation after major changes—about a
dozen targeted Go tests verify the system across realistic deployments.

**Takeaway:** run `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` once,
then generate and source `local_env/llama_env.sh` via `mkdir -p local_env && go run ./cmd/llama_flags > local_env/llama_env.sh` before `go test` for a smooth lift-off.

Like a hummingbird returning to a trusted blossom, keep Go's caches warmed up:

```bash
export GOCACHE=$HOME/.cache/go-build
export GOMODCACHE=$HOME/go/pkg/mod
```

**Takeaway:** persisting these directories speeds up `go test` on repeat executions.

### BitNet optional pass

Curiosity leads the bird to a new blossom—only when it’s blooming.

If you installed the optional BitNet backend and have `bitnet.pc` on your
`PKG_CONFIG_PATH`, you can verify the tagged build with:

```bash
make test-bitnet
```

When the backend isn’t present, this target skips gracefully.

**Takeaway:** keep this out-of-band check handy for environments that enable
the native BitNet path.

### Llama.cpp prerequisites

_A missing wing stops the tests in mid-air._

`go test ./...` fails with `llama.h: No such file or directory` when the native headers aren't present.
See the [LlamaCPP Setup guide](../guides/LlamaCPP_Setup.md) to build the library and export `CGO_LDFLAGS`.

## Test basis

The suite now focuses entirely on Go tests. Key examples include:

- `pkg/noderegistry/registry_test.go` and `service_test.go` \xE2\x80\x93 NodeRegistry logic and gRPC service
- `pkg/retriever/service_test.go` \xE2\x80\x93 RediSearch backend
- `cmd/orchestrator/main_test.go` and `utils_test.go` \xE2\x80\x93 orchestrator health and prompt helpers
- `cmd/context_builder/main_test.go` \xE2\x80\x93 docs index builder
- `config.CheckPrerequisites` – validates llama.cpp and Redis Stack before Go tests (scripts/check_prereqs.sh)
- `cmd/worker_small/main_test.go` and `cmd/worker_big/main_test.go` \xE2\x80\x93 worker startup checks
- Worker tests compile against `llama.cpp`. Skip them with build tags or mocked implementations when the headers are unavailable.
- `cmd/energy_manager/main_test.go` \xE2\x80\x93 YAML configuration
- `pkg/memvid/store_test.go` – vector store indexing (skips when `ffmpeg` isn't available). These tests run sequentially since they modify environment variables.
- `cmd/fluxibri/dev_stack_test.go` – verifies that the Redis container becomes healthy.
  A complete list can be generated with `find pkg cmd -name *_test.go`.

This covers roundtrip, gRPC health, streaming, response generation and monitoring.

## Binary fixtures

Fluttering bytes can weigh down commits. All binary test data is stored as Base64 under each package's `testdata` folder. Tests decode these strings at runtime before writing temporary files.

**Takeaway:** encode new binary fixtures with `base64` so pull requests stay easy to review.

## CI & Testing Backlog

| ID     | Kurzbeschreibung                                                                | Status           |
| ------ | ------------------------------------------------------------------------------- | ---------------- |
| CI-07  | GitHub CI Badge & Coverage Badge (line-rate 0.3214 ≈32% baseline)               | ✔ Implementiert |
| TST-06 | bg*process Fixture CI-Runtime < 60 s; neue running_worker*\* Fixtures empfohlen | ✔ Stabil        |
| QA-08  | Chaos-Monkey-Cron (kill -9 Worker)                                              | ⏳ Offen         |
| QA-10  | RediSearch-Failover-Tests                                                       | ✔ Implementiert |
| QA-13  | Energy-Regression-Alert via Prometheus Rule                                     | ⏳ Offen         |
| QA-15  | Windows-Runner-Smoke (optional)                                                 | ⏳ Offen         |
| QA-16  | Redis-Restart-Reconnect-Tests                                                   | ✔ Implementiert |

## Test concept

The test pyramid ranges from isolated unit tests to integration and chaos tests. Benchmarks additionally measure token rate and energy usage.

### Tool stack

- Go's standard `testing` package
- [Testify](https://github.com/stretchr/testify) for expressive assertions

- Coverage baseline: 32% (line-rate 0.3214 from coverage.xml)
- No Bandit high findings
- Benchmarks must not be more than 10% slower
- Use `testhelpers.UseTestMetrics(t)` to run the Prometheus exporter on an ephemeral port during tests. The helper automatically stops the server when the test ends.
- Use `testhelpers.StartRedis(t)` when a test requires a real Redis instance. It starts `redis-stack-server` or `redis-server` on a random port and returns an address plus cleanup function.

## Test-Driven Development

Fluxibri enforces a test-first workflow as explained in [Development_Principles.md](../guides/Development_Principles.md).
Follow this iteration for each change:

1. Write or extend a Go test so it fails.
2. Run `go test ./...` to verify the failure.
3. Implement the solution.
4. Adjust the test if necessary.
5. Run the tests again until they pass.
6. Only with a green run execute `fluxibri build` to build the images.
   The CI pipeline runs `go test ./...` automatically before compiling binaries. Aim for coverage at or above the baseline of 32% and record regression tests whenever a bug is fixed.

## Integration setup

The file `infra/nodes.yaml` lists IP addresses and optional MAC addresses for all nodes. Integration tests in `cmd/orchestrator` ensure each node is reachable via its IP and that the `WakeWorker` RPC answers with the stored MAC address. Run them with `go test ./cmd/orchestrator -run Nodes`.

## Enable chaos monkey

For stress and restart tests you can use a small chaos monkey implemented in Go.
`cmd/chaos_monkey` randomly kills `worker_small` or `worker_big` via
`SIGKILL`. An example systemd timer is available under `infra/chaos-monkey.timer`.
Run it once with `--once`.

```bash
sudo cp infra/chaos-monkey.* /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now chaos-monkey.timer
```

Adjust the interval in the timer file or set it with `--interval` on the command line.

## Automatic coverage check

Fluttering wings remind us that even small signals matter. After `go test` finishes,
the `check_coverage_xml.sh` script verifies that `coverage.xml` is newer than the test
output. A stale or missing report blocks the commit so the coverage badge stays honest.

## Binding prerequisites

_Our hummingbird stalls without solid wings._

`go test ./...` expects `third_party/llama.cpp` to contain the built Go binding. When this folder is missing, tests fail with package errors.

The `requireLlamaLib` helper under `tests/` verifies the presence of
`third_party/llama.cpp/build/<arch>/install/lib/libllama.a`. If the archive is missing it
offers to run `scripts/setup_llama_cpp.sh` interactively (or automatically when
`AUTO_SETUP_LLAMA=1` is set). Declining the prompt skips the test with a clear
message.

`requireLlamaEnv` extends this check and also verifies `CGO_LDFLAGS` points to
`third_party/llama.cpp/build/<arch>/install/lib` and includes `-llama`. Tests relying on the
native binding call this helper to ensure the environment is configured before
running `go test`.

## Vendoring llama.cpp

Perched on a cached branch our hummingbird avoids windy downloads.

See the [Precommit Hooks guide](../guides/Precommit_Hooks.md#prerequisites) for
advice on sharing Go caches and the
[Fluxi Build Workflow](../guides/Fluxi_Build_Workflow.md#buildx-cache) to keep
the `.buildx-cache` directory mounted in CI jobs.

To keep the build offline place a snapshot `third_party/llama.cpp.tar.gz` in the repository and copy it to `share/llama.cpp.tar.gz` for reuse across builds. The submodule must be initialized once:

```bash
git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
git config -f .gitmodules submodule.third_party/llama.cpp.branch master
git submodule sync third_party/llama.cpp
git submodule update --init --remote third_party/llama.cpp
```

CI executes this command before `go test` so the suite works without network access.

**Takeaway:** keep `share/llama.cpp.tar.gz` around and the suite will flutter offline.

## Local test pipeline

Use these Make targets for common checks:

| Target               | Command                                | Purpose                                 |
| -------------------- | -------------------------------------- | --------------------------------------- |
| `test-binding`       | `go test ./tests -run TestLoadAndFree` | Smoke test that loads and frees a model |
| `static`             | `go vet ./... && staticcheck ./...`    | Static analysis                         |
| `orchestrator-tests` | `go test ./pkg/orchestrator/...`       | Core orchestrator logic                 |
| `smoke`              | `scripts/run_smoke_tests.sh`           | Minimal end-to-end run                  |

**Takeaway:** run `make test-binding static orchestrator-tests` before building images to catch regressions early.

### TLS certificates

_Tiny wings sign each handshake._

Run `scripts/ops/setup_tls.sh` to generate self-signed certificates before `make orchestrator-tests` or any gRPC tests that rely on TLS.

### Smoke suite

The smoke tests spin up a Redis container (`redis/redis-stack-server:7.2`) to verify worker startup. On slower systems increase Go's timeout, e.g. `go test -timeout 5m ./tests`.

### Model server stub

_A tiny trill stands in for heavy wings._

The helper under `cmd/model_server` offers a gRPC endpoint that always returns
"ok". `TestSmokeStartupShutdown` uses this stub so no actual model is needed.
Run it manually with:

```bash
go run ./cmd/model_server
```

Or start the compose service:

```bash
docker compose --profile model-server up model-server
```

**Takeaway:** use the stub whenever a real model is unavailable.

### Devstack Reliability

_A swift check keeps the nest secure._

Run the end-to-end integration with:

```bash
go test ./tests -run DevstackRoundTrip -count=1
```

It launches `fluxibri devstack` against a Redis test container and a stub model
server, then sends a prompt through the CLI. A reply of `ok` confirms the full
stack works.

**Takeaway:** run this test whenever you tweak startup scripts.
