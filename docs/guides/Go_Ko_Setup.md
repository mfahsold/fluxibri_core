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

These steps complement the [Quickstart](Quickstart.md) and explain the Go/ko toolchain in detail.

## 1. Install Go

### Ubuntu x86_64

```bash
sudo snap install go --classic
go version
```

For offline environments the repository ships the tarball `go1.24.1.linux-amd64.tar.gz`.
Run `scripts/install_go_local.sh` to unpack it under `/usr/local/go`.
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
wget https://go.dev/dl/go1.24.1.darwin-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.24.1.darwin-amd64.tar.gz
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

The helper script `scripts/build_everything.sh` starts the container
automatically when you build the entire stack. It checks that the
vendored `go-llama.cpp` library exists and builds `libbinding.a` when needed.
By default the script runs `go test ./...` so problems surface early. Set
`RUN_TESTS=0` to skip the suite. Buildx caches layers under `${CACHE_DIR:-.buildx-cache}`.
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
[`go-llama.cpp`](https://github.com/mfahsold/go-llama.cpp). The sources live in
`third_party/go-llama.cpp` and are prepared by the helper script:

```bash
scripts/setup_llama_cpp.sh   # prepares go-llama.cpp
# the Dockerfiles compile libbinding.a automatically
# Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
# "go env -w GONOSUMDB=github.com/mfahsold/*" manually if Go cannot access the repository
```
The helper clones [`llama.cpp`](https://github.com/ggerganov/llama.cpp) and checks out
commit `201cc11afa0a1950e1f632390b2ac6c937a0d8f0` (tag `b2961`).
Our hummingbird code now bundles the CUDA tweaks directly in
`binding_bindings.cpp`, so the older `patches/1902-cuda.patch` is no longer applied.
See the [backlog entry](../backlog.md#binding-cuda-note) for details.
The helper script exits immediately on failure so any submodule or build error becomes obvious.

### Prepare `libbinding.a`

Run `scripts/setup_llama_cpp.sh` once before building the workers. It clones the
`third_party/go-llama.cpp` sources and compiles `libbinding.a` for the host
architecture. Rerun the script whenever `third_party/go-llama.cpp` is empty or
the archive is missing.

Calling `ko build --bare ./cmd/worker_small` generates the image for the small
worker. Without arguments `ko build --bare` builds all entries from
`.ko.yaml`.

## 4. Multi\-Arch Build

Build each architecture separately. Run the pipeline on a machine that matches
the desired target:

```bash
# On an amd64 host
bash scripts/build_everything.sh -p linux/amd64

# On an arm64 host
bash scripts/build_everything.sh -p linux/arm64
```

`scripts/build_everything.sh` ensures `libbinding.a` for the current
architecture exists and builds it when missing.

The `--bare` flag tells `ko` to use the existing Dockerfiles as-is.
If you want to push the images directly, call `ko publish` for a single binary
or run it without arguments so `.ko.yaml` is used:

```bash
# Publish the orchestrator image only
ko publish ./cmd/orchestrator

# Publish all binaries defined in .ko.yaml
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

The build command stays the same.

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

Once Go and `ko` are ready, continue with [Quickstart](Quickstart.md) to build and run the stack.

