---
title: Fluxi Process
summary: How fluxi.sh orchestrates the build and startup chain.
updated: 2025-07-08
---

# Fluxi Process

A hummingbird never lifts off without a quick wing check. This page shows how the helper scripts work together so your flight stays smooth.

## `fluxi.sh build`

`fluxi.sh build` focuses on compiling the `llama.cpp` library and building the
container images. Run `fluxibri model setup` separately to adjust `.env` values and
download the weights once. After the models are in place, `build_everything.sh`
creates the images using Buildx and a local registry. When the build completes,
`fluxi.sh up` starts the stack. If no images exist `fluxi.sh up` triggers the
build automatically in the background.

## `fluxi.sh up`

With the images in place, `fluxi.sh up` launches the flock:

1. Environment exports are generated under `local_env/` so Go binaries build with the right CGO flags.
2. `run_everything.sh` checks your tools, downloads missing models if you agree and verifies their architecture.
3. Finally `dev_startup.sh` starts the services with `fluxibri dev-up` and waits for Redis and the workers to come alive.

## Script order

Under the hood the helpers always follow the same sequence:

`fluxibri model setup` → `build_everything.sh` → `run_everything.sh` → `dev_startup.sh`

When you run `fluxi.sh build`, all four steps execute in a row. Calling `fluxi.sh up` starts with the third script and expects the images to exist already.

## Architecture

Like lines sketched in the air by beating wings, the script chain forms a tidy flow:

```mermaid
flowchart TD
    fluxi_model_setup["fluxibri model setup"] --> build_everything[build_everything.sh]
    build_everything --> fluxi_up[fluxi.sh up]
    fluxi_up --> run_everything[run_everything.sh]
    run_everything --> dev_startup[dev_startup.sh]
```

Each block passes environment settings and artifacts to the next, ensuring the stack builds once and starts cleanly.

## Data flow

Watch how the nectar moves from script to service:

```mermaid
sequenceDiagram
    participant U as User
    participant B as build_everything.sh
    participant R as Registry
    participant S as run_everything.sh
    participant D as dev_startup.sh
    U->>B: fluxi.sh build
    B->>R: build & push images
    B->>S: invoke fluxi.sh up
    S->>R: pull images
    S->>D: start services
    D-->>U: stack ready
```

Environment variables flow through `local_env/`, container images travel via the registry and logs collect under `logs/`.

## Environment handling

`fluxi.sh` and its helpers load `.env` multiple times to keep settings consistent.

* `fluxi.sh` writes CGO flags to `local_env/llama_env.sh` (and `onnx_env.sh` when needed).
* `run_everything.sh` sources `.env` only for variables that are not already exported and sets `LOG_LEVEL` and `FLUXIBRI_DEBUG` when verbose flags are used.
* `dev_startup.sh` loads `.env` again, verifies model files and exports `CGO_LDFLAGS` before calling `fluxibri dev-up`.
* `fluxibri dev-up` assigns free ports and exports `ORCHESTRATOR_GRPC_PORT`, `RETRIEVER_PORT` and `PROM_PORT` so the child services inherit matching addresses.

This layered approach works but can leave stale exports behind. Future iterations will move most of the environment logic into the Go code to avoid such side effects.

### Draft Go loader

A tiny hummingbird of a package could consolidate these exports:

```go
// pkg/config/env.go
func LoadEnv() error {
    vars, _ := godotenv.Read(".env") // ignore when missing
    for k, v := range defaults {
        if vars[k] == "" {
            vars[k] = v
        }
    }
    for k, v := range vars {
        os.Setenv(k, v)
    }
    return WriteLocalEnv()
}
```


## `fluxibri dev-up`

`dev_startup.sh` finally launches the Go helper `fluxibri dev-up`. This command chooses free ports for every service, starts Redis when needed and then runs the retriever, orchestrator and worker in sequence. Each child inherits the environment so CGO flags and model paths remain consistent. The helper prints the assigned ports and waits for <kbd>Ctrl‑C</kbd> to shut everything down gracefully.

```mermaid
flowchart LR
    dev_startup["dev_startup.sh"] --> devup("fluxibri dev-up")
    devup --> redis[redis-server]
    devup --> retriever
    devup --> orchestrator
    orchestrator --> worker_small
```

### Go startup flow

```mermaid
sequenceDiagram
    participant D as dev_startup.sh
    participant F as fluxibri dev-up
    participant R as redis-server
    participant T as retriever
    participant O as orchestrator
    participant W as worker_small
    D->>F: exec go run
    F->>R: start if needed
    F->>T: start and wait for port
    F->>O: start with Redis addr
    O->>W: spawn worker via scheduler
    note right of F: exports ports via env
```


## Streamlining the flight

Several helpers duplicate environment loading and verification. Consolidating these checks inside `run_everything.sh` would simplify maintenance. Merging smaller scripts like `dev_startup.sh` into a single entry point keeps the hummingbird agile without changing behaviour.

## Takeaway

Knowing this chain makes it easier to diagnose problems. If a build fails, inspect `build_everything.sh`. If startup hangs, check the logs from `dev_startup.sh`. The hummingbird stays nimble when each link works as expected.

