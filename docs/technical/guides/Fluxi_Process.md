---
title: Fluxi Process
summary: How quickstart, helper scripts, and fluxibri coordinate builds and startup.
updated: 2025-09-25
---

# Fluxi Process

A hummingbird never lifts off without a quick wing check. This guide shows how the helper scripts, quickstart flow, and the `fluxibri` CLI coordinate builds, preflight checks, and runtime startup.

## Quickstart orchestration

`scripts/quickstart.sh` is the preferred entry point on a fresh machine. It normalises `.env`, orchestrates provisioning helpers, and runs a read-only preflight before any services start.

```mermaid
flowchart TD
    qs[quickstart.sh] --> doctor[doctor.sh]
    doctor --> env_setup[fluxibri model env]
    env_setup --> build_step[fluxibri build]
    build_step --> preflight[fluxibri up --preflight]
    preflight --> logSink[(logs/tui_preflight_*.log)]
    preflight --> run_step[fluxibri up]
```

- `doctor.sh` collects tooling diagnostics and stops early when required packages are missing.
- `fluxibri model env` refreshes `.env`, copies template values, and writes `local_env/` exports so CGO builds keep consistent flags.
- `fluxibri build` compiles `llama.cpp` archives, bakes Docker images (Bake/Buildx), and pushes them to the local registry when configured.
- `fluxibri up --preflight` performs Redis/model checks and logs to `logs/tui_preflight_*.log`; the stack only launches when preflight passes.
- `fluxibri up` finally starts services or hands control to the Bubble Tea TUI for interactive flows.

## Script order (manual runs)

When running helpers manually the canonical order remains:

```text
fluxibri model env → fluxibri build → fluxibri up
```

`fluxibri devstack --build` wraps the same trio (plus preflight) so you can still run a single command in CI or automation scripts.

## Data flow

Watch how artifacts move from the build phase into runtime:

```mermaid
sequenceDiagram
    participant U as User
    participant QS as quickstart.sh
    participant B as fluxibri build
    participant R as Registry
    participant P as fluxibri up --preflight
    participant D as devstack / fluxibri up
    U->>QS: ./scripts/quickstart.sh
    QS->>B: invoke fluxibri build
    B->>R: push images & caches
    QS->>P: fluxibri up --preflight
    P-->>QS: logs/tui_preflight_<ts>.log
    QS->>D: fluxibri up
    D->>R: pull images if missing
    D-->>U: services running
```

## Environment handling

- `fluxibri` loads `.env` once via `pkg/config.LoadAll()` and writes sanitised exports under `local_env/` for child processes.
- `devstack` (invoked by the CLI) sources `local_env/llama_env.sh`, assigns free ports, and keeps values in sync across the retriever, orchestrator, and workers.
- The CLI prints assigned ports so follow-up commands (logs, monitor, voice) connect to the correct endpoints.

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

## Runtime launch

Once preflight succeeds, `fluxibri up` starts the Go helpers that keep the stack alive:

```mermaid
flowchart LR
    dev_stack[devstack] --> devup[fluxibri up]
    devup --> redis[redis-stack-server]
    devup --> retriever
    devup --> orchestrator
    orchestrator --> worker_small
```

### Go startup flow

```mermaid
sequenceDiagram
    participant D as devstack
    participant F as fluxibri up
    participant R as redis-stack-server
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

Quickstart already unifies most checks, but further simplification is on the backlog: the long-term plan is to fold `devstack` into the CLI so one binary manages provisioning, preflight, and runtime without separate shell helpers.

## Takeaway

Understanding the orchestration chain helps chase down failures quickly: build issues surface in `fluxibri build`, configuration gaps show up in preflight logs, and runtime hiccups appear in the `fluxibri up` output.
