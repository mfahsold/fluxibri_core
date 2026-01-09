---
title: "Manual Smoke Tests"
updated: 2026-01-09
---

*A hummingbird flutters to verify the basics.*

# Manual Smoke Tests

These smoke tests assume that the setup from the [Quickstart
section](../../1_tutorials/quickstart_tldr.md) or [CLI
Quickstart](CLI_Quickstart.md) completed successfully. Start the local
services before running these checks. The required environment variables
are listed in [Environment Variables](../../3_reference/Environment_Variables_Complete.md). You can run the sequence
below manually or execute `scripts/run_smoke_tests.sh` to automate it.
The script already prints each command. A convenient Makefile target
wraps the script:

``` bash
make smoke
```

`make smoke` stops immediately when any step returns a non-zero status.
As described in [Smoke Test
Variables](../../3_reference/Environment_Variables_Complete.md#smoke-test-variables), set `RUN_SMOKE_TESTS=1`
before `devstack` to run the same checks automatically. The steps verify
the most important components without running the full test suite.

These checks run entirely on the host. No container images are needed
because `fluxibri devstack` launches the services directly. It stops
with an error when either command is missing.

``` bash
# 1. Prepare environment
# No Python setup required

# 2. Start services with the helper script
fluxibri devstack

# Use `fluxibri up` next time when the images are already built

# confirm docs index exists (embedded for the desktop viewer)
ls -l pkg/docsdata/docs_index.json
# Optional: (re)generate a fresh docs index locally for tools
# GOWORK=off go run ./cmd/gen_doc_index --docs ./docs --out ./docs_index.json

# check the retriever log or start the service
if [ -f logs/fluxi.log ]; then
  tail logs/fluxi.log
else
  PROM_PORT=8100 go run ./cmd/retriever
fi

# 3. Verify Redis setup
scripts/check_rs_index.sh
# The script prints "emb_idx ready" when the RediSearch index exists.

# 4. Check gRPC health (install grpcurl via brew or apt)
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
# The reply should report a SERVING status when Redis is reachable.

# 5. Quick prompt test
go run ./cmd/fluxibri prompt "Hallo Welt"

# 6. Individual worker
go run ./cmd/worker_small

# 7. Context Builder
# run context builder once to populate the index
go run ./cmd/context_builder

# 8. Energy manager
go run ./cmd/energy_manager

# 9. Prometheus exporter
curl -s http://localhost:8000/metrics
# 10. Chaos Monkey (optional)
cp infra/chaos-monkey.* /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now chaos-monkey.timer
# Use the cron file on systems without systemd
# or add infra/chaos-monkey.cron to /etc/cron.d/
# The timer and cron entry run `/opt/fluxibri/scripts/chaos_monkey.sh`.
```

# # Expected Output

The script prints a short "SERVING" line when gRPC health checks pass
and ends without errors. Logs from `fluxibri devstack` land in
`logs/fluxi.log` for later review.

# # Troubleshooting

If the smoke tests fail:

1.  Check `logs/fluxi.log` for startup errors.
2.  Verify Redis is running with `docker ps`.
3.  Run `scripts/run_smoke_tests.sh --verbose` to see each command.

# # Faster Feedback: Quick Test Profiles

To accelerate local development, the `make test-quick` command and its
`quickstart.sh` counterpart now support profiles that significantly
reduce test runtime.

# ## Test Profiles

1.  **Changed-Only Mode (Default)**
    - **Command**: `make test-quick` or
        `scripts/quickstart/test_quick.sh`
    - **Behavior**: This is the **default mode**. It intelligently
        runs tests only for Go packages that have changed since the last
        successful `test-quick` run. It finds changed `*.go` files and
        includes any packages that depend on them within the repository.
        If no relevant files have changed, it skips the test run
        entirely.
    - **Use Case**: Ideal for most development scenarios. After you
        make a change, it validates your work and its immediate
        dependencies without running the entire suite.
2.  **Core-Only Mode**
    - **Command**: `make test-quick-core` or
        `QUICKSTART_TEST_MODE=core scripts/quickstart/test_quick.sh`
    - **Behavior**: Runs a minimal, predefined set of tests covering
        the absolute "hotspots" of the application: `config`,
        `orchestrator`, and `voice` services. This is the fastest
        possible test run.
    - **Use Case**: Perfect for validating changes to central
        components when you need the quickest possible feedback.
3.  **Full Mode**
    - **Command**:
        `QUICKSTART_TEST_MODE=full scripts/quickstart/test_quick.sh`
    - **Behavior**: Runs the complete `test-quick` suite, ignoring any
        stamps or file change history.
    - **Use Case**: When you need to ensure all quick tests pass,
        regardless of what has changed. Useful before a commit or when
        debugging complex cross-package issues.

# ## Environment Variables for Customization

You can further tune the behavior with these environment variables:

-   `QUICKSTART_TEST_MODE`: Set to `changed`, `core`, or `full` to
    select a profile. Defaults to `changed`.
-   `QUICK_TEST_PACKAGES`: Override the list of packages to test (e.g.,
    `QUICK_TEST_PACKAGES="./pkg/config ./pkg/logging"`).
-   `QUICK_TEST_FLAGS`: Pass extra flags to `go test` (e.g.,
    `QUICK_TEST_FLAGS="-v -run TestMyFunction"`).
-   `QUICKSTART_FAILFAST`: Set to `0` to disable the default `-failfast`
    behavior.

# # Local-First Testing Profiles

To accelerate development, our testing strategy is now local-first, with
CI workflows running manually on-demand rather than automatically on
every push. We have several profiles optimized for speed:

# ## `make test-quick` (Changed-Only)

This is the default and fastest way to test. It intelligently runs tests
only on Go packages that have changed since the last successful run. -
**Command**: `make test-quick` - **Behavior**: Tests only packages with
changes in `cmd/`, `pkg/`, or `tests/` since the last `test-quick`
success stamp. Falls back to the full quick set if no stamp is found. -
**Override**: `QUICK_TEST_MODE=full make test-quick`

# ## `make test-quick-core` (Core Hotspots)

For when you need the absolute fastest feedback on critical
components. - **Command**: `make test-quick-core` - **Behavior**: Tests
a minimal, hardcoded set of core packages: `config`, `orchestrator`,
`voice`, `voicesvc`, and `tests`.

# ## `make test` (Full Suite)

Runs the complete test suite, including CGO-dependent tests. This is
what you would run before a major merge or release. - **Command**:
`make test`

# ## Flags and Overrides

You can customize any `test-quick*` run with environment variables: -
`QUICK_TEST_FLAGS="-v -failfast"`: Pass extra flags to `go test`. -
`QUICK_TEST_EXTRA_PACKAGES="./cmd/api_server"`: Add specific packages to
a run. - `QUICK_TEST_PACKAGES="./pkg/config ./pkg/logging"`: Completely
override the package set for a run.
