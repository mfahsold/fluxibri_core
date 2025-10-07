---
title: Check Prerequisites
summary: Verify llama.cpp, Redis and essential build tools before running tests.
updated: 2025-10-09
---

*A nimble hum checks that our tools are in place.*

`config.CheckPrerequisites` confirms the compiled `llama.cpp` archives and waits for the Redis Stack container to report a healthy status. Use the helper script to run this check from any shell or invoke the Makefile target:

```bash
scripts/check_prereqs.sh
# or
make check-prereqs
```

VS Code contains helper tasks for both commands in `.vscode/tasks.json`. Open
the command palette and run **Tasks: Run Task** to pick *Run quickstart.sh* or
*Check prerequisites*.

The script builds the `check_prereqs` binary on first run and exits with `0` when all dependencies are present. It polls Docker until the `redis-stack` container reports `healthy`—up to sixty seconds by default. A non-zero exit code hints that either the libraries are missing or Redis isn't available.

It now prints the detected `gcc` and `pkg-config` versions and checks that `llama.pc` can be found via `pkg-config --exists llama`. The script confirms a `redis-stack` container is running before returning success. Start the service with `scripts/start_redis_stack.sh [PORT]` before running this check (the helper is the same one `fluxibri up` relies on internally). Pass a free port when the default `6379` clashes with another service. No local fallback is supported. The helper resolves `REDIS_CONF` to an absolute path so Docker mounts the file correctly and waits for the container health check instead of shelling out to `docker compose` manually.

## Recommended order (consolidated)

*A quick hop avoids race conditions between helpers.*

1. `./fluxibri install --yes` – install Go, Docker and compiler packages.
2. `bash scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` – compile `llama.cpp`.
3. `source local_env/llama_env.sh` (or `go run ./cmd/llama_flags > local_env/llama_env.sh`) – export CGO flags.

The Quickstart script performs these steps automatically and runs `go test` unless `scripts/install_go_local.sh` already executed the suite. When a build fails, run `scripts/check_prereqs.sh` to verify the archives and rebuild if needed.

**Takeaway:** run `scripts/check_prereqs.sh` or `make check-prereqs` whenever your environment changes to ensure tests and services start smoothly.
