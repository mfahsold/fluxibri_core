---
title: Go and ko Setup
summary: Install Go and the `ko` tool on Ubuntu, Raspberry Pi and macOS.
updated: 2025-06-11
---

# Go and ko Setup

This guide summarises how to install the Go toolchain and the [`ko`](https://ko.build) utility across typical development environments. The commands work on Ubuntu x86\_64, Raspberry Pi 5 ARM64 and macOS.

## 1. Install Go

### Ubuntu x86\_64

```bash
sudo apt update
sudo apt install -y golang-go        # ships Go 1.24 or newer
```

**Or** fetch the official archive for the latest version:

```bash
wget https://go.dev/dl/go1.24.1.linux-amd64.tar.gz -O go.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile && source ~/.profile
go version

```

When working offline, run `scripts/install_go_local.sh` to install the bundled `go1.24.1.linux-amd64.tar.gz` without downloading.

### Raspberry Pi 5 ARM64

```bash
wget https://go.dev/dl/go1.24.1.linux-arm64.tar.gz -O go-arm64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go-arm64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile && source ~/.profile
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

A local registry keeps build artifacts close to your development machines:

```bash
docker run -d --name registry -p 5000:5000 registry:2
```

Set `KO_DOCKER_REPO` so `ko` knows where to push:

```bash
export REGISTRY_HOST=localhost
export REGISTRY_PORT=5000
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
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

Calling `ko build --bare ./cmd/worker_small` generates the image for the small
worker. Without arguments `ko build --bare` builds all entries from
`.ko.yaml`.

## 4. Multi‑Arch Build

```bash
ko build --bare \
  --platform=linux/amd64,linux/arm64 \
  ./cmd/...
```

The `--bare` flag tells `ko` to use the existing Dockerfiles as-is while cross-compiling for both `amd64` and `arm64`. Use `ko publish` if you want to push directly.

## 5. Build Cache & Signing

Create a local cache directory so `ko` can reuse layers:

```bash
mkdir -p $HOME/.cache/ko
export KOCACHE=$HOME/.cache/ko
```

Builds become faster when `KOCACHE` points to this directory.
To sign images and store their SBOMs:

```bash
ko build --image-refs=images.txt ./cmd/...
cosign sign --yes --key <your-key> $(cat images.txt)
```

## 6. Kubernetes Option

If you run Kubernetes locally, forward the registry service so `ko` can push to it:

```bash
kubectl port-forward --namespace kube-system svc/registry 5000:5000
```

The build command stays the same.

## 7. Troubleshooting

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

