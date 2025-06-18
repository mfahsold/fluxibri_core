---
title: Xgo Cross Compile
summary: Install and use xgo to build ARM64 binaries on an x86 host.
updated: 2025-07-19
---

# Cross-Compile Go with xgo

[xgo](https://github.com/karalabe/xgo) bundles the Go toolchain and ARM cross compilers in a Docker image. The helper wrapper downloads the image automatically and runs your build inside a container. This makes it easy to produce `arm64` binaries on an `amd64` machine without installing a full cross toolchain locally.

Note: Once the binaries are built, continue with [Quickstart](Quickstart.md) to run the stack.

## 1. Install xgo

```bash
go install github.com/karalabe/xgo@latest
```

The binary ends up in `$(go env GOPATH)/bin` unless `GOBIN` is set. Ensure that directory is in your `PATH` so the `xgo` command is available.

## 2. Build for ARM64

Run `xgo` from the repository root and pass the package path. The example below compiles the small worker for Linux ARM64:

```bash
xgo --targets=linux/arm64 ./cmd/worker_small
```

The command fetches the `karalabe/xgo-latest` Docker image if missing, then builds the binary inside that container. The resulting file appears in the current directory as `worker_small-linux-arm64`.

To build several binaries at once, call `xgo` for each package:

```bash
xgo --targets=linux/arm64 ./cmd/orchestrator
xgo --targets=linux/arm64 ./cmd/retriever
```

You can specify additional Go build flags, for example:

```bash
xgo --targets=linux/arm64 --ldflags='-s -w' ./cmd/worker_small
```

## 3. Notes

- Docker must be installed and running because xgo relies on containers.
- CGO dependencies such as `libbinding.a` must exist for the target platform. Use `scripts/setup_llama_cpp.sh` to build the library before running xgo.
- xgo produces static binaries. Use them in Docker images or copy them to ARM devices directly.

With xgo you can cross-compile Go services even when CGO is enabled, without maintaining a custom toolchain on your host.
