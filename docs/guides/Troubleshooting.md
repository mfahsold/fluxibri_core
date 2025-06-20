---
title: Troubleshooting
summary: Common problems grouped by topic with reset instructions.
updated: 2025-06-20

---

# Troubleshooting

This document collects typical issues encountered while building or running Fluxibri. Each section lists symptoms, known fixes and links to other guides.

## Collecting environment info

When something fails, capture the environment first.
All startup logs go to `logs/fluxi.log`, so peek there when a step fails.

Run the helper script (or `fluxi env-info`) and attach the output when reporting issues:

```bash
bash scripts/collect_env_info.sh > env.txt
```

The file shows your Go, Docker and model path setup so others can reproduce the problem.

## Docker environment

- **Images fail to build or push** → verify `REGISTRY_HOST` and `REGISTRY_PORT` and run `docker system prune -a` if the daemon is full.
- **Permission denied** when executing `ko` → ensure your user belongs to the `docker` group and restart the shell.

  If the membership change does not take effect, log out or run `newgrp docker` once.
- **Docker daemon not running** → start it with `sudo systemctl start docker` or restart Docker Desktop.
- **Buildx plugin missing** → install the `docker-buildx-plugin` package or update Docker Desktop.
- **Registry port already used** → set a different `REGISTRY_PORT` before starting the local registry.
 - **Ports 9000 or 9001 busy** → run `sudo lsof -i :9000` and `sudo lsof -i :9001` to identify the process. Stop it or set `ORCHESTRATOR_GRPC_PORT` and `RETRIEVER_PORT` to free ports before running `fluxi up`. See the [Retriever guide](Retriever.md) for configuration hints.
- **No space left on device** errors → check `docker system df` and prune unused images.
- **`cc1: bad value 'armv8-a' for '-march='` during `llama-cpp-python` build** → arm flags leaked into x86 builds. Pull the latest base image or unset `CFLAGS`/`CXXFLAGS` when compiling on amd64.
- **Odd container behaviour** → run `go run ./cmd/cleanup_env --force --prune-volumes --prune-builder --verbose` to see each Docker command.
  The command exits non-zero on failure.
  Add `--reset-daemon` to wipe `/var/lib/docker` completely.

## Networking issues

- **Worker cannot reach the orchestrator** → check `ORCHESTRATOR_HOST` and port `9000` on both machines and ensure firewalls allow the traffic.
- **Buildx node unreachable** → verify `tcp://<ip>:2375` with `nc -vz <ip> 2375` or run `scripts/check_buildx_node.sh <IP>`.
- **Name resolution fails** → confirm mDNS works on your router or use the static IPs from `.env` and `infra/nodes.yaml`.


- **error loading model: ''** → set `SMALL_MODEL_PATH` (and `BIG_MODEL_PATH` if used) to a valid GGUF file in your `.env`.
- **worker exits immediately** → ensure `SMALL_MODEL_PATH` or `BIG_MODEL_PATH` is configured; see [Environment](Environment.md).
- **worker fails with Phi-3** → the `setup_llama_cpp.sh` script now aborts when the
  checkout lacks Phi‑3 support. Re-run the script with a working network
  connection or use a local mirror checked out at `201cc11afa0a1950e1f632390b2ac6c937a0d8f0`.
  You can point `scripts/setup_llama_cpp.sh` at that checkout with
  `--local-src /path/to/go-llama.cpp`.


## Go and Buildx setup

- **`ko` or `go` missing** → check your `PATH` and follow [Go and ko Setup](Go_Ko_Setup.md).
- **Buildx cannot reach worker nodes** → ensure Docker listens on `tcp://0.0.0.0:2375` and the firewall allows access.
  `bash scripts/check_buildx_node.sh <IP>` tests the connectivity.

- **No active builder** → run `docker buildx create --use --driver-opt network=host --name llmbuilder` and repeat the build.
- **Push to 127.0.0.1 fails** → ensure the builder uses `network=host` or recreate it with the command above.

- **`illegal instruction` at startup** → mismatched CPU flags in the binary can crash on another architecture. Rebuild with the correct `-march` or disable SIMD. When cross-compiling `llama.cpp`, set `LLAMA_NO_SIMD=1` to omit AVX2 instructions.


## Vendored dependencies

- **Missing headers or compilation errors** → restore the vendored sources:
```bash
git restore third_party/go-llama.cpp
git clean -xfd
```
- **`pathspec` errors when running `setup_llama_cpp.sh`** → the directory
  lacks git metadata. Remove `third_party/go-llama.cpp` and rerun the script
  so it can clone the repository and initialize its submodule.
- **Repeated download logs** during `setup_llama_cpp.sh` → the script
  fetches `llama.cpp` again when the network drops.
  Clean any leftover files with `git clean -xfd third_party/go-llama.cpp`
  and rerun the command.

- **403 during `go-llama.cpp` clone** → network access to GitHub is blocked. The
  setup script aborts and any existing `libbinding.a` does not include Phi‑3
  support. Clone `https://github.com/mfahsold/go-llama.cpp.git` manually or use
  a local mirror checked out at `201cc11afa0a1950e1f632390b2ac6c937a0d8f0` and rerun
  `scripts/setup_llama_cpp.sh --local-src /path/to/go-llama.cpp`.
- **`llama.cpp` folder missing** → `scripts/setup_llama_cpp.sh` clones the
  `llama.cpp` submodule. The run must succeed so that
  `third_party/llama.cpp` exists at commit
  `201cc11afa0a1950e1f632390b2ac6c937a0d8f0`. Double-check the output for
  errors and ensure network access to GitHub.



- **`-lbinding` not found** when running `fluxi up` or building workers →
  compile the C++ library:
  ```bash
  scripts/setup_llama_cpp.sh
  ```
  The script fetches `go-llama.cpp` and creates
  `third_party/go-llama.cpp/build/<arch>/libbinding.a`.
  It links the bundled `llama.cpp` sources from the repository and builds the library automatically.
  Export the CGO flags for linking:

  ```bash
  source <(scripts/llama_env.sh)
  ```

- **Missing struct fields after setup** – certain compile flags vanish after setup. After running `scripts/setup_llama_cpp.sh`, load them with:

  ```bash
  source scripts/llama_env.sh
  ```

  This defines `CGO_CFLAGS` and `CGO_LDFLAGS`. If the build still fails,
  your `go-llama.cpp` checkout may be outdated—rerun
  `scripts/setup_llama_cpp.sh` to refresh the sources.

- **`common.h` not found** → missing llama.cpp headers. Run `scripts/setup_llama_cpp.sh` and reexport `CGO_CFLAGS` via `scripts/llama_env.sh`.

- **`dev_startup.sh` bricht ab** und meldet ein fehlendes
  `libbinding.a` → Ihre Netzverbindung war während
  `setup_llama_cpp.sh` gestört. Führen Sie nach Behebung der
  Netzprobleme `scripts/setup_llama_cpp.sh --verbose` aus und starten
  das Setup erneut.

- **`redis-server` missing** → install the Redis package or set
  `REDIS_SERVER_BIN` to the full path of your local binary so `fluxi up` can
  start the service automatically.

- **Repository URL unreachable** → verify network access and run `git remote -v` to confirm the correct origin.

## Document index

Graceful wings rely on a precise map. When `pre-commit` complains that
`docs_index.json` is out of date, regenerate the file:

```bash
go run ./cmd/gen_doc_index
```

If `go.work` points to modules you haven't fetched, prefix the command:

```bash
GOWORK=off go run ./cmd/gen_doc_index
```

**Takeaway:** refresh the index whenever the hook fails and use `GOWORK=off` when modules are missing.

## Git LFS

- **Slow clone due to large LFS objects** → clone with `GIT_LFS_SKIP_SMUDGE=1` and fetch the required weights later via `git lfs fetch -I "models/phi-3*"`.
- **Many `git-lfs` processes** → editors like VS Code poll `git lfs status` in the background. Disable the Git extension temporarily to reduce load.
- **Progress logger errors** → set `GIT_LFS_PROGRESS=/tmp/lfs.progress` and watch it with `tail -f /tmp/lfs.progress`.
- **Growing cache** → run `git lfs prune --verify-remote --force` and lower CPU usage with `git config --global lfs.concurrenttransfers 2`.

See [Git LFS Tips](Git_LFS_Tips.md) for additional commands and explanations.

## Reset everything

`fluxi.sh down` now keeps both the BuildKit cache and existing Docker volumes.
This speeds up future builds but leaves several gigabytes on disk. Run the
following sequence when you truly need a clean slate:

To return to a clean slate run all steps in order:
```bash
go run ./cmd/cleanup_env --force --prune-volumes --prune-builder --verbose
# cleans up and reports errors
rm -rf .venv
git restore third_party/go-llama.cpp  # optional
bash scripts/reset_repo_keep_models.sh
```

Add `--verbose` or set `VERBOSE=1` to print each git command during cleanup:
```bash
bash scripts/reset_repo_keep_models.sh --verbose
```

> **Warning**: `scripts/reset_repo_keep_models.sh` runs `git reset --hard` on
> line 8, reverting tracked files. The script now backs up and restores `.env`
> automatically, but keep your own copy if you have local changes.

This sequence removes all containers and build caches, recreates the Python environment and restores the `go-llama.cpp` folder. The helper script cleans untracked files while keeping the `models/` directory so the next build starts from a pristine checkout. It also reinitializes the Llama sources with `git submodule update --init --depth=1 third_party/llama.cpp` so the tree is ready for rebuilding and preserves `.env` with its original permissions.
The script now fetches and checks out the pinned commit to ensure `llama.cpp`
matches the expected revision.
If the clone step fails with "local changes would be overwritten" you may have a
stale module in `.git/modules/`. The cleanup script now removes this state with
`git submodule deinit -f third_party/llama.cpp` before cloning.
See [Docker Maintenance](Docker_Maintenance.md) for more background.

After resetting the repository the built Llama binding library remains in
`third_party/go-llama.cpp/build/` so no rebuild is required. If you removed the
directory manually run:
```bash
scripts/setup_llama_cpp.sh
```
Running `bash scripts/fluxi.sh up` invokes the same setup step automatically
when the archive is missing. See [Quickstart](Quickstart.md) for the complete
setup sequence.


## Host OS reset

Perform these steps if you need to completely reinstall Fluxibri dependencies on a development machine.

### Ubuntu

```bash
sudo systemctl stop docker
sudo apt-get purge -y docker* containerd runc
sudo rm -rf /var/lib/docker /var/lib/containerd
sudo rm -rf /etc/docker /etc/systemd/system/docker.service.d
sudo rm -rf /usr/local/go /usr/local/bin/ko
rm -rf ~/.cache/go-build ~/.config/fluxibri ~/.docker
rm -rf registry-data redis_data logs
rm -rf .venv
```

Run `sudo apt autoremove -y` to clean up packages and then reinstall Go and Docker as described in [Go and ko Setup](Go_Ko_Setup.md) and [Docker Maintenance](Docker_Maintenance.md).

### macOS

```bash
# Reset Docker Desktop
osascript -e 'quit app "Docker"'
rm -rf ~/Library/Containers/com.docker.docker
rm -rf ~/Library/Group\ Containers/group.com.docker
rm -rf ~/.docker

# Remove Go and ko
sudo rm -rf /usr/local/go
rm -f $(which ko 2>/dev/null)
rm -rf ~/.cache/go-build ~/.config/fluxibri
rm -rf registry-data redis_data logs
rm -rf .venv
```

Download the latest Docker Desktop and install it fresh, then reinstall Go via Homebrew or the tarball from [https://go.dev/dl/](https://go.dev/dl/). Finally follow [Go and ko Setup](Go_Ko_Setup.md) to restore the toolchain.

