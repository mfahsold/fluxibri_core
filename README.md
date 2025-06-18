# Fluxibri

[![CI](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml)
[![Coverage](https://codecov.io/gh/mfahsold/llm_local/branch/main/graph/badge.svg)](https://codecov.io/gh/mfahsold/llm_local)

Cloudless by default / Sustainable by design – everything runs locally, energy management first and privacy by architecture.

The full documentation resides under [docs/README.md](docs/README.md) and is built with **MkDocs Material**. See `docs/guides/README.md` for a list of all guides.
See [docs/guides/Documentation_Build.md](docs/guides/Documentation_Build.md) for instructions on running the documentation server.
## Mission & Scope

Democratise capable language models  through a low-maintenance, power‑saving edge framework that runs on commodity hardware.
No on-device model training, no all-in-one "Auto-ML" toolkit.
Key metrics: <5 W idle on Raspberry Pi 5, <1 s streaming latency, 90 %+ test coverage.

Core principles:
- Cloudless first – every feature works offline; online services are optional.
- Energy adaptivity – model routing and index rebuilds depend on solar/battery status.
- Modular agent architecture – each part can start, crash and redeploy independently.
 - Optional MP4 vector store via the experimental **Memvid** backend.
   Set `MEMVID_RS_BIN` to use the high-performance Rust version (based on
   [memvid-rs](https://github.com/AllenDang/memvid-rs), tagged v1.2.0). When set,
   both index builds and search queries delegate to this binary.
  See [Memvid Vector Store](docs/concepts/MemvidVectorStore.md) for details.
  For instructions on linking Rust components into the Go stack, refer to the
  [Rust Integration Guide](docs/guides/Rust_Integration.md).


```bash
# No Python setup required
sudo snap install go --classic || scripts/install_go_local.sh
# ~/.profile updated automatically when using the helper above
export PATH=$PATH:/usr/local/go/bin   # ensures `go` works
export PATH=$PATH:$(go env GOPATH)/bin   # add go install binaries such as `ko`
scripts/setup_llama_cpp.sh           # builds libbinding.a if missing
source <(scripts/llama_env.sh)       # exports CGO flags for go test & builds
# build the images and launch all services in one go
bash scripts/fluxi.sh up
# print every step for debugging
bash scripts/fluxi.sh up -v
# sets LOG_LEVEL=DEBUG and FLUXIBRI_DEBUG=1 when unset
```

Create a `.env` file based on `.env.example` to centralize environment
variables like `REGISTRY_HOST` or `KO_DOCKER_REPO`. The build and run
scripts source this file so variable references are resolved. For example:

```
KO_DOCKER_REPO=127.0.0.1:5000/llm
```

Build and launch everything with `fluxi.sh up`, clean up with `fluxi.sh down`; see [docs/guides/Quickstart.md](docs/guides/Quickstart.md) for detailed steps.
Adding `-v` prints each cleanup step via `set -x` and forwards `VERBOSE=1` to `cleanup_env` and other helper scripts.

Run `bash scripts/fluxi.sh --help` for a summary of the available commands.


See [docs/guides/Quickstart.md](docs/guides/Quickstart.md) for the minimal setup and build steps. Review [docs/guides/System_Requirements.md](docs/guides/System_Requirements.md) to install Docker, Go and other tools.


## Build Workflow

Container images are built with [`ko`](https://ko.build) by default. The value of
`KO_DOCKER_REPO` must include a repository path, for example
`127.0.0.1:5000/llm`. `scripts/build_everything.sh` falls back to
`${REGISTRY_HOST}:${REGISTRY_PORT}/llm` when the variable is unset or missing the
repository component. This value is stored in `DEFAULT_KO_REPO`. Set the variable explicitly and run. Ensure Go is installed
via your package manager or `scripts/install_go_local.sh` and that
`/usr/local/go/bin` is in your `PATH` before invoking `ko`:

```bash
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
export KOCACHE=$HOME/.cache/ko
ko build ./cmd/worker_small
ko build ./cmd/worker_micro
ko build ./cmd/retriever
ko build ./cmd/orchestrator
ko build ./cmd/worker_big
ko build ./cmd/context_builder
ko build ./cmd/energy_manager
```
Before building make sure the vendored `go-llama.cpp` sources are prepared:

```bash
scripts/setup_llama_cpp.sh
source <(scripts/llama_env.sh)  # sets CGO_CFLAGS/LDFLAGS
make -C third_party/go-llama.cpp
```

The file `.ko.yaml` lists all available binaries such as `worker-micro`,
`worker-small`, `worker-big` and the `orchestrator`. You can build a single image with:

```bash
ko build --bare ./cmd/worker_small
```

Create a local cache for repeated builds:

```bash
mkdir -p $HOME/.cache/ko
export KOCACHE=$HOME/.cache/ko
```

`setup_buildx_builder.sh` reuses the same BuildKit container across runs so
caches survive. The script now skips the host IP in `infra/nodes.yaml` to avoid
unnecessary rebuilds when the daemon only listens on the local socket.

`ko` writes SBOMs automatically. Sign your images after the build:

```bash
ko build --image-refs=images.txt \
  ./cmd/worker_micro ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
cosign sign --yes --key <your-key> $(cat images.txt)
```

Set `REGISTRY_HOST` and `REGISTRY_PORT` to your local registry address and
use them for `KO_DOCKER_REPO`. If the port is occupied, choose another free
port:

```bash
REGISTRY_PORT=5001 docker compose -f docker-compose.registry.yml up -d
# Use 127.0.0.1 to avoid IPv6 issues with Buildx
export REGISTRY_HOST=127.0.0.1
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
export REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
```
For a concise example that builds and starts the stack, see [docs/guides/Quickstart.md](docs/guides/Quickstart.md).

`--bare` requires `ko` version `v0.18.0` or newer. If the flag is missing,
install the tool from the main branch:

```bash
go install github.com/google/ko@main
```

The guide [Go and ko Setup](docs/guides/Go_Ko_Setup.md) provides
step-by-step installation instructions for Go and `ko` on all supported
platforms.

`docker buildx bake` via `scripts/build_everything.sh` remains a fallback.
Run the script once per architecture, for example with `-p linux/amd64` or
`-p linux/arm64`. Pass `-v` for verbose logging. The script verifies that
`libbinding.a` for the selected platform exists and builds it when missing.
`go test ./...` runs beforehand so errors surface quickly.

Regular dependency updates are outlined in [Go Module Updates](docs/roadmap.md#go-module-updates).

For cluster deployments see [K3s Setup](docs/guides/K3s_Setup.md) with example manifests.

## Roadmap & Open Source

The current roadmap and backlog moved to [docs/roadmap.md](docs/roadmap.md).
Business planning documents now reside in the ``private_docs`` folder and remain private.
A short strategy for publishing a public subset as **Fluxibri Lite** is described in [private_docs/business/OpenSource_Strategy.md](private_docs/business/OpenSource_Strategy.md).

## How to Contribute

We welcome pull requests and issue reports. See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

Fluxibri is released under the [Apache License 2.0](LICENSE). Third-party dependencies are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
