---
title: "System Requirements"
summary: "System Requirements documentation for Fluxibri."
updated: 2025-12-19
---

# System Requirements

Follow this checklist to prepare a brand new Ubuntu or macOS machine for
your first Fluxibri build. It covers all required packages and
configuration steps so you can start compiling the stack right away. \##
Operating Systems

Fluxibri was tested on:

-   Ubuntu 22.04 or newer
-   Raspberry Pi 5 with a 64‑bit OS
-   macOS 12.7 or newer (tested on 12.7.6 with an Intel MacBook Pro)

# # Required Packages

*Each feather is a tool for takeoff.*

Install the following tools before the first build:

-   **Docker** 20.10 or newer with the Compose plugin and Buildx
-   **Go** 1.25 or newer -- see [Go and ko Setup](Go_Ko_Setup.md)
-   **ko** 0.18 or newer
-   **redis/redis-stack-server** container (default). Set
    `REDIS_USE_DOCKER=1` to force the container even when
    `REDIS_SERVER_BIN` points to a local binary. Use `REDIS_SERVER_BIN`
    when you prefer a stand-alone service.
-   `git`
-   `git-lfs` for large weight downloads
-   `curl` for network checks and mirror downloads
-   [`gh`](https://cli.github.com) for interacting with GitHub releases
-   `gnupg` so package repositories can be trusted
-   `netcat-openbsd` (or a compatible `nc` implementation) for network
    checks
-   **build-essential** and **cmake** for compiling the native
    `llama.cpp` library
-   the `file` utility (`apt install file`) so `setup_llama_cpp.sh` can
    skip rebuilding unchanged binaries
-   **libcurl4-openssl-dev** for optional network helpers in `llama.cpp`
-   `pkg-config` to detect library paths
-   `gcc` and `ar` for the `CheckLlamaEnv` tests. `pre-commit` or
    `go test ./...` will fail when these tools are missing.
-   Optionally `gcc-aarch64-linux-gnu` when cross-compiling for ARM
-   *Optional:* `lynx` for converting web pages to plain text when
    generating citations

Run `fluxibri install --yes` to install everything above in one go. `-v`
enables detailed output. Pass `--verbose` to trace each command via
`set -x`; the helper calls `sudo -v` once so later steps reuse the same
privileges. The dev stack starts a `redis/redis-stack-server` container
automatically. Install the `redis-stack-server` package only when you
require a persistent host service. Stand-alone deployments expect the
binary at `/opt/redis-stack/bin/redis-stack-server`; set
`REDIS_SERVER_BIN` to this path.

# # Initial Setup

Docker Compose pulls `redis/redis-stack-server` automatically. Host
installation via apt is optional for stand-alone deployments. On a fresh
Ubuntu system install the packages via `apt`:

``` bash
sudo apt update
sudo apt install docker.io docker-buildx-plugin docker-compose-plugin \
  build-essential cmake libcurl4-openssl-dev pkg-config golang-go git gh
# use `docker-buildx` when `docker-buildx-plugin` is unavailable
  gnupg netcat-openbsd file gcc-aarch64-linux-gnu
  python3-pip pre-commit
```

When `pre-commit` is missing from your repositories install it via pip:

``` bash
pip install --user --break-system-packages pre-commit
```

The `--break-system-packages` flag is required on systems that follow
[PEP 668](https://peps.python.org/pep-0668/).

Add these exports to your shell profile if you want them in every
terminal:

``` bash
echo 'export KOCACHE="$HOME/.cache/ko"' >> ~/.bashrc
echo 'mkdir -p ~/fluxibri_core/local_env' >> ~/.bashrc
echo 'go run ./cmd/llama_flags > ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
echo 'source ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
```

Reload with `source ~/.bashrc`.

Add your user to the `docker` group so `ko` can run without `sudo`:

``` bash
sudo usermod -aG docker "$USER" && newgrp docker
```

# # Basic configuration

Before building Fluxibri for the first time ensure these settings are in
place:

-   Copy `.env.example` to `.env` and adjust paths or ports.

-   Create a build cache directory so `ko` reuses layers:

    ``` bash
    mkdir -p "$HOME/.cache/ko"
    export KOCACHE="$HOME/.cache/ko"
    ```

-   Export the CGO flags for `llama.cpp`:

    ``` bash
    scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
    go run ./cmd/llama_flags > local_env/llama_env.sh
    source local_env/llama_env.sh
    ```

-   Verify Buildx is available:

    ``` bash
    docker buildx version
    ```

    If the command fails, install the `docker-buildx-plugin` (or
    `docker-buildx`) package when your distribution provides it or
    update Docker.

Add these exports to your shell profile if you want them in every
terminal:

``` bash
echo 'export KOCACHE="$HOME/.cache/ko"' >> ~/.bashrc
echo 'go run ./cmd/llama_flags > ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
echo 'source ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
```

Reload with `source ~/.bashrc`.

# ## Verify installations

Run the following commands to ensure all prerequisites are present and
up to date:

``` bash
docker --version            # 20.10 or newer
docker info                 # daemon reachable
docker buildx version       # 0.11 or newer
go version                  # 1.25 or newer
ko version                  # v0.18 or newer
git --version               # 2.34 or newer
gh --version                # GitHub CLI
docker run --rm redis/redis-stack-server:latest --version
groups | grep docker        # user belongs to the docker group
```

If a command is missing or prints an older version, install or update
the respective package. Set `REDIS_USE_DOCKER=1` when you insist on the
container. Use `REDIS_SERVER_BIN` only when running a local
`redis-stack-server` instead of the Docker container. \### macOS 12.7
Setup

Install [Docker
Desktop](https://www.docker.com/products/docker-desktop/) and use
Homebrew for the remaining tools:

``` bash
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
brew install go gh redis pre-commit
```

Docker Desktop already ships with Buildx and QEMU, so cross-platform
builds work out of the box.

# ## Step-by-step build (Ubuntu)

1.  **Clone the repository and build the Llama bindings**

    ``` bash
    git clone https://github.com/mfahsold/fluxibri_core.git
    cd fluxibri_core
# Build the llama.cpp binding (uses `LLAMA_CPP_REV` when set).
    scripts/setup_llama_cpp.sh
# Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
# "go env -w GONOSUMDB=github.com/mfahsold/*" manually if needed
    ```

2.  **Create a configuration file**

    ``` bash
    cp .env.example .env  # adjust paths as needed
    ```

3.  **Verify Go in `PATH`**

    ``` bash
    which go   # should print /usr/local/go/bin/go or similar
    ```

4.  **Check Buildx and start a local registry** (default port `5000`)

    ``` bash
    docker buildx version
    docker compose -f docker-compose.registry.yml up -d
    ```

    Set `REGISTRY_PORT` if the port is already taken. The
    `docker buildx version` command should print a version string; if it
    fails, install the plugin with
    `sudo apt install docker-buildx-plugin` (or `docker-buildx`) when
    available or update Docker Desktop.

Add these exports to your shell profile if you want them in every
terminal:

``` bash
echo 'export KOCACHE="$HOME/.cache/ko"' >> ~/.bashrc
echo 'go run ./cmd/llama_flags > ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
echo 'source ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
```

Reload with `source ~/.bashrc`.

5.  **Export required environment variables** \`\`\`bash export
    REGISTRY_HOST=127.0.0.1 export REGISTRY_PORT=5000 export
    KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm

scripts/setup_llama_cpp.sh --arch \$(go env GOARCH) go run
./cmd/llama_flags \> local_env/llama_env.sh source
local_env/llama_env.sh

        6. **(Optional) install the ARM cross compiler**
    ```bash
    scripts/install_cross_compiler.sh

Drop `linux/arm64` from the build command if the toolchain is missing.

# ## Cross-compiling from x86_64

*A nimble hum leaps from one architecture to the next.*

Use the provided `scripts/cmake/toolchain_arm64.cmake` with CMake to build ARM64
libraries whenever an `aarch64-linux-gnu-gcc` toolchain is installed.
The file selects the correct cross compiler so your binaries link
against the ARM64 build and acts as a simple placeholder for upcoming
native builds. Follow the [LlamaCPP
Setup](../../archive/docs/LlamaCPP_Setup_2025-12-19.md#cross-compiling-to-arm64) guide for the
detailed steps.

**Takeaway:** install the cross compiler to reuse your x86_64 host for
ARM images.

8.  **Build amd64 images** \`\`\`bash

9.  **Build amd64 images** `fluxibri build -p linux/amd64`

10. **Build arm64 images** `fluxibri build -p linux/arm64` See
    [Multi-Arch Build](Multi_Arch_Build.md) for building both at once.

11. **Run the development stack**

``` bash
fluxibri devstack
```

The helper verifies prerequisites and replaces the old
`scripts/dev_stack.sh` shell script.

Now the environment is ready. See the [Complete Setup
Guide](../../2_how-to/dev/Developer_Onboarding.md#2-github-tokens-pat--token-flow) for more details.
If you plan to build on multiple machines, follow [Worker Node
Setup](../2_how-to/guides/Worker_Node_Setup.md) to configure additional nodes and join the
Buildx builder. The [quick worker
preparation](Worker_Node_Setup.md#quick-worker-prep) explains which
commands run on the workers or the build host and how to reserve an IP
and copy your SSH key.

# # First steps in the codebase

Once the toolchain is ready you can make your first changes. Beginners
usually start with the Go sources under `cmd/`.

1.  Format your code with `gofmt -w <file.go>`.
2.  Run `go vet ./...` for a basic sanity check.
3.  Execute `go test ./...` to make sure everything still passes.
4.  Document notable changes inside the `docs/` folder.
5.  Commit your work with `git commit -s -m "your message"`.

See `CONTRIBUTING.md` for more detailed guidelines. \## Quick reference

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Step                    Purpose                 Example command
  ----------------------- ----------------------- ------------------------------------------------------------------------------------------------------------------------------------------------------------------
  1                       Install packages        `sudo apt install docker.io docker-compose-plugin build-essential cmake golang-go git gh gnupg netcat-openbsd file gcc-aarch64-linux-gnu python3-pip pre-commit`
                                                  (add `docker-buildx-plugin` or `docker-buildx` when available) (Ubuntu) / `brew install go gh redis pre-commit` (macOS)

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

Add these exports to your shell profile if you want them in every
terminal:

``` bash
echo 'export KOCACHE="$HOME/.cache/ko"' >> ~/.bashrc
echo 'go run ./cmd/llama_flags > ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
echo 'source ~/fluxibri_core/local_env/llama_env.sh' >> ~/.bashrc
```

Reload with `source ~/.bashrc`.

| 2 \| Enable Docker for user \|
  `sudo usermod -aG docker "$USER" && newgrp docker` \|
| 3 \| Clone repo \|
  `git clone … && cd fluxibri_core && scripts/setup_llama_cpp.sh`
  (optional) \|
| 4 \| Copy `.env` \| `cp .env.example .env` \|
| 5 \| Configure build cache \|
  `mkdir -p $HOME/.cache/ko && export KOCACHE=$HOME/.cache/ko` \|
| 6 \| Export vars & check Buildx \|
  `export KO_DOCKER_REPO=127.0.0.1:5000/llm && docker buildx version` \|
| 7 \| Build amd64 images \|
  `ko build --bare --platform=linux/amd64 ./cmd/...` \|
| 8 \| Build arm64 images \|
  `ko build --bare --platform=linux/arm64 ./cmd/...` \|
| 9 \| Run stack \| `./fluxibri up` \|

# # Troubleshooting

See [Troubleshooting](Troubleshooting.md) for common issues such as
permission errors, missing tools and how to restore the `llama.cpp`
sources.

Once the required tools are installed, continue with the [Quickstart
quickstart guide](../../docs/1_tutorials/quickstart_tldr.md) to build and run the stack.
