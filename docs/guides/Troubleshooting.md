---
title: Troubleshooting
summary: Common problems grouped by topic with reset instructions.
updated: 2025-07-25
---

# Troubleshooting

This document collects typical issues encountered while building or running Fluxibri. Each section lists symptoms, known fixes and links to other guides.

## Docker environment

- **Images fail to build or push** → verify `REGISTRY_HOST` and `REGISTRY_PORT` and run `docker system prune -a` if the daemon is full.
- **Permission denied** when executing `ko` → ensure your user belongs to the `docker` group and restart the shell.
- **Odd container behaviour** → run `go run ./cmd/fluxibri cleanup --force --prune-volumes --prune-builder`.
  Add `--reset-daemon` to wipe `/var/lib/docker` completely.

## Python environment

- **`poetry` not found** after installation → open a new shell so the updated `PATH` is loaded.
- **Broken dependencies or failing imports** → delete `.venv` and run `poetry install` again.

## Go and Buildx setup

- **`ko` or `go` missing** → check your `PATH` and follow [Go and ko Setup](Go_Ko_Setup.md).
- **Buildx cannot reach worker nodes** → ensure Docker listens on `tcp://0.0.0.0:2375` and the firewall allows access.
  `bash scripts/check_buildx_node.sh <IP>` tests the connectivity.

## Git submodules

- **Missing headers or compilation errors** → reinitialise the submodule:
  ```bash
  git submodule deinit -f --all
  git submodule update --init --recursive
  git clean -xfd
  ```

## Reset everything

To return to a clean slate run all steps in order:
```bash
go run ./cmd/fluxibri cleanup --force --prune-volumes --prune-builder
rm -rf .venv && poetry install
git submodule deinit -f --all && git submodule update --init --recursive
git clean -xfd
```
For details see [Docker Maintenance](Docker_Maintenance.md).
