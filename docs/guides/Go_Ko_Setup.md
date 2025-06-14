---
title: Go and ko Setup
summary: Install Go and the `ko` tool on Ubuntu, Raspberry Pi and macOS.

updated: 2025-06-12

---

# Go and ko Setup

This guide summarises how to install the Go toolchain and the [`ko`](https://ko.build) utility across typical development environments. The commands work on Ubuntu x86\_64, Raspberry Pi 5 ARM64 and macOS. The worker node currently runs macOS 12.7.6 on an Intel MacBook Pro.

> **Important**: Install Go first—either via your package manager or by running
> `scripts/install_go_local.sh`—and make sure `/usr/local/go/bin` is in your
> `PATH`. Only then will `go run` and `ko build` succeed.

## 1. Install Go

### Ubuntu x86_64

```bash
sudo snap install go --classic
go version
```

For offline environments the repository ships the tarball `go1.24.1.linux-amd64.tar.gz`.
Run `scripts/install_go_local.sh` to unpack it under `/usr/local/go`.
Make sure `/usr/local/go/bin` is in your `PATH` so `go` and `ko` work
from the command line. Install Go via this script or your package
manager **before** running any `go run` or `ko build` command.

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
automatically when you build the entire stack. It checks that
`third_party/go-llama.cpp/build/amd64/libbinding.a` exists and suggests running
`scripts/setup_llama_cpp.sh` when the file is missing. The script still runs
`go test ./...` before the cross-compilation begins so any issues are caught early.

Set `KO_DOCKER_REPO` so `ko` knows where to push. The default port is `5000`; set
`REGISTRY_PORT` to use a different host port:

```bash
export REGISTRY_HOST=localhost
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
scripts/setup_llama_cpp.sh   # sets GOPRIVATE and prepares go-llama.cpp
# the Dockerfiles compile libbinding.a automatically
```
The helper script exits immediately on failure so any submodule or
build error becomes obvious.

### Prepare `libbinding.a`

Run `scripts/setup_llama_cpp.sh` once before building the workers. It clones the
`third_party/go-llama.cpp` sources and compiles `libbinding.a` for the host
architecture. To produce the arm64 variant the `gcc-aarch64-linux-gnu` cross
compiler must be installed. Rerun the script whenever
`third_party/go-llama.cpp` is empty or the archive is missing.

Calling `ko build --bare ./cmd/worker_small` generates the image for the small
worker. Without arguments `ko build --bare` builds all entries from
`.ko.yaml`.

## 4. Multi\-Arch Build

```bash
# Build the amd64 images first
ko build --bare \
  --platform=linux/amd64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Cross-compile for arm64 once the toolchain is installed
ko build --bare \
  --platform=linux/arm64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Install `gcc-aarch64-linux-gnu` or run `scripts/install_cross_compiler.sh`
# beforehand. `scripts/cross_compile.sh` performs the same steps manually and
# aborts early if the cross-compiler tools or `go` are missing.
```

### Verify the cross compiler

Check that the toolchain is installed before building for arm64:

```bash
aarch64-linux-gnu-gcc -v
aarch64-linux-gnu-as --version
```

You can also compile a single binary manually:

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-gnu-gcc \
  go build ./cmd/retriever
```

`scripts/build_everything.sh` skips the ARM build when `aarch64-linux-gnu-gcc` is missing. It checks that the vendored `go-llama.cpp` library was built and prints a hint to run `scripts/setup_llama_cpp.sh` when `libbinding.a` is missing.

The `--bare` flag tells `ko` to use the existing Dockerfiles as-is while cross-compiling for both `amd64` and `arm64`.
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

