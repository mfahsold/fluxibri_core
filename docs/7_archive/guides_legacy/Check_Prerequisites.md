---
title: "or"
updated: 2026-01-09
---

*A nimble hum checks that our tools are in place.*

The prerequisite check validates the current local toolchain used by
Fluxibri quickstart and local rollout. Use the helper script from any
shell or invoke the Makefile target:

``` bash
scripts/checks/check_prereqs.sh
# or
make check-prereqs
```

VS Code contains helper tasks for both commands in `.vscode/tasks.json`.
Open the command palette and run **Tasks: Run Task** to pick *Run
quickstart.sh* or *Check prerequisites*.

The script exits with `0` when required base tools are present and
Docker is reachable. A non-zero exit code indicates missing commands or
an unavailable Docker daemon.

# # Recommended order (consolidated)

*A quick hop avoids race conditions between helpers.*

1.  `./fluxibri install --yes` -- install Go, Docker and compiler
    packages.
2.  `bash scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` -- compile
    `llama.cpp`.
3.  `source local_env/llama_env.sh` (or
    `go run ./cmd/llama_flags > local_env/llama_env.sh`) -- export CGO
    flags.

The quickstart script performs these checks automatically. When startup
fails early, run `scripts/checks/check_prereqs.sh` to verify your local
toolchain.

**Takeaway:** run `scripts/checks/check_prereqs.sh` or `make check-prereqs`
whenever your environment changes to ensure tests and services start
smoothly.
