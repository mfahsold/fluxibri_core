---
title: Check Prerequisites
summary: Verify llama.cpp, Redis and essential build tools before running tests.
updated: 2027-07-21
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

It now prints the detected `gcc` and `pkg-config` versions and checks that `llama.pc` can be found via `pkg-config --exists llama`. The script confirms a `redis-stack` container is running before returning success. Start the service with `scripts/start_redis_stack.sh [PORT]` (or `docker compose up redis`) before running this check. Pass a free port when the default `6379` clashes with another service. No local fallback is supported. The helper resolves `REDIS_CONF` to an absolute path so Docker mounts the file correctly.

**Takeaway:** run `scripts/check_prereqs.sh` or `make check-prereqs` whenever your environment changes to ensure tests and services start smoothly.
