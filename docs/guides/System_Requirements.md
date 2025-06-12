---
title: System Requirements
summary: Baseline packages and configuration steps before the first build.
updated: 2025-07-25
---

# System Requirements

This guide summarises the software packages and initial configuration steps needed before building Fluxibri from source.

## Operating Systems

Fluxibri was tested on:

- Ubuntu 22.04 or newer
- Raspberry Pi 5 with a 64‑bit OS
- macOS 12.7 or newer (tested on 12.7.6 with an Intel MacBook Pro)

## Required Packages

Install the following tools before the first build:

- **Docker** 20.10 or newer with the Compose plugin and Buildx
- **Go** 1.24 or newer – see [Go and ko Setup](Go_Ko_Setup.md)
- **ko** 0.18 or newer
- **Python** 3.11 or 3.12 with `poetry`
- **redis-server** or set `REDIS_SERVER_BIN` to your local binary
- `git` with submodule support
- [`gh`](https://cli.github.com) for interacting with GitHub releases
- **build-essential** and **cmake** for compiling the native `llama.cpp` library
- Optionally `gcc-aarch64-linux-gnu` when cross-compiling for ARM

## Initial Setup

On a fresh Ubuntu system install the packages via `apt`:

```bash
sudo apt update
sudo apt install docker.io docker-buildx-plugin docker-compose-plugin \
  build-essential cmake golang-go git gh redis-server gcc-aarch64-linux-gnu
```

Add your user to the `docker` group so `ko` can run without `sudo`:

```bash
sudo usermod -aG docker "$USER" && newgrp docker
```

`poetry` is distributed via the official installer:

```bash
curl -sSL https://install.python-poetry.org | python3 -
```

Reload your shell so `poetry` is in `PATH`.

### macOS 12.7 Setup

Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) and use
Homebrew for the remaining tools:

```bash
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
brew install go gh redis
```

Docker Desktop already ships with Buildx and QEMU, so cross-platform builds work
out of the box.

### Step-by-step build (Ubuntu)

1. **Clone the repository and fetch the `llama.cpp` submodule**
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   git submodule update --init --recursive
   ```
2. **Create a configuration file**
   ```bash
   cp .env.example .env  # adjust paths as needed
   ```
3. **Verify Go in `PATH`**
   ```bash
   which go   # should print /usr/local/go/bin/go or similar
   ```
4. **Start a local registry** (default port `5000`)
   ```bash
   docker compose -f docker-compose.registry.yml up -d
   ```
   Set `REGISTRY_PORT` if the port is already taken.
5. **Export required environment variables**
   ```bash
   export REGISTRY_HOST=localhost
   export REGISTRY_PORT=5000
   export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
   ```
6. **Install Python dependencies and generate gRPC files**
   ```bash
   poetry install
   poetry run build-proto
   ```
7. **(Optional) install the ARM cross compiler**
   ```bash
   scripts/install_cross_compiler.sh
   ```
   Drop `linux/arm64` from the build command if the toolchain is missing.
8. **Build all container images**
   ```bash
   ko build --bare ./cmd/...
   ```

Now the environment is ready to run the stack. See [Setup Options](Setup_Options.md) for the next commands.
If you plan to build on multiple machines, follow [Worker Node Setup](Worker_Node_Setup.md) to configure additional nodes and join the Buildx builder.

## Quick reference

| Step | Purpose | Example command |
| --- | --- | --- |
| 1 | Install packages | `sudo apt install docker.io docker-buildx-plugin docker-compose-plugin build-essential cmake golang-go git gh redis-server gcc-aarch64-linux-gnu` (Ubuntu) / `brew install go gh redis` (macOS) |
| 2 | Add current user to Docker group | `sudo usermod -aG docker "$USER" && newgrp docker` |
| 3 | Install Poetry | `curl -sSL https://install.python-poetry.org \| python3 -` |
| 4 | Clone repo & `llama.cpp` submodule | `git clone ... && cd llm_local && git submodule update --init --recursive` |
| 5 | Start registry | `docker compose -f docker-compose.registry.yml up -d` |
| 6 | Export `KO_DOCKER_REPO` | `export KO_DOCKER_REPO=localhost:5000/llm` |
| 7 | Install Python deps | `poetry install && poetry run build-proto` |
| 8 | Build images | `ko build --bare ./cmd/...` |

## Troubleshooting

See [Troubleshooting](Troubleshooting.md) for common issues such as permission errors, missing tools and how to fully reset Docker, Poetry and the `llama.cpp` submodule.
