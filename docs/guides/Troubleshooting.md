---
title: Troubleshooting
summary: Common problems grouped by topic with reset instructions.
updated: 2025-07-27

---

# Troubleshooting

This document collects typical issues encountered while building or running Fluxibri. Each section lists symptoms, known fixes and links to other guides.

## Docker environment

- **Images fail to build or push** → verify `REGISTRY_HOST` and `REGISTRY_PORT` and run `docker system prune -a` if the daemon is full.
- **Permission denied** when executing `ko` → ensure your user belongs to the `docker` group and restart the shell.

  If the membership change does not take effect, log out or run `newgrp docker` once.
- **Docker daemon not running** → start it with `sudo systemctl start docker` or restart Docker Desktop.
- **Buildx plugin missing** → install the `docker-buildx-plugin` package or update Docker Desktop.
- **Registry port already used** → set a different `REGISTRY_PORT` before starting the local registry.
- **No space left on device** errors → check `docker system df` and prune unused images.
- **Odd container behaviour** → run `go run ./cmd/fluxibri cleanup --force --prune-volumes --prune-builder`.
  Add `--reset-daemon` to wipe `/var/lib/docker` completely.

## Networking issues

- **Worker cannot reach the orchestrator** → check `ORCHESTRATOR_HOST` and port `9000` on both machines and ensure firewalls allow the traffic.
- **Buildx node unreachable** → verify `tcp://<ip>:2375` with `nc -vz <ip> 2375` or run `scripts/check_buildx_node.sh <IP>`.
- **Name resolution fails** → confirm mDNS works on your router or use the static IPs from `.env` and `infra/nodes.yaml`.


## Python environment

- **`poetry` not found** after installation → open a new shell so the updated `PATH` is loaded.
- **Broken dependencies or failing imports** → delete `.venv` and run `poetry install` again.

- **Virtualenv uses old Python** → run `poetry env remove python` and reinstall with `poetry install`.


## Go and Buildx setup

- **`ko` or `go` missing** → check your `PATH` and follow [Go and ko Setup](Go_Ko_Setup.md).
- **Buildx cannot reach worker nodes** → ensure Docker listens on `tcp://0.0.0.0:2375` and the firewall allows access.
  `bash scripts/check_buildx_node.sh <IP>` tests the connectivity.

- **No active builder** → run `docker buildx create --use --name llmbuilder` and repeat the build.


## Git submodules

- **Missing headers or compilation errors** → reinitialise the submodule:
  ```bash
  git submodule deinit -f --all
  git submodule update --init --recursive
  git clean -xfd
  ```

- **Submodule URL unreachable** → verify network access and run `git remote -v` to confirm the correct URL.


## Reset everything

To return to a clean slate run all steps in order:
```bash
go run ./cmd/fluxibri cleanup --force --prune-volumes --prune-builder
rm -rf .venv && poetry install
git submodule deinit -f --all && git submodule update --init --recursive
git clean -xfd
```

This sequence removes all containers and build caches, recreates the Python environment and resets the `llama.cpp` submodule. The final `git clean` purges untracked files so the next build starts from a pristine checkout.
See [Docker Maintenance](Docker_Maintenance.md) for more background.

