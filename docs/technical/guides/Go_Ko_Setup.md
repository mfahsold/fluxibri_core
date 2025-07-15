---
title: Go and ko Setup
summary: Install Go and the `ko` tool on Ubuntu, Raspberry Pi and macOS.

updated: 2025-06-20


---

# Go and ko Setup

This guide summarises how to install the Go toolchain and the [`ko`](https://ko.build) utility across typical development environments. The commands work on Ubuntu x86\_64, Raspberry Pi 5 ARM64 and macOS. The worker node currently runs macOS 12.7.6 on an Intel MacBook Pro.

> **Important**: Install Go first—either via your package manager or by running
> `scripts/install_go_local.sh`—and make sure `/usr/local/go/bin` is in your
> `PATH`. Only then will `go run` and `ko build` succeed.

These steps complement the [Quickstart section](../../README.md#quickstart) and explain the Go/ko toolchain in detail.

## 1. Install Go

### Ubuntu x86_64

```bash
sudo snap install go --classic
go version
```

`scripts/install_go_local.sh` downloads `go1.24.3.linux-<arch>.tar.gz` when the
archive is missing and picks `<arch>` automatically based on your machine
(typically `amd64` or `arm64`). Place the tarball in the repository root for
completely offline setups. The codebase expects Go **1.24.3** or newer, so you
can also grab a newer archive from <https://go.dev/dl/> and pass it to the
script.
The helper extracts it under `/usr/local/go` and updates your profile.
The helper adds `/usr/local/go/bin` and your Go workspace to
`~/.profile` when missing. Source the file or open a new shell so
`go` and `ko` are found on the command line. Install Go via this
script or your package manager **before** running any
`go run` or `ko build` command.

### Raspberry Pi 5 ARM64

```bash
sudo snap install go --classic
go version
```

### macOS (Intel & Apple Silicon)

```bash
brew install go
```

Alternatively download the archive from <https://go.dev/dl/> and extract it to `/usr/local/go`. Update your shell profile accordingly:

```bash
wget https://go.dev/dl/go1.24.3.darwin-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.24.3.darwin-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.zprofile && source ~/.zprofile
go version
```

## 2. Install `ko`

`ko` packages Go applications as OCI images without any Dockerfile magic. Go 1.18 or newer is required.

```bash
go install github.com/google/ko@latest
ko version
```

The binary lives under `$(go env GOPATH)/bin` unless `GOBIN` is set. Ensure this
directory is part of your `PATH` so `ko` is found on the next login. A quick
check prints the path to your shell and then verifies the command:

```bash
echo 'export PATH=$PATH:$(go env GOPATH)/bin' >> ~/.bashrc
source ~/.bashrc
which ko
```

When the `which` command prints a path the install succeeded and the
environment is properly configured.

Verify that `ko version` prints at least `v0.18.0`; older releases lack
the `--bare` flag. Install from the main branch when necessary:

```bash
go install github.com/google/ko@main
```

If the command fails with an "invalid go version" error, install a newer Go release and retry. In a pinch, `@main` also works:

```bash
go install github.com/google/ko@main
```

## 3. Local Registry

A local registry keeps build artifacts close to your development machines. This command
mirrors `docker-compose.registry.yml` and lets you override the host port with `REGISTRY_PORT`:

```bash
docker run -d --name flux-registry -p ${REGISTRY_PORT:-5000}:5000 registry:2
```

The helper command `fluxibri build` starts the container automatically when you
build the entire stack. It checks that the `llama.cpp` submodule is initialised
and builds `libllama.a` when needed.
By default the script runs `go vet ./...` and `staticcheck ./...`; set `RUN_TESTS=1` to execute `go test ./...` as well. The expanded policy encourages running these checks whenever feasible. Buildx caches layers under `${CACHE_DIR:-.buildx-cache}/<target>`.
Run it with `-v` or `--verbose` to see additional debug output.

Set `KO_DOCKER_REPO` so `ko` knows where to push. The default port is `5000`; set
`REGISTRY_PORT` to use a different host port:

```bash
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
```

The root `.ko.yaml` file lists each Go binary. It already includes
`worker-small`, `worker-big` and the `orchestrator`:

```yaml
builds:
  - id: worker-small
    main: ./cmd/worker_small
  - id: worker-big
    main: ./cmd/worker_big
  - id: orchestrator
    main: ./cmd/orchestrator
```

`worker-small` and `worker-big` rely on the C++ library
[`llama.cpp`](https://github.com/go-skynet/llama.cpp). The sources live in
`third_party/llama.cpp` and are prepared by the helper script:

```bash
scripts/install_go_local.sh   # installs Go and prepares llama.cpp
# the Dockerfiles compile libllama.a automatically
# Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
# "go env -w GONOSUMDB=github.com/mfahsold/*" manually if Go cannot access the repository
```

`scripts/setup_llama_cpp.sh` builds the library from the checked-out
[`llama.cpp`](https://github.com/go-skynet/llama.cpp) sources. Initialise the
submodule with `git submodule sync --recursive && git submodule update --init --recursive third_party/llama.cpp`
before invoking the script. It exits on any error.

### Prepare `libllama.a`

Run `scripts/install_go_local.sh` once before building the workers. It compiles
`libllama.a` for the host architecture, writes `local_env/llama_env.sh` and
fetches newer sources when needed. Rerun the script whenever the archive is missing.

### Quickstart snippet

*A short flutter points to the ready-made instructions.*

See the [Quickstart](../../README.md#quickstart) for the full snippet that prepares
`llama.cpp` (built with `-DGGML_K_QUANTS=ON`) and loads the environment. Running

```bash
source local_env/llama_env.sh
```

sets the required CGO variables for Go builds.

Calling `ko build --bare ./cmd/worker_small` generates the image for the small
worker. Without arguments `ko build --bare` builds all entries from
`.ko.yaml`.

## 4. Multi\-Arch Build

When the flock spreads across different CPUs, build each architecture locally or
let Buildx coordinate remote workers. Attach all nodes with
`fluxibri builder setup` and set the desired platform:

```bash
# On an amd64 host
fluxibri build -p linux/amd64

# On an arm64 host
fluxibri build -p linux/arm64
```

`fluxibri build` ensures `libllama.a` for the current architecture exists and
builds it when missing.

To compile images for multiple targets at once, call `ko` directly. Pushes go to
`KO_DOCKER_REPO` when set:

```bash
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
ko build --bare --platform=linux/amd64,linux/arm64 ./cmd/orchestrator
```

The `--bare` flag tells `ko` to use the existing Dockerfiles as-is. If you want
to push all images in `.ko.yaml`, run:

```bash
ko publish
```

## 5. Build Cache & Signing

Create a local cache directory so `ko` can reuse layers:

```bash
mkdir -p $HOME/.cache/ko
export KOCACHE=$HOME/.cache/ko
```

Builds become faster when `KOCACHE` points to this directory.
To sign images and store their SBOMs:

```bash
ko build --image-refs=images.txt ./cmd/worker_small
ko build --image-refs=images.txt ./cmd/retriever
ko build --image-refs=images.txt ./cmd/orchestrator
ko build --image-refs=images.txt ./cmd/worker_big
ko build --image-refs=images.txt ./cmd/context_builder
ko build --image-refs=images.txt ./cmd/energy_manager
cosign sign --yes --key <your-key> $(cat images.txt)
```

## 6. Kubernetes Option

If you run Kubernetes locally, forward the registry service so `ko` can push to it:

```bash
kubectl port-forward --namespace kube-system svc/registry 5000:5000
```

Copy `deploy/k3s/registries.yaml` to `/etc/rancher/k3s/registries.yaml` so
containerd trusts the mirror. When `KO_DOCKER_REPO` points at your registry the
builds are pushed automatically. Deploy the manifests with:

```bash
kubectl apply -f deploy/k3s/
```

## 7. Troubleshooting

General build problems are covered in [Troubleshooting](Troubleshooting.md). Specific issues when installing Go or ko are listed below.
- Verify DNS and gateways so `go install` and `ko build` can reach external resources.
- When using self‑signed certificates, place them under `/etc/docker/certs.d` for the registry hostname.
- On ARM devices you might need build essentials like `swig` for native extensions.
- If `sudo snap install go --classic` fails with `context canceled`, ensure `xdelta3` is installed and regenerate the snapd system key:
  ```bash
  sudo apt install xdelta3
  sudo systemctl stop snapd
  sudo mv /var/lib/snapd/system-key /var/lib/snapd/system-key.bak
  sudo snap install core --classic
  sudo systemctl restart snapd
  ```

Once Go and `ko` are ready, continue with the [Quickstart section](../../README.md#quickstart) to build and run the stack.

