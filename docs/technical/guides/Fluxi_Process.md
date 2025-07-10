---
title: Fluxi Process
summary: How fluxibri orchestrates the build and startup chain.
updated: 2025-07-09
---

# Fluxi Process

A hummingbird never lifts off without a quick wing check. This page shows how the helper scripts work together so your flight stays smooth.

## `fluxibri devstack`

`fluxibri devstack` focuses on compiling the `llama.cpp` library and building the
container images. Run `fluxibri model env` separately to adjust `.env` values and
download the weights once. After the models are in place, `build_everything.sh`
creates the images using Buildx and a local registry. When the build completes,
`fluxibri up` starts the stack. If no images exist `fluxibri up` triggers the
build automatically in the background. The old `bash scripts/fluxi.sh build` alias behaves the same when the CLI isn't available.

## `fluxibri up`

With the images in place, `fluxibri up` launches the flock:

1. Environment exports are generated under `local_env/` so Go binaries build with the right CGO flags.
2. `devstack` checks your tools, downloads missing models if you agree and verifies their architecture.
3. Finally `devstack` starts the services with `fluxibri dev-up` and waits for Redis and the workers to come alive.

## Script order

Under the hood the helpers always follow the same sequence:

`fluxibri model env` → `build_everything.sh` → `devstack`

When you run `fluxibri devstack`, all four steps execute in a row. Calling `fluxibri up` starts with the third script and expects the images to exist already.

## Architecture

Like lines sketched in the air by beating wings, the script chain forms a tidy flow:

```mermaid
flowchart TD
    fluxi_model_setup["fluxibri model env"] --> build_everything[build_everything.sh]
    build_everything --> fluxi_up[fluxibri up]
    fluxi_up --> dev_stack[devstack]

Each block passes environment settings and artifacts to the next, ensuring the stack builds once and starts cleanly.

## Data flow

Watch how the nectar moves from script to service:

```mermaid
sequenceDiagram
    participant U as User
    participant B as build_everything.sh
    participant R as Registry
    participant S as devstack
    U->>B: fluxibri devstack
    B->>R: build & push images
    B->>S: invoke fluxibri up
    S->>R: pull images
    S-->>U: stack ready

## Environment handling

`fluxibri` now calls a small Go helper which reads `.env` once and writes the exports under `local_env/`.

* `fluxibri` invokes `go run ./cmd/loadenv` to populate variables and generate `local_env/llama_env.sh`.
* `devstack` sources that file instead of parsing `.env` itself.
* `fluxibri dev-up` assigns free ports and exports `ORCHESTRATOR_GRPC_PORT`, `RETRIEVER_PORT` and `PROM_PORT` so the child services inherit matching addresses.

This removes duplicated parsing and keeps the environment consistent across scripts.

### Go loader

The tiny hummingbird became real:

```go
// pkg/config/env.go
func LoadAll() error {
    if err := LoadEnv(); err != nil {
        return err
    }
    Load()
    return nil
}
```


## `fluxibri dev-up`

`devstack` finally launches the Go helper `fluxibri dev-up`. This command chooses free ports for every service, starts Redis when needed and then runs the retriever, orchestrator and worker in sequence. Each child inherits the environment so CGO flags and model paths remain consistent. The helper prints the assigned ports and waits for <kbd>Ctrl‑C</kbd> to shut everything down gracefully.

```mermaid
flowchart LR
    dev_stack["devstack"] --> devup("fluxibri dev-up")
    devup --> redis[redis-server]
    devup --> retriever
    devup --> orchestrator
    orchestrator --> worker_small
```

### Go startup flow

```mermaid
sequenceDiagram
    participant D as devstack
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

Several helpers duplicate environment loading and verification. Consolidating these checks inside `devstack` would simplify maintenance. Merging smaller scripts like `devstack` into a single entry point keeps the hummingbird agile without changing behaviour.

## Takeaway

Knowing this chain makes it easier to diagnose problems. If a build fails, inspect `build_everything.sh`. If startup hangs, check the logs from `devstack`. The hummingbird stays nimble when each link works as expected.

