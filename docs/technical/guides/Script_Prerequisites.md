---
title: Script Prerequisites
summary: Checklist to avoid race conditions when running helper scripts.
updated: 2026-12-22
---

*A nimble hum keeps our setup on course.*

This short guide lists the prerequisites shared across helper scripts. Running them in the recommended order prevents missing library errors and stray builds.

## Recommended order

1. `./fluxibri install --yes` – install Go, Docker and compiler packages.
2. `bash scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` – compile `llama.cpp`.
3. `go run ./cmd/llama_flags > local_env/llama_env.sh` – generate CGO flags.

The **Quickstart** script performs these steps automatically and runs `go test` unless `scripts/install_go_local.sh` already executed the suite. In that case the results are reused before launching the dev stack. When a build fails, run `scripts/check_prereqs.sh` to verify the archives and rebuild if needed.

**Takeaway:** keep `local_env/llama_env.sh` fresh and verify prerequisites after major updates.

