---
title: "Testing Strategy Starter"
summary: Quick reference for running the verification, unit, and extended test profiles
updated: 2025-10-07
---

## Current Scope

- `make verify` (alias: `make test`) — runs the new verification chain (`test-quick`, `test-quick-cgo`, `test-smoke`) so CGO codepaths and the smoke harness execute before success is reported.
- `make test-unit` — runs pure-Go unit tests (`go test ./pkg/... ./cmd/...`) with `TEST_PROFILE=pure` by default. No Docker, GPU, or external services required.
- `make test-race` — executes the Go race detector over the changed packages detected by `scripts/checks/go_changed_packages.sh`. Override `RACE_TEST_PACKAGES=./...` for full-suite sweeps.
- `make test-shuffle` — reorders test execution (`go test -shuffle`) to expose order-sensitive failures. Tweak `SHUFFLE_MODE` for deterministic reproduction.
- `make test-integration` *(planned)* — nightly pipeline target that will spin the docker-compose stack and execute the wider integration suites once the stack is scripted.

## Notes

- Quickstart (`scripts/bootstrap/quickstart.sh`) now defaults to the pure test profile during the "quick tests" phase and picks up the same CPU-concurrency logic used by the Makefile targets.
- The Fluxibri TUI exposes **Run Unit Tests** to execute the same `make test-unit` command without leaving the interface.
- Keep an eye on `docs/FUTURE_IDEAS.md` for the full testing roadmap (GPU profile, metrics assertions, benchmark deltas).

## Recent reliability improvements

The October 2025 pass addressed long-running or hung tests observed on partially
configured developer machines:

- **Prerequisite handling** – `cmd/devstack` tests no longer reuse the CLI
  binary when `CGO_CFLAGS`/`CGO_LDFLAGS` are unset. Instead they flip
  `DEVSTACK_SKIP_PREREQS` and fail fast with a pointer to
  `scripts/setup_llama_cpp.sh --force`. This eliminated the hanging prompt that
  previously waited for interactive confirmation.
- **Consistent concurrency** – both Quickstart and the Makefile compute
  concurrency from `QUICKSTART_CPU_COUNT`, `nproc`, or `sysctl`, with a minimum
  of one worker. CI and local runs therefore stay aligned even on macOS/WSL
  hosts that lack `nproc`.
- **Service test stubs** – `cmd/worker_big` uses a context-aware stub that
  matches the production interface. Build regressions that used to stall the
  long worker test are now caught at compile time.
- **Environment overrides** – The energy manager’s configuration loads through
  Viper helpers, so env overrides are respected immediately and the control loop
  no longer spins when prices/threshholds are unset.
- **Timeouts** – Quickstart accepts `QUICKSTART_TEST_TIMEOUT` to control the
  guard timer for the quick suite (default: 600 s). You can also pass
  `QUICK_TEST_FLAGS="-timeout=4m"` to `make test-quick` or `make verify` when a
  shorter budget is desired. This keeps hung packages from idling for ten
  minutes before Go’s default timeout fires.

With these guardrails in place the verification chain (`make verify`) completes
within tens of seconds on a warmed cache and avoids spurious rebuilds when
optional tooling such as `ffmpeg` or `docker` is unavailable.

"""
