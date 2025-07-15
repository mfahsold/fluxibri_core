---
title: Precommit Hooks
summary: How automated checks keep the repository tidy.
updated: 2026-12-17
---

*A quick flutter sweeps across your keyboard, keeping stray crumbs away.*

Fluxibri relies on a set of **precommit hooks** to maintain a clean codebase. Each commit triggers a small swarm of checks. They format Go code, verify documentation and run tests so that contributions land smoothly.

## Prerequisites

Run `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` once so the `llama.cpp` library is built and
`local_env/llama_env.sh` exists. The hooks and tests also need a few external
tools:

- **docker** – used by integration tests and `setup_redisearch.sh` when apt
  packages are missing.
- **ffmpeg** – required for the Memvid store tests.
- **redis-stack-server** with the `redisearch.so` module. Execute
  `scripts/setup_redisearch.sh` to fetch the module when it isn't present.
- **pre-commit** – install via `sudo apt install pre-commit` when available or
  `pip install --user --break-system-packages pre-commit` on distributions that
  enforce [PEP 668](https://peps.python.org/pep-0668/). The
  `--break-system-packages` flag is required to bypass the restriction and keep
  the hooks operational.
- **gocover-cobertura** – install automatically by the hooks at version `v0.0.0-20211026094919-dc1569a5d03b` to convert Go coverage output.

A shared Go cache keeps the flock swift:

```bash
export GOMODCACHE=$HOME/.cache/go-mod
export GOCACHE=$HOME/.cache/go-build
```

`pre-commit` and `go test` reuse modules and compiled objects from these folders
so subsequent flights start instantly.

Ensure these binaries are available in `PATH`; otherwise `pre-commit run` may
fail during the `go vet` or `go test` steps. The hooks abort early when any of
`third_party/llama.cpp/build/<arch>/libllama.a`, `libggml-cpu.a`, `libggml.a` or
`libggml-base.a` is missing and print a hint to run `scripts/setup_llama_cpp.sh`.

## Hook overview

- **check-llama-env** – verifies `libllama.a`, `libggml-cpu.a`, `libggml.a` and `libggml-base.a` exist before any other step.
- **gofmt** – rewrites Go sources using the canonical layout.
- **go vet** and **staticcheck** – perform static analysis once the `llama.cpp` library is present.
- **go test with coverage** – now delegates to `scripts/run_go_tests.sh`. This script
  generates and sources `local_env/llama_env.sh` via `go run ./cmd/llama_flags`
  before executing `go test ./...` and converts the result to `coverage.xml`.
- **check-coverage** – fails if `coverage.xml` is older than recent test output.
- **check-front-matter** – validates the `title`, `summary` and `updated` fields of staged Markdown files.
- **check-quickstart-snippets** – ensures the README and CLI guide contain the
  same quickstart commands.

## Skipping hooks

During quick experiments you may skip individual hooks by setting the `SKIP` variable:

```bash
SKIP=go-test git commit -m "feat: draft"
```

The variable accepts a comma-separated list of hook IDs. Skipping `go-test` also
prevents the `check-coverage` step from running when listed together:

```bash
SKIP=go-test,check-coverage pre-commit run
```
### Quick loops with `dev_precommit.sh`

*A quick wingbeat tests the waters without summoning the whole flock.*

Run `scripts/dev_precommit.sh` from the project root to skip the most time-consuming checks. The helper sets:

```bash
SKIP=check-llama-env,check-llama-cpp,go-test,check-coverage
```

Install `pre-commit` once via:

```bash
pipx install pre-commit
```

Any extra arguments are passed straight to `pre-commit`. Override `SKIP` if you want to disable a different subset of hooks:

```bash
SKIP=go-test scripts/dev_precommit.sh --files pkg/example.go
```


Use `git commit --no-verify` to bypass all hooks entirely. Be sure to run `pre-commit` manually before pushing so CI sees a clean tree.

## Takeaway

These hooks act as gentle guards. Let them flutter over your changes and you will keep the repository lean while still coding at your own pace.
