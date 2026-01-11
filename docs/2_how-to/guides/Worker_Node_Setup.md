---
title: "Worker Node Setup (ARCHIVED - Outdated Network Configuration)"
summary: "This document contains outdated network configuration (192.168.2.x IPs) and should not be used. See CLUSTER_STATE.md for current node information."
updated: 2026-01-11
status: "ARCHIVED - Do not use"
---

# ⚠️ ARCHIVED DOCUMENT

**This document contains outdated network configuration and should not be used.**

- **Current Network:** 192.168.1.x (not 192.168.2.x)
- **Current Nodes:** See `deploy/k3s/CLUSTER_STATE.md`
- **Status:** Archived on 2026-01-11 due to network reconfiguration

For current setup instructions, see the canonical documentation in `docs/2_how-to/dev/`.

---

<!-- Original content below - kept for historical reference only -->

> **Note**: Clone instructions and the minimal setup live in the
> [Quickstart section](../../1_tutorials/quickstart_tldr.md) of the repository
> README. All configuration variables referenced here are listed in
> [Environment Variables](../../3_reference/Environment_Variables_Complete.md).

This guide assumes a Linux host running systemd. The same instructions
apply to laptops and Raspberry Pis alike. One of our workers runs
macOS 12.7.6 on an Intel MacBook Pro where Docker Desktop already
includes Buildx and QEMU. Install the basic tools with Homebrew:

``` bash
brew install go gh redis pre-commit
```

# # Hardware targets

Fluxibri workers are built for different roles:

-   **worker_micro** -- Raspberry Pi 4 or similar ARM board with
    8`\u2`{=tex}02fGB RAM. Runs sub-1`\u2`{=tex}02fGB models in 4-bit
    quantisation such as **Gemma‑3n E2B**. TinyLlama appeared in early
    drafts but Gemma‑3n is now the standard choice. This tier is still
    experimental and mainly useful when energy usage is a concern.

-   **worker_small** -- General-purpose x86 or arm64 machine with at
    least 8`\u2`{=tex}02fGB RAM. Handles the Phi‑1.5 model.

-   **worker_big** -- High-performance node with 32`\u2`{=tex}02fGB RAM
    or more, optionally with a GPU for Mistral and larger weights. \##
    Gather these details first Before starting the setup, note down:

-   the **node name** used in `infra/nodes.yaml`

-   a free **static IP** from the reserved `192.168.2.20-24` range

-   the build host's **SSH public key**

-   the account that will run the builds (default `build`)

# # Quick worker preparation {#quick-worker-prep}

First assign a static IP in `infra/nodes.yaml`. Pick one from the
`192.168.2.20-24` range reserved for Fluxibri and add an entry like:

``` yaml
new_worker:
  ip: 192.168.2.24        # choose a free address
  mac: ""                 # left empty, filled in automatically
```

Run steps 1 and 2 directly on the worker. Step 3 runs on the build host
to copy its SSH key. Replace `192.168.2.22` with the IP you reserved for
the node so Buildx can reach it:

``` bash
# 1. Optional: expose the Docker API
sudo mkdir -p /etc/docker
cat <<'EOF' | sudo tee /etc/docker/daemon.json
{
  "hosts": ["unix:///var/run/docker.sock"],
  "tlsverify": true,
  "tlscacert": "/etc/docker/ca.pem",
  "tlscert": "/etc/docker/cert.pem",
  "tlskey": "/etc/docker/key.pem"
}
EOF
sudo systemctl restart docker
# Pass --allow-2375 to bootstrap-worker for an unsecured port

# 2. Create a dedicated build user if missing
sudo adduser --disabled-password --gecos "" build
sudo usermod -aG docker build

# 3. From the build host: copy your SSH key and test access
ssh-copy-id build@192.168.2.22
ssh build@192.168.2.22 "docker version --format '{{.Server.Version}}'"
```

Afterwards `fluxibri builder setup` can automatically attach the node
and `docker buildx inspect` should list it. See [Network
Basics](Network_Basics.md) for more background on the IP range and how
`infra/nodes.yaml` ties the node name to its IP and MAC.

# # Build host steps

On the build host open `infra/nodes.yaml` and add the node name and IP
you picked earlier. Leave the `mac` field empty if you do not know it
--- `cmd/network_setup` fills it in automatically. Then rebuild the
builder and verify that all nodes are listed:

``` bash
./fluxibri builder setup
docker buildx inspect llmbuilder --bootstrap
```

The helper now ignores the build host's own IP in `infra/nodes.yaml` so
caches remain intact even when Docker only exposes the Unix socket. Pass
`--verbose` to `fluxibri builder setup` to print every Docker command.
\## Data exchange with the orchestrator

Every worker registers itself once via the `RegisterNode` RPC on port
`9000` and keeps the entry alive by sending a `Heartbeat` every 30
seconds by default. Use `HEARTBEAT_INTERVAL_SEC` to change the period.
The orchestrator writes the received **IP** and **MAC address** into
`infra/nodes.yaml` and persists hardware data in `infra/hardware.yaml`.
Workers refresh their hardware info roughly every five minutes so the
file stays current. Override this with `HW_UPDATE_INTERVAL_SEC`.
Normally the first update runs right after startup. Set
`HW_INIT_UPDATE=1` to skip this early call when the orchestrator already
holds the details. The build host reads `nodes.yaml` to attach the
Docker daemon over TCP port `2376` with TLS (or `2375` when you pass
`--allow-2375`) and pushes images to the local registry on port `5000`
so all workers run the same containers.

``` text
worker ── RegisterNode/Heartbeat ──▶ orchestrator ──▶ nodes.yaml
build host ── attach 2376 ─▶ worker
build host ── push images ─▶ registry ── pull ─▶ worker
```

# # Automated bootstrap

Instead of running each step manually you can execute

``` bash
sudo fluxibri bootstrap-worker
```

The helper installs Docker and other essentials, ensures the `build`
user exists and can run Docker, then clones the repository to
`/home/build/fluxibri_core`. Docker listens on the Unix socket by
default. Pass `--allow-2375` to open an insecure port or supply
`--tls-cert`, `--tls-key` and `--tls-ca` to enable TLS on port `2376`.
After cloning it runs `cmd/network_setup --detect` and
`fluxibri builder setup` so the node registers itself and joins the
builder automatically. Use `--no-network-setup` or `--no-buildx` to skip
these steps. It prints the detected Docker, `ko` and `k3s` versions if
present and warns when either command is missing in `PATH`.

With wings stretched, copy the service definitions from `infra/systemd/`
to `/etc/systemd/system/` and edit the
`EnvironmentFile=/mnt/fluxshare/config/.env` line in the appropriate
worker unit. Enable the service at once so the node joins the flock:

``` bash
sudo cp infra/systemd/*.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now worker_small.service
```

# # 1. Install prerequisites

*A hummingbird warms its wings, preparing for a swift build.*

First install Docker, Go and other utilities:

sudo apt update sudo apt install docker.io docker-buildx-plugin
docker-compose-plugin\
build-essential cmake golang-go git gh gcc-aarch64-linux-gnu \# use
`docker-buildx` when `docker-buildx-plugin` is unavailable

    Use `docker-compose-v2` instead when your distribution does not provide
    `docker-compose-plugin`.

docker pull redis/redis-stack-server:latest docker run -d --name
flux-redis -p 6379:6379 redis/redis-stack-server:latest

Redis runs via Docker by default. Install `redis-stack-server` only when
you need a persistent system service. The container already bundles
RediSearch and keeps your host lean.

``` bash
sudo usermod -aG docker "$USER"
```

Log out and back in so Docker commands work without `sudo`.

If the service isn't active, start Docker:

``` bash
sudo systemctl start docker    # Linux with systemd
# macOS users: launch Docker Desktop instead
```

Verify Buildx is available:

``` bash
docker buildx version
```

If the command fails, install the plugin with
`sudo apt install docker-buildx-plugin` (or `docker-buildx`) when
available or update Docker. The output should list version 0.11 or
newer. Older releases miss features required by our builder scripts and
will abort the setup.

# # 2. Clone the repository

``` bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
# Fetch llama.cpp with its internal llama.cpp and build libllama.a
scripts/setup_llama_cpp.sh
# Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
# "go env -w GONOSUMDB=github.com/mfahsold/*" manually when needed
```

# ## Build `libllama.a`

`scripts/setup_llama_cpp.sh` compiles `libllama.a`. For arm64 builds
follow the [LlamaCPP Setup
guide](../../../archive/docs/LlamaCPP_Setup_2025-12-19.md#cross-compiling-to-arm64). Rerun the script
whenever the archive has been deleted.

# ## Quickstart snippet

*A gentle wingbeat hints at the simpler path.*

See the [Quickstart](../../1_tutorials/quickstart_tldr.md) for a minimal snippet
that prepares `llama.cpp` (built with `-DGGML_K_QUANTS=ON`) and exports
the CGO variables:

``` bash
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

Use it whenever you start with a fresh shell. Copy the sample
environment file and adjust the paths if needed:

``` bash
cp .env.example .env
```

# # 3. Configure networking

Each node receives a static IP from `infra/nodes.yaml`. Use the helper
script to assign it, register the node and record its MAC address:

``` bash
sudo go run ./cmd/network_setup --detect
```

This registers the node with the orchestrator and updates
`infra/nodes.yaml` with the detected IP and MAC address.

Run with `--dry-run` to preview the commands or specify a name manually,
e.g. `go run ./cmd/network_setup worker_small`.

# ## Verify registration

*A quick flutter confirms the new node sings on the wire.*

Check the registry with `grpcurl`:

``` bash
grpcurl -plaintext localhost:9000 fluxibri.orchestrator.NodeRegistry/ListNodes
```

Your node's IP and MAC should match the entry in `infra/nodes.yaml`.

# # 4. Expose the Docker API

Distributed builds require Buildx to reach all daemons over TCP.
Configure TLS when exposing the API:

``` json
{
  "hosts": ["unix:///var/run/docker.sock", "tcp://0.0.0.0:2376"],
  "tlsverify": true,
  "tlscacert": "/etc/docker/ca.pem",
  "tlscert": "/etc/docker/cert.pem",
  "tlskey": "/etc/docker/key.pem"
}
```

Restart Docker afterwards:

``` bash
sudo systemctl restart docker
# On macOS restart Docker Desktop instead
```

**Warning**: Opening port 2375 grants root access to anyone on the LAN.
Use the TLS options above or keep the port closed and rely on the Unix
socket. A firewall should always restrict access.

# # 5. Join the Buildx builder

Use the helper command to add this node to the Buildx instance defined
in `infra/nodes.yaml`:

``` bash
./fluxibri builder setup
```

Run the command with `--verbose` to print each Docker invocation.

Check the result with:

``` bash
docker buildx inspect llmbuilder --bootstrap
```

# # 6. Build the images

Set the registry variables and build everything:

``` bash
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm

scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
mkdir -p "$HOME/.cache/ko"
export KOCACHE="$HOME/.cache/ko"
ko build --bare \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
```

See [Multi-Arch Build](Multi_Arch_Build.md) for cross-platform images.

# ## Quick reference

  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Step                    Purpose                 Command
  ----------------------- ----------------------- -------------------------------------------------------------------------------------------------------------------------------------
  1                       Install packages        `apt install docker.io docker-compose-plugin build-essential cmake golang-go git gh gcc-aarch64-linux-gnu python3-pip pre-commit`
                                                  (add `docker-buildx-plugin` or `docker-buildx` when available) / `brew install go gh redis pre-commit`

                          Start Redis             `docker pull redis/redis-stack-server:latest && docker run -d --name flux-redis -p 6379:6379 redis/redis-stack-server:latest`
                                                  (install `redis-stack-server` only if you want a host service)

  2                       Enable Docker for user  `usermod -aG docker "$USER" && newgrp docker`

  3                       Clone repo              `git clone … && cd fluxibri_core && scripts/setup_llama_cpp.sh`

  4                       Assign IP & register    `sudo go run ./cmd/network_setup --detect` (auto-run by `fluxibri bootstrap-worker`)

  6                       Expose Docker API       configure TLS certificates in `daemon.json` or run `bootstrap-worker --allow-2375`

  7                       Verify Buildx           `docker buildx version` (\>= 0.11)

  8                       Join builder            `./fluxibri builder setup` (auto-run by `fluxibri bootstrap-worker`)

  9                       Build images            `ko build --bare ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager`
  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

Once the images exist, start the services with Docker Compose or
`fluxibri devstack` on the orchestrator node. See [Everything
Running](EverythingRunning.md) for the full workflow. Run `fluxibri up`
in the future when the images already exist.

# # Troubleshooting

For generic errors and reset instructions see
[Troubleshooting](Troubleshooting.md).

-   **Builder refuses connection** → ensure the Docker daemon listens on
    the expected port (`2376` with TLS or `2375` when allowed) and the
    firewall permits access.
-   **Node missing in `buildx inspect`** → rerun
    `./fluxibri builder setup` and verify the host IP in
    `infra/nodes.yaml`.
-   **Permission denied** when running `ko` → ensure the user is in the
    `docker` group.
