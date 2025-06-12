---
title: Docker Maintenance
summary: Free disk space and reset Docker on demand.
updated: 2025-07-15
---

# Docker Cleanup and Reset

This guide lists useful commands to reclaim disk space or start with a fresh Docker daemon. Run them in the given order, from safe to destructive.

## Stop and remove containers

```bash
docker stop $(docker ps -q)
docker container prune -f
```

## Free unused resources

```bash
docker system prune -a -f
# remove volumes as well
docker system prune -a --volumes -f
```

## Clear BuildKit cache

`docker system prune` does **not** touch the build cache. When space becomes tight run:

```bash
docker builder prune -a -f
```

## Clean up Compose stacks

```bash
docker compose down -v --remove-orphans
```

## Hard reset on Linux

```bash
sudo systemctl stop docker
sudo rm -rf /var/lib/docker /var/lib/containerd
sudo systemctl start docker
```

For rootless Docker remove `~/.local/share/docker` instead of `/var/lib/docker` before restarting the daemon.

## Docker Desktop

The graphical client offers *Settings → Reset → "Reset to factory defaults"*. Use this as a last resort to recreate the underlying disk image.

Regular maintenance keeps the local registry and build cache small without slowing down rebuilds.

## Reset for a clean build

When Docker behaves oddly or images refuse to build, reset the environment with the
`cleanup` helper from the project root:

```bash
go run ./cmd/fluxibri cleanup --force --prune-volumes --prune-builder
```

Add `--reset-daemon` for a full wipe of `/var/lib/docker` (or the rootless directory
`~/.local/share/docker`). This removes all containers, images and caches so the next
`ko build` starts from a blank state.

## Reset the Python environment

Poetry caches virtual environments under `.venv` or in `~/.cache/pypoetry`.
Delete the directory and reinstall dependencies to discard broken setups:

```bash
rm -rf .venv
poetry install
```

This recreates the virtual environment with the versions pinned in
`pyproject.toml`. Combine it with a `git clean -xfd` to wipe untracked files
when troubleshooting local builds.

## Reset the `go-llama.cpp` submodule

If the build fails with missing headers or the `go-llama.cpp` folder looks
corrupted, reinitialise the git submodule:

```bash
git submodule deinit -f --all
git submodule update --init --recursive
```

Running `git clean -xfd` afterwards removes untracked files so the next
build starts from a pristine checkout.
