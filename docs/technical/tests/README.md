---
title: Test Documentation
summary: Overview of the test suite and its structure.
updated: 2025-07-20
---

# Test documentation

This file collects all information about the **Fluxibri** test suite. It serves for analysis and traceability. Results of local test runs can be found in [LocalEnvResults.md](LocalEnvResults.md) including details about the container environment used.

Tests assume the environment from the [Quickstart section](../../README.md#quickstart).

## Running tests

A quick flap of our wings and the suite lifts off.

Before executing Go tests **or running `pre-commit`** ensure the environment
from [LlamaCPP Setup](../technical/guides/LlamaCPP_Setup.md) is loaded. Build
the library once for your architecture and export the flags in every shell:

```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

Run the setup script once after cloning to build `libllama.a` for your current
architecture. The export step
also writes `local_env/llama_env.sh` so new shells can reuse the CGO flags.

Then run the suite:

```bash
go test ./...
```

**Takeaway:** run `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` once,
then generate and source `local_env/llama_env.sh` via `go run ./cmd/llama_flags`
before `go test` **or `pre-commit`** for a smooth lift-off.

Like a hummingbird returning to a trusted blossom, keep Go's caches warmed up:

```bash
export GOCACHE=$HOME/.cache/go-build
export GOMODCACHE=$HOME/go/pkg/mod
```

**Takeaway:** persisting these directories speeds up `go test` and `pre-commit` on repeat executions.

### Llama.cpp prerequisites

_A missing wing stops the tests in mid-air._

`go test ./...` fails with `llama.h: No such file or directory` when the native headers aren't present.
See the [LlamaCPP Setup guide](../technical/guides/LlamaCPP_Setup.md) to build the library and export `CGO_LDFLAGS`.

## Test basis

The suite now focuses entirely on Go tests. Key examples include:

- `pkg/noderegistry/registry_test.go` and `service_test.go` \xE2\x80\x93 NodeRegistry logic and gRPC service
- `pkg/retriever/service_test.go` \xE2\x80\x93 RediSearch backend
- `cmd/orchestrator/main_test.go` and `utils_test.go` \xE2\x80\x93 orchestrator health and prompt helpers
- `cmd/context_builder/main_test.go` \xE2\x80\x93 docs index builder
- `cmd/worker_small/main_test.go` and `cmd/worker_big/main_test.go` \xE2\x80\x93 worker startup checks
- Worker tests compile against `llama.cpp`. Skip them with build tags or mocked implementations when the headers are unavailable.
- `cmd/energy_manager/main_test.go` \xE2\x80\x93 YAML configuration
- `pkg/memvid/store_test.go` \xE2\x80\x93 vector store indexing (skips when `ffmpeg` isn't available)
- `tests/redisearch/setup_test.go` \xE2\x80\x93 ensures `scripts/setup_redisearch.sh` places the module into `$REDIS_MODULES_DIR`
  A complete list can be generated with `find pkg cmd -name *_test.go`.

This covers roundtrip, gRPC health, streaming, response generation and monitoring.

## Binary fixtures

Fluttering bytes can weigh down commits. All binary test data is stored as Base64 under each package's `testdata` folder. Tests decode these strings at runtime before writing temporary files.

**Takeaway:** encode new binary fixtures with `base64` so pull requests stay easy to review.

## CI & Testing Backlog

| ID     | Kurzbeschreibung                                                                | Status           |
| ------ | ------------------------------------------------------------------------------- | ---------------- |
| CI-07  | GitHub CI Badge & Coverage Badge (line-rate 0.1657 ≈16.6% baseline)             | ✔ Implementiert |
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

- Coverage baseline: 16.6% (line-rate 0.1657 from coverage.xml)
- No Bandit high findings
- Benchmarks must not be more than 10% slower

## Test-Driven Development

Fluxibri enforces a test-first workflow as explained in [Development_Principles.md](../guides/Development_Principles.md).
Follow this iteration for each change:

1. Write or extend a Go test so it fails.
2. Run `go test ./...` to verify the failure.
3. Implement the solution.
4. Adjust the test if necessary.
5. Run the tests again until they pass.
6. Only with a green run execute `fluxibri build` to build the images.
   The CI pipeline runs `go test ./...` automatically before compiling binaries. Aim for coverage at or above the baseline of 16.6% and record regression tests whenever a bug is fixed.

## Integration setup

The file `infra/nodes.yaml` lists IP and MAC addresses of all nodes. Integration tests in `cmd/orchestrator` ensure each node is reachable via its IP and that the `WakeWorker` RPC answers with the stored MAC address. Run them with `go test ./cmd/orchestrator -run Nodes`.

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
`pre-commit` skips the test suite entirely when no Go sources changed and `coverage.xml`
is already newer than the last run, so the hook only flutters when needed.

## Binding prerequisites

_Our hummingbird stalls without solid wings._

`go test ./...` expects `third_party/llama.cpp` to contain the built Go binding. When this folder is missing, tests fail with package errors.

The `requireLlamaLib` helper under `tests/` verifies the presence of
`third_party/llama.cpp/build/<arch>/libllama.a`. If the archive is missing it
offers to run `scripts/setup_llama_cpp.sh` interactively (or automatically when
`AUTO_SETUP_LLAMA=1` is set). Declining the prompt skips the test with a clear
message.

## Configuration helpers

_A quick sip of settings keeps the wings stable._

Helpers under `tests/` rely on Viper to read defaults from `.env`. Call
`config.LoadAll()` once at the start of a test to populate Viper before using
them. Skipping this step leaves fields blank.

**Takeaway:** prefer `config.LoadAll()` over `LoadEnv()` when tests access
Viper-backed options.

`requireLlamaEnv` extends this check and also verifies `CGO_LDFLAGS` points to
`third_party/llama.cpp/build/<arch>` and includes `-llama`. Tests relying on the
native binding call this helper to ensure the environment is configured before
running `go test`.

## Vendoring llama.cpp

Perched on a cached branch our hummingbird avoids windy downloads.

See the [Precommit Hooks guide](../guides/Precommit_Hooks.md#prerequisites) for
advice on sharing Go caches and the
[Fluxi Build Workflow](../guides/Fluxi_Build_Workflow.md#buildx-cache) to keep
the `.buildx-cache` directory mounted in CI jobs.

To keep the build offline place a snapshot `third_party/llama.cpp.tar.gz` in the repository and copy it to `share/llama.cpp.tar.gz` for reuse across builds.
`scripts/fetch_llama_cpp.sh` unpacks this snapshot or downloads a fresh copy via `$LLAMA_MIRROR` when online. Any new tarball updates the shared file so the next run works without the network. CI executes this helper before `go test`.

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
