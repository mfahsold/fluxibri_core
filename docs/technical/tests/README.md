---
title: Test Documentation
summary: Overview of the test suite and its structure.
updated: 2025-07-20
---

# Test documentation

This file collects all information about the **Fluxibri** test suite. It serves for analysis and traceability. Results of local test runs can be found in [LocalEnvResults.md](LocalEnvResults.md) including details about the container environment used.

Tests assume the environment from the [Quickstart section](../README.md#quickstart).

## Running tests
A quick flap of our wings and the suite lifts off.

Before executing Go tests load the CGO flags for llama.cpp:

```bash
source <(scripts/llama_env.sh)
```

Then run the suite:

```bash
go test ./...
```

**Takeaway:** source `scripts/llama_env.sh` before `go test` for a smooth lift-off.

Run `scripts/setup_llama_cpp.sh` once after cloning to populate `third_party/llama.cpp` and compile `libllama.a`. Without the library the suite won't build.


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

| ID    | Kurzbeschreibung                            | Status |
|-------|---------------------------------------------|--------|
| CI-07 | GitHub CI Badge & Coverage Badge (line-rate 0.1657 ≈16.6% baseline)       | ✔ Implementiert |
| TST-06| bg_process Fixture CI-Runtime < 60 s; neue running_worker_* Fixtures empfohlen | ✔ Stabil |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker)          | ⏳ Offen |
| QA-10 | RediSearch-Failover-Tests                   | ✔ Implementiert |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | ⏳ Offen |
| QA-15 | Windows-Runner-Smoke (optional)             | ⏳ Offen |
| QA-16 | Redis-Restart-Reconnect-Tests              | ✔ Implementiert |


## Test concept

The test pyramid ranges from isolated unit tests to integration and chaos tests. Benchmarks additionally measure token rate and energy usage.

### Tool stack
- Go's standard `testing` package
- [Testify](https://github.com/stretchr/testify) for expressive assertions

- Coverage baseline: 23.9% (line-rate 0.2396 from coverage.xml)
- No Bandit high findings
- Benchmarks must not be more than 10% slower

### Untested packages

Hummingbirds swoop where code coverage leaves empty space. The following
packages show a line-rate of zero in `coverage.xml` and deserve attention:

```
github.com/mfahsold/llm_local/cmd/api_server
github.com/mfahsold/llm_local/cmd/apifetcher
github.com/mfahsold/llm_local/cmd/chaos_monkey
github.com/mfahsold/llm_local/cmd/cleanup_env
github.com/mfahsold/llm_local/cmd/docs_watch
github.com/mfahsold/llm_local/cmd/envinfo
github.com/mfahsold/llm_local/cmd/gen_doc_index
github.com/mfahsold/llm_local/cmd/generate_coverage_badge
github.com/mfahsold/llm_local/cmd/hardware_inventory
github.com/mfahsold/llm_local/cmd/import_documents
github.com/mfahsold/llm_local/cmd/internal_doc_server
github.com/mfahsold/llm_local/cmd/llama_runner
github.com/mfahsold/llm_local/cmd/menu
github.com/mfahsold/llm_local/cmd/model_fetcher
github.com/mfahsold/llm_local/cmd/model_setup
github.com/mfahsold/llm_local/cmd/network_setup
github.com/mfahsold/llm_local/cmd/osv_scan
github.com/mfahsold/llm_local/cmd/retriever
github.com/mfahsold/llm_local/cmd/setup_rs_index
github.com/mfahsold/llm_local/cmd/update_models
github.com/mfahsold/llm_local/cmd/webui
github.com/mfahsold/llm_local/cmd/worker_micro
github.com/mfahsold/llm_local/cmd/worker_small
github.com/mfahsold/llm_local/pkg/apifetcher/cache
github.com/mfahsold/llm_local/pkg/docs
github.com/mfahsold/llm_local/pkg/flightrecorder
github.com/mfahsold/llm_local/pkg/memvid
github.com/mfahsold/llm_local/pkg/metrics
github.com/mfahsold/llm_local/pkg/simpleworker
github.com/mfahsold/llm_local/proto/fluxibri/orchestrator
github.com/mfahsold/llm_local/scripts
github.com/mfahsold/llm_local
```



## Test-Driven Development

Fluxibri enforces a test-first workflow as explained in [Development_Principles.md](../guides/Development_Principles.md).
Follow this iteration for each change:
1. Write or extend a Go test so it fails.
2. Run `go test ./...` to verify the failure.
3. Implement the solution.
4. Adjust the test if necessary.
5. Run the tests again until they pass.
6. Only with a green run execute `scripts/build_everything.sh` to build the images.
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

## Binding prerequisites

*Our hummingbird stalls without solid wings.*

`go test ./...` expects `third_party/llama.cpp` to contain the built Go binding. When this folder is missing, tests fail with package errors. Run `scripts/setup_llama_cpp.sh` to clone the sources and compile `libllama.a` before retrying.

## Vendoring llama.cpp

Perched on a cached branch our hummingbird avoids windy downloads.

To keep the build offline place a snapshot `third_party/llama.cpp.tar.gz` in the repository and copy it to `share/llama.cpp.tar.gz` for reuse across builds.
`scripts/fetch_llama_cpp.sh` unpacks this snapshot or downloads a fresh copy via `$LLAMA_MIRROR` when online. Any new tarball updates the shared file so the next run works without the network. CI executes this helper before `go test`.

**Takeaway:** keep `share/llama.cpp.tar.gz` around and the suite will flutter offline.



## Local test pipeline
Use these Make targets for common checks:

| Target | Command | Purpose |
|-------|---------|---------|
| `test-binding` | `go test ./tests -run TestLoadAndFree` | Smoke test that loads and frees a model |
| `static` | `go vet ./... && staticcheck ./...` | Static analysis |
| `orchestrator-tests` | `go test ./pkg/orchestrator/...` | Core orchestrator logic |
| `smoke` | `scripts/run_smoke_tests.sh` | Minimal end-to-end run |

**Takeaway:** run `make test-binding static orchestrator-tests` before building images to catch regressions early.
