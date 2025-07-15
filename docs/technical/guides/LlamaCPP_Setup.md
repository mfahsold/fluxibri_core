---
title: LlamaCPP Setup
summary: Build the llama.cpp library and export CGO flags.
updated: 2026-11-05
---

*A nimble hummingbird lines up the build steps before taking flight.*

This guide explains how to build the `llama.cpp` library and configure the Go binding.

## Prerequisites

*A warm perch prepares the build.*

- Docker, Go and CMake – install them via `./fluxibri install --yes` or follow [System Requirements](System_Requirements.md).
- On macOS ensure the Xcode command line tools are present (`xcode-select --install`).
### Quickstart snippet

*A tiny glide reveals the easiest path.*

The [Quickstart](../../../README.md#quickstart) shows the commands in context. The helper builds llama.cpp with `-DGGML_K_QUANTS=ON`. After the build run:

```bash
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

to load the CGO variables.

## 1. Build llama.cpp

Run the helper once after cloning and initialising the submodule:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
scripts/install_go_local.sh
```
`git submodule sync` refreshes submodule paths from `.gitmodules` so the update step sees the correct directory.


The repository already vendors `llama.cpp`. The helper builds `libllama.a` under `third_party/llama.cpp/build/<arch>` for your architecture and copies the archive to `build/libllama.a` for reuse across clean checkouts. Run `make clean` to wipe these artifacts or `--force` when the revision changes.

*A guided landing chooses a custom roost.*

Use the `--out-dir` flag to redirect the build into another folder. The option sets `LLAMA_OUT_DIR` internally so the CGO export lines work unchanged:

```bash
scripts/setup_llama_cpp.sh --out-dir build/amd64
```


Link time optimisation is enabled by default. The helper always
compiles the optional k‑quant kernels so the Go bindings link correctly.
Disable LTO with the `--no-lto` flag or via `LLAMA_LTO=0` when the
linker fails:

```bash
scripts/setup_llama_cpp.sh --no-lto --arch $(go env GOARCH)
```

This increases the build time but squeezes out a few more tokens per watt when
left on.

*A hidden nectar store speeds future builds.*

When `ccache` is installed the helper configures CMake's compiler launcher so rebuilds reuse cached object files.

*A quiet hum reveals hidden options.*

The default CMake flags mirror the upstream project and enable helpful warnings:

```cmake
set(CMAKE_WARN_DEPRECATED YES)
set(CMAKE_WARN_UNUSED_CLI YES)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)
```

Unless you pass `-DCMAKE_BUILD_TYPE`, the build uses the `Release` profile and populates `<build>/bin` with executables. The module path includes `cmake/` next to the source root so custom scripts can extend the configuration. These values are managed by `setup_llama_cpp.sh` and rarely need tweaking.


## 2. CMake install with pkg-config (alternative)

*A swirling breeze offers a new landing spot.*

Build and install `llama.cpp` manually when you need full control:

```bash
cd third_party/llama.cpp
mkdir -p build && cd build
cmake .. \
  -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF \
  -DCMAKE_INSTALL_PREFIX=$PWD/install
cmake --build . --parallel
cmake --install .
```

Expose the package configuration so tools can discover it:

```bash
export PKG_CONFIG_PATH=$PWD/install/lib/pkgconfig:$PKG_CONFIG_PATH
```

Now `pkg-config` returns the flags needed for the Go bindings:

```bash
pkg-config --cflags llama  # -I.../include
pkg-config --libs llama    # -L.../lib -lllama -lggml -lggml-cpu
```

`libllama.a` already contains the common routines, so a `-lcommon` flag is unnecessary.

## 3. Export CGO flags

After the build finishes the script prints export lines like:

```bash
export CGO_CFLAGS="-Ithird_party/llama.cpp -Ithird_party/llama.cpp/common -Ithird_party/llama.cpp/ggml/include"
export CGO_LDFLAGS="-L${LLAMA_OUT_DIR:-third_party/llama.cpp/build}/$(go env GOARCH) -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++"
```

If you installed via CMake, ask `pkg-config` for the same variables:

```bash
export CGO_CFLAGS="$(pkg-config --cflags llama)"
export CGO_LDFLAGS="$(pkg-config --libs llama) -lstdc++"
```

You can paste them into your shell or generate the file programmatically:

```bash
go run ./cmd/llama_flags > local_env/llama_env.sh
```

Then source it with:

```bash
source local_env/llama_env.sh
```

## Linking multiple ggml archives

*A gentle hover brings extra libraries into focus.*

From v0.3 onward `llama.cpp` splits its matrix kernels across three archives.
Earlier revisions of this guide described how the setup script merged these
`ggml` libraries into `libllama.a`. The script now keeps them separate, so link
all archives explicitly:

```bash
export CGO_LDFLAGS="-L<build>/amd64 -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++"
```

The [`llama_flags`](../../../cmd/llama_flags) tool now emits this line.
Source the file to pick up the changes before building.

To persist the linker flags across clean builds append them to your shell profile:

```bash
echo 'export CGO_LDFLAGS="-L${LLAMA_OUT_DIR:-${PROJECT_ROOT}/third_party/llama.cpp/build}/$(go env GOARCH) -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++"' >> ~/.bashrc
```

Reload the file with `source ~/.bashrc`.

**Takeaway:** build once with the script and ensure `CGO_LDFLAGS` points to the `build/<arch>` directory when compiling or testing.

## 4. Verify the build

*A swift flutter checks our wings.*

Run the helper to confirm your environment. The setup script produces the
`check_llama_env` binary automatically after verifying the archives:

```bash
./check_llama_env        # binary from setup_llama_cpp.sh
# or run directly from sources
go run ./cmd/check_llama_env
```

The tool peeks inside `libllama.a` and searches for the `ggml_backend_cpu_repack_buffer_type` symbol. When that
symbol is missing it means the library is outdated—rebuild with `scripts/setup_llama_cpp.sh --force`.
It also checks `libggml-cpu.a` for `quantize_row_q4_0` to confirm **k‑quants** were compiled. If this symbol is absent
rebuild the bindings with `--force`.
For shell scripts use `scripts/check_llama_env.sh` as an equivalent check. When
the helper binary is missing the wrapper builds it first. If the verification
fails the wrapper rebuilds llama.cpp with `--force` and re-runs the check
automatically.

The command exits silently when `libllama.a` and the CGO flags are in place.
Otherwise it prints a hint to rebuild or source the env file.

## 5. CPU Build Stability

*A steady wingbeat keeps the build from stalling.*

Rebuild the library with AVX flags appropriate for your CPU to avoid `illegal instruction` errors. This step relates to **WRK-12** in [the roadmap](../../general/roadmap.md).

**Takeaway:** match the build to your CPU features to ensure stability.

## Cross-compiling to ARM64

*A chirp leaps across architectures.*

When targeting Raspberry Pi 5 or other ARM64 hardware, compile the library with the provided toolchain file:

```bash
cmake -B build/arm64 -DCMAKE_TOOLCHAIN_FILE=toolchain_arm64.cmake 
      -DGGML_K_QUANTS=ON ..
cmake --build build/arm64 --parallel $(nproc)
```

Then run `scripts/setup_llama_cpp.sh --arch arm64` to copy the archive into `${LLAMA_OUT_DIR:-third_party/llama.cpp/build}/arm64`. If `aarch64-linux-gnu-gcc` is available the script performs the cross build automatically. Afterwards load the environment:

```bash
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

This ensures the Go binaries link against the ARM library when building multi-arch Docker images.


## Troubleshooting

Skipping the setup results in linker errors such as:

```text
undefined reference to `ggml_backend_buffer_free`
```

These messages mean `libllama.a` was not found. Re-run the helper and export the variables:

```bash
scripts/install_go_local.sh
source local_env/llama_env.sh
```

For more details see the [Troubleshooting guide](Troubleshooting.md#undefined-reference-to-ggml_).
