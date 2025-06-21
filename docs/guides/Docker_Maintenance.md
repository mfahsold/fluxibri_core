---
title: Docker Maintenance
summary: Free disk space and reset Docker on demand.
updated: 2025-06-13
---

# Docker Cleanup and Reset

These commands complement the setup in [Quickstart](Quickstart.md).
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
`cleanup` helper from the project root. `fluxi.sh down` keeps BuildKit caches and
existing volumes, so running the command below removes them explicitly:

```bash
go run ./cmd/cleanup_env --force --prune-volumes --prune-builder
# reports errors when something fails
```

Add `--reset-daemon` for a full wipe of `/var/lib/docker` (or the rootless directory
`~/.local/share/docker`). This removes all containers, images and caches so the next
`ko build` starts from a blank state.

## Reset the build environment

Delete the build cache and untracked files to start from a clean slate:

```bash
rm -rf .venv
bash scripts/reset_repo_keep_models.sh
```
Add `--verbose` to print each git command. Use the helper script when
troubleshooting local builds.

## Reset the `go-llama.cpp` sources

If the build fails with missing headers or the `go-llama.cpp` folder looks
corrupted, restore the vendored copy from git:

```bash
git restore third_party/go-llama.cpp
```

`fluxi.sh up` also fetches `go-llama.cpp` automatically. If it fails you can restore the directory manually:

```bash
git clone https://github.com/mfahsold/go-llama.cpp.git third_party/go-llama.cpp
git -C third_party/go-llama.cpp submodule update --init --depth=1
git -C third_party/go-llama.cpp/llama.cpp apply -p1 ../patches/1902-cuda.patch
```

Rerun `scripts/setup_llama_cpp.sh --arch amd64` to rebuild `libbinding.a`.

Running `bash scripts/reset_repo_keep_models.sh` afterwards removes
untracked files while keeping downloaded models **and the compiled
`libbinding.a` archives** so the next build starts from a pristine checkout
without rebuilding the bindings.

## Buildx network quirks

Like a hummingbird searching for fresh nectar, our images need a clear
path to the local registry. Start the builder with host networking so
Buildx can push directly to `127.0.0.1:5000`:

```bash
docker buildx create --name llmbuilder --use --driver-opt network=host
docker buildx inspect --bootstrap
```

Without `network=host` the build may fail with `connection refused`
because the builder container resolves `localhost` differently. Enable
host networking once and reuse the builder for smooth rebuilds.
