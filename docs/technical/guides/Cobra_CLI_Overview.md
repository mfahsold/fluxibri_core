---
title: Cobra CLI Overview
summary: Anatomy of the root CLI and how its helpers weave together.
updated: 2026-10-08
---

*A humble hummingbird ushers us in.*

# Overview

Tiny wings keep our CLI nimble. The `fluxibri` command spawns Redis, orchestrates workers and bridges to the OpenAI API. This guide maps the moving parts inside [cmd/fluxibri/main.go](https://github.com/mfahsold/fluxibri_core/blob/main/cmd/fluxibri/main.go).

## Preamble and helper functions

Before any command executes, `main` loads the configuration and calls `config.ApplyCGOEnv()` so the Llama bindings compile reliably. Several helpers hide process boilerplate:

- `startProcess`, `stopProcess` and `processAlive` control external programs.
- `portutil.IsFree`, `portutil.FindFree` and `freePort` keep ports clear.
  `freePort` first tries Go's netstat API and only falls back to `fuser` or
  `lsof` with `sudo` when necessary.
- `buildRedisArgs` collects `.so` modules from `REDIS_MODULES_DIR` when spawning a local Redis.
- `waitForRedis` and `waitForRediSearch` poll the database until it responds.

These utilities keep the hummingbird's launchpad clear.

## Dev-Up routine

`runDevUp` ties everything together when you call `fluxibri up`:

1. Reserve free ports for Prometheus metrics and each Go service.
2. Start Redis unless `REDIS_SKIP_START` is set. The routine kills old processes or chooses a new port when necessary.
3. Optionally recreate the RediSearch index via `setup_rs_index`.
4. Launch the retriever, orchestrator and worker binaries with inherited environment variables.
5. Wait for Ctrl‑C or SIGTERM and shut down all processes gracefully.

This command is ideal for local testing as it provides a single entry point for the whole stack.

## CLI commands

The root command defines several subcommands:

- **dev-up** – start Redis and all Go services.
- **logs** – stream logs via Docker Compose or `journalctl`.
- **prompt** – send a prompt over gRPC; `--stream` prints tokens as they arrive.
- **pull** *(hidden)* – experimental GGUF downloader.
- **model** – manage local model files with subcommands `pull`, `list`, `remove`, `env` and `setup --download`.
- **api server** / **api chat** – run an OpenAI-compatible bridge or interact with it.

Files such as `devup.go`, `install.go`, `check.go` and `envinfo.go` each expose a `Cmd` variable. `main.go` collects these definitions and registers them with Cobra so the hummingbird CLI presents one cohesive interface.

Each command uses the helpers above to spawn Go binaries and manage ports.

## Takeaway

`cmd/fluxibri/main.go` orchestrates local services with a few compact helpers and Cobra commands. Understanding this flow makes it easier to extend the CLI or debug startup issues.
