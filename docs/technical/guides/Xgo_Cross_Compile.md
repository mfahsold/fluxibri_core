---
title: Xgo Cross Compile
summary: Install and use xgo to build ARM64 binaries on an x86 host.
updated: 2025-07-19
---

*A humble hummingbird ushers us in.*

# Cross-Compile Go with xgo

[xgo](https://github.com/karalabe/xgo) bundles the Go toolchain and ARM cross compilers in a Docker image. The helper wrapper downloads the image automatically and runs your build inside a container. This makes it easy to produce `arm64` binaries on an `amd64` machine without installing a full cross toolchain locally.

Note: Once the binaries are built, continue with the [Quickstart section](../../README.md#quickstart) to run the stack.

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
- CGO dependencies such as `libllama.a` must exist for the target platform. Use `scripts/setup_llama_cpp.sh` to build the library before running xgo.
- xgo produces static binaries. Use them in Docker images or copy them to ARM devices directly.

With xgo you can cross-compile Go services even when CGO is enabled, without maintaining a custom toolchain on your host.

## 4. RISC-V Support

Like our hummingbird hovering over uncharted flora, RISC-V builds remain experimental.

The Go toolchain itself supports `linux/riscv64` targets. You can try a manual build with:

```bash
GOOS=linux GOARCH=riscv64 CGO_ENABLED=1 \
CC=riscv64-linux-gnu-gcc go build ./cmd/worker_small
```

Set `GORISCV64=rva22u64` or `rva20u64` if your hardware requires a specific profile.

xgo does not provide a RISC-V image yet ([issue #114](https://github.com/karalabe/xgo/issues/114)). Installing a full cross toolchain and adjusting the Makefile is currently required.

**Takeaway:** RISC-V compilation works with vanilla `go build` once a suitable cross compiler is installed, but there is no xgo shortcut for now.

## 5. FreeBSD Builds

Gliding over briny waves our hummingbird lands on a sturdy FreeBSD branch.

xgo ships a Clang-based toolchain and the necessary FreeBSD sysroot. Cross-compile the services with:

```bash
xgo --targets=freebsd/amd64 ./cmd/orchestrator
xgo --targets=freebsd/amd64 ./cmd/retriever
```

Swap `amd64` for `arm64` if you run a 64‑bit ARM FreeBSD host. The workflow mirrors the Linux steps; no extra dependencies are required.

**Takeaway:** FreeBSD builds work out of the box once you set the `freebsd/<arch>` target.
