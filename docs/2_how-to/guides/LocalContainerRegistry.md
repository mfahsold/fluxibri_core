---
title: "Local registry in the LAN"
updated: 2026-01-09
---

# Local registry in the LAN

Running your own registry avoids external services. The provided Compose
file `docker-compose.registry.yml` launches `registry:2` and stores data
in the `./registry-data` folder:

See the [Quickstart section](../../1_tutorials/quickstart_tldr.md) for the overall
build-and-run sequence.

Compose V2 no longer requires a top-level `version` entry, so the
example omits it.

``` yaml
services:
  registry:
    image: registry:2
    container_name: flux-registry
    restart: unless-stopped
    ports: ["${REGISTRY_PORT:-5000}:5000"]
    environment:
      REGISTRY_STORAGE_DELETE_ENABLED: "true"
    volumes:
      - ./registry-data:/var/lib/registry
```

# # Requirements

-   Docker 20.10 or newer with the Compose plugin and Buildx
-   `iproute2` for the `ss` command
-   `sudo` privileges so the Docker daemon can be restarted
-   [Go and ko Setup](Go_Ko_Setup.md) for building the binaries

The service listens on `${REGISTRY_PORT:-5000}` by default. When
overriding the port, also export `REGISTRY_HOST` and combine it with the
port in `REGISTRY` so `bake` and Compose push to the correct address.
`REGISTRY` should contain the host and optional port, for example
`127.0.0.1:5000` or `ghcr.io`. If the default port is occupied, choose
another free number and export `REGISTRY_PORT` before starting Compose.
If Compose still fails with an "address already in use" error, restart
Docker to remove leftover `docker-proxy` processes:
`sudo systemctl restart docker`.

Sometimes an aborted run leaves the registry container running or a
lingering `docker-proxy` process keeps the port busy. Or Compose may
print `Error while Stopping … permission denied` when it cannot stop a
stuck container. In these cases remove the container and manually kill
the proxy, then restart Docker:

``` bash
# remove the container (use sudo if you previously started it with sudo)
sudo docker rm -f flux-registry || docker rm -f flux-registry || true

# kill any lingering docker-proxy on the port (use either fuser or lsof)
sudo fuser -k ${REGISTRY_PORT:-5000}/tcp || true
sudo lsof -ti TCP:${REGISTRY_PORT:-5000} -s TCP:LISTEN | xargs -r sudo kill -9

# as a last resort, kill docker-proxy via ss (grep the PID field)
sudo ss -ltnp \( sport = :${REGISTRY_PORT:-5000} \) | \
  awk -F',' '/docker-proxy/ {for(i=1;i<=NF;i++) if($i ~ /pid=/){split($i,a,"="); print a[2]}}' | \
  xargs -r sudo kill -9

# restart Docker to clear stale sockets
sudo systemctl restart docker
```

The helper script `scripts/cleanup_registry.sh` performs the same
cleanup for the given `REGISTRY_PORT` automatically. You can also run
`./fluxibri cleanup --force` to reset lingering containers and volumes.
Use `scripts/wait_for_docker.sh` to wait until the daemon accepts
commands after a restart.

If the port still refuses to free up, pick another unused number by
exporting a different `REGISTRY_PORT` and try again. The script
`fluxibri build` automatically cleans up lingering registry containers,
picks a free port when needed and sets up the Buildx builder. It ensures
that `third_party/llama.cpp/build/<arch>/install/lib/libllama.a` exists
before baking the images and prints a hint to run
`scripts/setup_llama_cpp.sh` when the file is missing. The script
executes `go vet ./...` and `staticcheck ./...` by default. Set
`RUN_TESTS=1` to also run `go test ./...` so failing checks stop the
build early. The expanded policy discourages skipping these steps; set
`RUN_TESTS=0` only if no code changed. Layers are cached under
`${CACHE_DIR:-.buildx-cache}/<target>` so concurrent builds don't
corrupt the cache. You may share the directory across projects.

# # Quick start

``` bash
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
bash fluxibri build
```

The helper now derives `REGISTRY` from `REGISTRY_HOST` and
`REGISTRY_PORT` automatically. The output prints each command it runs,
so registry and builder issues are easy to debug. It exits on the first
failing test so you know the stack compiles before the images are baked.

This builds the Go binaries with `ko`, pushes the images to the local
registry and reuses the builder nodes listed in `infra/nodes.yaml`.
Afterwards you can start the services with `fluxibri devstack` or via
Docker Compose.

When the registry image has to be pulled, `fluxibri build` prints
`⏳ waiting for registry ...` while Docker downloads `registry:2`. You
can still run `docker ps` in another terminal to observe the
`flux-registry` container coming up.

Enable the registry with

``` bash
docker compose -f docker-compose.registry.yml up -d
```

# # Prepare Buildx

``` bash
docker buildx create --name llmbuilder --use \
  --driver-opt env.HOME="$HOME" --driver-opt network=host
docker buildx inspect --bootstrap
```

The `network=host` driver option lets the Buildx container reach
`127.0.0.1:5000`. Without it the push step may fail with
`connection refused` because `localhost` resolves to the container
itself.

`fluxibri build` also writes a temporary `buildkitd.toml` so Buildx
pushes to the plain HTTP registry without complaining. The file marks
`$REGISTRY_HOST:$REGISTRY_PORT` as `insecure` and is removed
automatically after the build. The first run seeds each cache directory
with a minimal `index.json` stub---see [Cache
maintenance](Fluxi_Build_Workflow.md#buildx-cache) for the reason behind
this placeholder and how BuildKit replaces it after the initial build.

For a single platform, for example

For details on building images for multiple architectures see
[Multi-Arch Build](Multi_Arch_Build.md). The common commands are:

``` bash
fluxibri build -p linux/amd64
fluxibri build -p linux/arm64
# or
docker buildx bake --set *.platform=linux/amd64,linux/arm64 --push
```

Build the base image separately if needed and use
`BASE_IMAGE=${REGISTRY}/fluxibri-base:$TAG` in the Dockerfiles. The base
stage now includes `ffmpeg` so tests for the `memvid` module work inside
the container.

# # Disable SIMD for arm64 builds

Like a hummingbird trimming its wings to a gentle breeze, cross builds
for arm64 sometimes fail when AVX2 instructions sneak into `llama.cpp`.
Set `LLAMA_NO_SIMD=1` to disable those extensions before invoking
Buildx.

``` bash
LLAMA_NO_SIMD=1 docker buildx bake \
  --set '*.platform=linux/arm64' \
  --push
```

Takeaway: disable SIMD when your target lacks AVX2 to keep the binary
portable.

# # Distributed build {#verteiltes-build}

Additional machines in the LAN can use the same builder. This allows
native `arm64` layers on a Raspberry Pi or large caches spread across
several machines. Add a node via TCP:

``` bash
docker buildx create --append --name llmbuilder tcp://raspi:2375
```

Buildx always copies the build context from the machine running
`buildx bake`. Remote nodes therefore need no separate checkout. Each
Docker daemon must expose its API port (e.g. 2375 or 2376 with TLS).

To make Docker reachable via TCP, extend `/etc/docker/daemon.json` for
example:

``` json
{
  "hosts": ["unix:///var/run/docker.sock", "tcp://0.0.0.0:2375"]
}
```

Alternatively you can run `systemctl edit docker` and start `dockerd`
with `-H tcp://0.0.0.0:2376 --tlsverify`. An unsecured port 2375 grants
root access to anyone on the LAN, so enable TLS or restrict access via a
firewall.

Afterwards check whether all nodes have the QEMU binaries available:

``` bash
docker buildx inspect llmbuilder --bootstrap
```

To automatically add all machines from `infra/nodes.yaml` and build
afterwards, run:

``` bash
./fluxibri builder setup
REGISTRY_HOST=127.0.0.1 \
REGISTRY_PORT=5000 REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT} TAG=dev docker buildx bake --push
```

Unreachable nodes are ignored with a warning. The script now recognises
the host's own IP and skips the TCP probe so existing BuildKit caches
remain intact. Run the helper with `--verbose` to print each Docker
command it executes. During the first run it shows
`⏳ bootstrapping Buildx builder` until the BuildKit container is ready.
Before adding nodes you may optionally run `go run ./cmd/network_setup`
on each machine. The command assigns the IP from `infra/nodes.yaml` to
the chosen network interface (or the auto-detected one if none is
specified) and writes the

detected MAC address back to the file. Run it with `sudo` or start with
`--dry-run` to only show the planned commands. Gateway and prefix can be
set via `--gateway` and `--prefix`. IP and hostname may be overridden
with `--ip` and `--hostname`. Use `--list` to display all available
nodes. With `--detect` the

program picks the entry matching the MAC address. Before making changes
it

verifies that the selected interface exists or tries to find a suitable
one.

This one-time setup integrates with the *one command* workflow:

``` bash
sudo go run ./cmd/network_setup --detect
./fluxibri builder setup
```

Afterwards `fluxibri devstack --build` builds all images and starts the
stack. Run `fluxibri up` on subsequent starts when the images already
exist. Multiple nodes pay off mainly when building images for different
architectures or when a shared build cache can be used.

# # Shared Build Cache

*A gentle hum links our nodes, trading layers instead of nectar.*

Set `CACHE_REGISTRY` and `CACHE_TAG` before running `docker buildx bake`
so BuildKit can push and pull layers from a registry.

``` bash
export CACHE_REGISTRY=ghcr.io/fluxibri
export CACHE_TAG=dev
docker buildx bake --push
```

Each target still writes to `${CACHE_DIR:-.buildx-cache}` locally. When
`CACHE_REGISTRY` and `CACHE_TAG` are present in `.env`, `fluxibri build`
and `scripts/build_everything.sh` pass the matching `--set *.cache-from`
and `--set *.cache-to` flags automatically. The registry cache
accelerates new machines and CI runs.

Takeaway: enable the shared cache when several builders work on the same
images.

# # Local automation example

A short script can push into the registry:

``` bash
TAG=$(git rev-parse --short HEAD)
docker buildx bake \
  --set '*.platform=$ARCH' \
  --push
```

Your machine only needs network access to `${REGISTRY}`.

# # Tips for macOS and Raspberry Pi

-   **macOS 12.7+ (Intel & Apple Silicon)**: Docker Desktop already
    ships with Buildx and QEMU. Reach the registry under
    `host.docker.internal:5000`. The worker node currently uses macOS
    12.7.6 on an Intel MacBook Pro.
-   **Raspberry Pi 5**: Install `docker-ce` and enable
    `cgroup_enable=cpuset`. Docker automatically pulls the `arm64`
    layers.

# # Using images

You can export `REGISTRY` so all commands use the same registry address.
`TAG` can also be set once this way:

``` bash
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
export REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
export TAG=dev
```

# ## docker-bake.hcl

``` hcl
target "orchestrator" {
  tags = ["${REGISTRY}/fluxibri-orchestrator:${TAG}"]
}
```

# ## docker compose

``` bash
docker compose \
  --env-file .env \
  -f deploy/compose/docker-compose.yml \
  up -d
```

All services use Compose profiles and belong to the `default` group. Use
`--profile worker_small` to start only that container, for example.

The Compose file already defines the images as
`image: ${REGISTRY:-localhost:5000}/fluxibri-orchestrator:${TAG}`, and
similarly for the other images. Docker automatically replaces these
variables when starting the stack.

All Compose files therefore prefix the image names with `REGISTRY` by
default. Keep `REGISTRY=localhost:5000` for offline work or point it to
another registry such as `ghcr.io/<user>` when sharing builds. GitHub
requires the namespace, so `REGISTRY=ghcr.io/fluxibri` becomes
`ghcr.io/fluxibri/fluxibri-orchestrator`.

If you push images to GitHub Packages, log in once with a token that has
the `write:packages` scope and either export `REGISTRY=ghcr.io/<user>`
or set `KO_DOCKER_REPO` accordingly:

``` bash
echo <token> | docker login ghcr.io -u <user> --password-stdin
```

Example for starting directly against GHCR:

``` bash
REGISTRY=ghcr.io:443 docker compose \
  --env-file .env \
  -f deploy/compose/docker-compose.yml \
  up -d
```

# ## Pushing to GHCR

After logging in to GitHub Packages set `KO_DOCKER_REPO` to your
namespace and push the builds:

``` bash
export KO_DOCKER_REPO=ghcr.io/<user>/fluxibri
ko build --bare ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator
```

Your compose files can then pull from `REGISTRY=ghcr.io/<user>/fluxibri`
without running a local registry.

# ## Compose profiles

Docker Compose groups containers under several profiles. Select one or
more with `--profile` to only run the relevant services. Dependencies
such as Redis start automatically through `depends_on`:

  -------------------------------------------------------------------------------------
  Profile          When to use                                  Services started
  ---------------- -------------------------------------------- -----------------------
  `worker_small`   Lightweight worker for quick tests           `worker_small`, `redis`

  `worker_big`     Larger worker for models requiring more RAM  `worker_big`, `redis`

  `orchestrator`   Only the orchestrator API without any        `orchestrator`, `redis`
                   workers                                      

  `retriever`      Retrieval service for context building       `retriever`, `redis`

  `redis`          Standalone Redis instance for external       `redis`
                   clients                                      

  `llama_server`   Exposes the llama.cpp server for GGUF models `llama_server`
                   over HTTP                                    

  `go`             Experimental Go implementations              `go_worker_big`,
                                                                `go_context_builder`,
                                                                `go_energy_manager`,
                                                                `redis`
  -------------------------------------------------------------------------------------

For example start only the small worker:

``` bash
docker compose --profile worker_small up
```

# ## Debugging Compose

Sometimes an empty service list means no profile was selected. The
snippet below prints active profiles and restarts the stack with a known
set:

``` bash
# !/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)/deploy/compose"

echo "👉 Active Docker Compose profiles:"
docker compose config --profiles || true

echo "👉 Active services:"
docker compose config --services || true

export COMPOSE_PROFILES=redis,orchestrator,api_server,worker_small

docker compose down --remove-orphans
docker compose up -d
```

The helper is also available as `scripts/debug_compose.sh` for
convenience.

`COMPOSE_PROFILES` persists for the current shell so repeated runs need
no extra flags.

# # Troubleshooting

General tips for resetting the environment live in
[Troubleshooting](Troubleshooting.md). The commands below help diagnose
registry connectivity.

If a node does not show up correctly in the builder, ping it and check
`docker version`. The script `scripts/check_buildx_node.sh` accepts an
IP and tests both:

``` bash
bash scripts/check_buildx_node.sh 192.168.2.42
```

If any step fails the script prints a warning so you can quickly see if
the Docker daemon on the target machine is reachable.

Once the registry is running, proceed with the [Quickstart
section](../../1_tutorials/quickstart_tldr.md) to build and start the stack. If
you previously mixed `docker` and `sudo docker`, stick to one. Prefer
adding your user to the `docker` group and re-login:

``` bash
sudo usermod -aG docker "$USER" && newgrp docker
```

Then start the registry again:

``` bash
# default port 5000
docker compose -f docker-compose.registry.yml up -d
# or override the host port
REGISTRY_PORT=5050 docker compose -f docker-compose.registry.yml up -d
```
