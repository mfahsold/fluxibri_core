# Test documentation

This file collects all information about the **Fluxibri** test suite. It
serves for analysis and traceability. Results of local test runs can be
found in [LocalEnvResults.md](LocalEnvResults.md) including details
about the container environment used.

Tests assume the environment from the [Quickstart
section](../../../README.md#quickstart).

# # Running tests

A quick flap of our wings and the suite lifts off.

Before executing Go tests ensure the environment from [LlamaCPP
Setup](../guides/LlamaCPP_Setup.md) is loaded. Build the library once
for your architecture and export the flags in every shell:

``` bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

A clear path keeps our tiny bird from getting lost. CI runners also
export:

``` bash
export PKG_CONFIG_PATH="$(go env GOPATH)/pkg/mod/pkgconfig:$(pkg-config --variable pc_path pkg-config)"
```

Run the setup script once after cloning to build `libllama.a` for your
current architecture. The export step also writes
`local_env/llama_env.sh` so new shells can reuse the CGO flags.

Then run the suite:

# ## Full verification chain

A single flap now covers the complete glide path.

Run the aggregate command when you need parity with CI:

``` bash
make verify        # alias: make test
```

`make verify` executes `make test-quick`, `make test-quick-cgo`, and
`make test-smoke` in sequence so both CGO codepaths and the smoke
harness run before the target reports success. Use this whenever you
want the same assurance as the main branch checks.

# ## Quick communication suite

A nimble hum checks each perch without straining the wings.

Run the fast communication pass with:

``` bash
make test-quick
# or
go test ./...
```

The default `TestMain` keeps `CI=1`, loads `.env`, and skips anything
tagged for smoke so these tests finish quickly while still exercising
command wiring and component handshakes. Use `NO_DOTENV=1` inside
individual tests when they expect a clean environment.

**Takeaway:** the quick suite validates surface communication in minutes
and remains the fast inner loop beneath `make verify`.

# ## CGO quick pass

A brisk hover exercises native-gated paths without diving into the
storm.

Run the CGO-enabled quick pass with:

``` bash
make test-quick-cgo
```

This compiles and runs tests that are gated by `//go:build cgo`
(e.g. small/micro worker and simpleworker tests) but still avoids the
heavy `smoke` tag. No `llama` or vendor-specific tags are set here, so
external C libraries are not required.

**Takeaway:** use this pass when you want confidence across CGO
codepaths while keeping turnaround fast.

# ## Smoke resilience suite

A deeper buzz dives into turbulent air to prove the flock can endure it.

Run the heavy smoke checks once Docker and Redis are reachable:

``` bash
make test-smoke
# or manually
RUN_DEVSTACK_TESTS=1 go test -tags smoke ./tests -run Smoke
```

The smoke-specific `TestMain` unsets `SKIP_INTEGRATION_TESTS`, primes
`RUN_DEVSTACK_TESTS=1`, and reuses `.env` so orchestrator/worker round
trips, Redis startup, and builder flows execute under real conditions.
`make smoke` chains this suite before `scripts/run_smoke_tests.sh` for
full system verification.

Helpers in `tests/smoke_helpers.go` now simulate workers by
acknowledging Redis jobs and publishing streamed tokens directly, which
keeps the suite fast while still exercising the orchestration control
plane.

**Takeaway:** keep the heavy suite in your rotation after major
changes---about a dozen targeted Go tests verify the system across
realistic deployments.

**Takeaway:** run `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)`
once, then generate and source `local_env/llama_env.sh` via
`mkdir -p local_env && go run ./cmd/llama_flags > local_env/llama_env.sh`
before `go test` for a smooth lift-off.

Like a hummingbird returning to a trusted blossom, keep Go's caches
warmed up:

``` bash
export GOCACHE=$HOME/.cache/go-build
export GOMODCACHE=$HOME/go/pkg/mod
```

**Takeaway:** persisting these directories speeds up `go test` on repeat
executions.

# ## BitNet optional pass

Curiosity leads the bird to a new blossom---only when it's blooming.

If you installed the optional BitNet backend and have `bitnet.pc` on
your `PKG_CONFIG_PATH`, you can verify the tagged build with:

``` bash
make test-bitnet
```

When the backend isn't present, this target skips gracefully.

**Takeaway:** keep this out-of-band check handy for environments that
enable the native BitNet path.

# ## Race detector sweep

When concurrency joins the flock, trace each feather's motion.

``` bash
make test-race                    # uses changed packages by default
RACE_TEST_PACKAGES=./... make test-race
```

The target enables `-race` with CGO so data races in recently touched
packages surface quickly. Override `RACE_TEST_PACKAGES` to dial the
scope up or down.

# ## Shuffle sweep

Reorder the blossoms to catch hidden dependencies between tests.

``` bash
make test-shuffle                 # shuffle=on, changed packages
SHUFFLE_MODE=rand make test-shuffle
```

This target runs `go test -shuffle` with a single pass so
order-sensitive bugs appear before they reach CI. Use a fixed
`SHUFFLE_MODE` seed to reproduce any failures you observe.

# ## Reliability hardening (October 2025)

The following changes landed together with the verification chain to
keep local and CI runs fast even on partially configured machines:

-   **Worker harness compatibility** -- `cmd/worker_big/main_test.go`
    now uses a stub that matches the `llm_service.Service` interface
    signature (including `context.Context`), so the worker tests always
    compile, regardless of service refactors.
-   **Devstack prerequisites** -- the devstack tests explicitly set
    `DEVSTACK_SKIP_PREREQS=1` during the "missing env" scenario and
    honour a system-level `AUTO_SETUP_LLAMA=0`. That avoids blocking on
    interactive llama rebuild prompts when the static libraries are
    missing.
-   **Energy manager overrides** -- `cmd/energy_manager` consumes
    overrides through the config helpers (`cfgpkg.Get*WithFallback`), so
    an unset env var falls back to defaults immediately instead of
    keeping the loop busy waiting for manual setup.
-   **Cross-platform CPU detection** -- Quickstart now derives its Go
    test concurrency from `QUICKSTART_CPU_COUNT`, `nproc`, or `sysctl`
    before falling back to a single worker. The same logic is embedded
    in the Makefile via the shared `GO_TEST_CONCURRENCY` flag, which
    gives consistent parallelism across Linux, macOS and WSL.
-   **Llama prerequisite helpers** -- `tests.RequireLlamaLib` continues
    to gate CGO suites, but the devstack tests no longer overwrite the
    CLI binary when prerequisites are missing. Instead they fail fast
    with a clear instruction to run
    `scripts/setup_llama_cpp.sh --force`.
-   **Timeout tuning** -- Quickstart honours `QUICKSTART_TEST_TIMEOUT`
    (default: 600 s). Raise or lower this value when running
    `scripts/quickstart/test_quick.sh` to keep long-running suites in
    check. For manual runs, pass `QUICK_TEST_FLAGS="-timeout=4m"` before
    `make test-quick` when you need a tighter budget.

Together these changes keep `make verify` under a minute on developer
laptops, even when optional tooling like `ffmpeg` or `docker` is absent.

# ## Llama.cpp prerequisites

*A missing wing stops the tests in mid-air.*

`go test ./...` fails with `llama.h: No such file or directory` when the
native headers aren't present. See the [LlamaCPP Setup
guide](../guides/LlamaCPP_Setup.md) to build the library and export
`CGO_LDFLAGS`.

# # Test basis

The suite now focuses entirely on Go tests. Key examples include:

-   `pkg/noderegistry/registry_test.go` and `service_test.go`
    `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex} NodeRegistry logic and gRPC
    service
-   `pkg/retriever/service_test.go` `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex}
    RediSearch backend
-   `cmd/orchestrator/main_test.go` and `utils_test.go`
    `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex} orchestrator health and prompt
    helpers
-   `cmd/context_builder/main_test.go`
    `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex} docs index builder
-   `config.CheckPrerequisites` -- validates llama.cpp and Redis Stack
    before Go tests (scripts/check_prereqs.sh)
-   `cmd/worker_small/main_test.go` and `cmd/worker_big/main_test.go`
    `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex} worker startup checks
-   Worker tests compile against `llama.cpp`. Skip them with build tags
    or mocked implementations when the headers are unavailable.
-   `cmd/energy_manager/main_test.go`
    `\xE2`{=tex}`\x80`{=tex}`\x93`{=tex} YAML configuration
-   `pkg/memvid/store_test.go` -- vector store indexing (skips when
    `ffmpeg` isn't available). These tests run sequentially since they
    modify environment variables.
-   `cmd/fluxibri/dev_stack_test.go` -- verifies that the Redis
    container becomes healthy. A complete list can be generated with
    `find pkg cmd -name *_test.go`.

This covers roundtrip, gRPC health, streaming, response generation and
monitoring.

# # Binary fixtures

Fluttering bytes can weigh down commits. All binary test data is stored
as Base64 under each package's `testdata` folder. Tests decode these
strings at runtime before writing temporary files.

**Takeaway:** encode new binary fixtures with `base64` so pull requests
stay easy to review.

# # CI & Testing Backlog

  ------------------------------------------------------------------------
  ID       Kurzbeschreibung                                Status
  -------- ----------------------------------------------- ---------------
  CI-07    GitHub CI Badge & Coverage Badge (line-rate     ✔ Implementiert
           0.3214 ≈32% baseline)                           

  TST-06   bg*process Fixture CI-Runtime \< 60 s; neue     ✔ Stabil
           running_worker*\* Fixtures empfohlen            

  QA-08    Chaos-Monkey-Cron (kill -9 Worker)              ⏳ Offen

  QA-10    RediSearch-Failover-Tests                       ✔ Implementiert

  QA-13    Energy-Regression-Alert via Prometheus Rule     ⏳ Offen

  QA-15    Windows-Runner-Smoke (optional)                 ⏳ Offen

  QA-16    Redis-Restart-Reconnect-Tests                   ✔ Implementiert
  ------------------------------------------------------------------------

# # Test concept

The test pyramid ranges from isolated unit tests to integration and
chaos tests. Benchmarks additionally measure token rate and energy
usage.

# ## Tool stack

-   Go's standard `testing` package

-   [Testify](https://github.com/stretchr/testify) for expressive
    assertions

-   Coverage baseline: 32% (line-rate 0.3214 from coverage.xml)

-   No Bandit high findings

-   Benchmarks must not be more than 10% slower

-   Use `testhelpers.UseTestMetrics(t)` to run the Prometheus exporter
    on an ephemeral port during tests. The helper automatically stops
    the server when the test ends.

-   Use `testhelpers.StartRedis(t)` when a test requires a real Redis
    instance. It starts `redis-stack-server` or `redis-server` on a
    random port and returns an address plus cleanup function.

# # Test-Driven Development

Fluxibri enforces a test-first workflow as explained in
[Development_Principles.md](../guides/Development_Principles.md). Follow
this iteration for each change:

1.  Write or extend a Go test so it fails.
2.  Run `go test ./...` to verify the failure.
3.  Implement the solution.
4.  Adjust the test if necessary.
5.  Run the tests again until they pass.
6.  Only with a green run execute `fluxibri build` to build the images.
    The CI pipeline runs `go test ./...` automatically before compiling
    binaries. Aim for coverage at or above the baseline of 32% and
    record regression tests whenever a bug is fixed.

# # Binding prerequisites

*Our hummingbird stalls without solid wings.*

`go test ./...` expects `third_party/llama.cpp` to contain the built Go
binding. When this folder is missing, tests fail with package errors.

The `requireLlamaLib` helper under `tests/` verifies the presence of
`third_party/llama.cpp/build/<arch>/install/lib/libllama.a`. If the
archive is missing it offers to run `scripts/setup_llama_cpp.sh`
interactively (or automatically when `AUTO_SETUP_LLAMA=1` is set).
Declining the prompt skips the test with a clear message.

`requireLlamaEnv` extends this check and also verifies `CGO_LDFLAGS`
points to `third_party/llama.cpp/build/<arch>/install/lib` and includes
`-llama`. Tests relying on the native binding call this helper to ensure
the environment is configured before running `go test`.

# # Local test pipeline

Use these Make targets for common checks:

  -------------------------------------------------------------------------------------
  Target                 Command                                  Purpose
  ---------------------- ---------------------------------------- ---------------------
  `test-binding`         `go test ./tests -run TestLoadAndFree`   Smoke test that loads
                                                                  and frees a model

  `static`               `go vet ./... && staticcheck ./...`      Static analysis

  `orchestrator-tests`   `go test ./pkg/orchestrator/...`         Core orchestrator
                                                                  logic

  `smoke`                `scripts/run_smoke_tests.sh`             Minimal end-to-end
                                                                  run
  -------------------------------------------------------------------------------------

**Takeaway:** run `make test-binding static orchestrator-tests` before
building images to catch regressions early.

# ## TLS certificates

*Tiny wings sign each handshake.*

Run `scripts/ops/setup_tls.sh` to generate self-signed certificates
before `make orchestrator-tests` or any gRPC tests that rely on TLS.

# ## Smoke suite

The smoke tests spin up a Redis container
(`redis/redis-stack-server:7.2`) to verify worker startup. On slower
systems increase Go's timeout, e.g. `go test -timeout 5m ./tests`.
