---
title: LlamaCPP Setup
summary: Build the llama.cpp library and export CGO flags.
updated: 2026-11-20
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
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

to load the CGO variables.

## 1. Build llama.cpp

Run the helper once after cloning and initialising the submodule:

```bash
git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
git config -f .gitmodules submodule.third_party/llama.cpp.branch master
git submodule sync third_party/llama.cpp
git submodule update --init --remote third_party/llama.cpp
scripts/install_go_local.sh
```
`git submodule sync` refreshes submodule paths from `.gitmodules` so the update
step sees the correct directory.


Pass `--latest` to pull the newest upstream commit before building. The
quickstart script sets this flag automatically unless `FETCH_LATEST_LLAMA=0`.


Fluxibri fetches `llama.cpp` as a submodule. The helper builds `libllama.a` under `third_party/llama.cpp/build/<arch>` for your architecture and copies the archive to `build/libllama.a` for reuse across clean checkouts. Run `make clean` to wipe these artifacts or `--force` when the revision changes.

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
mkdir -p build/$(go env GOARCH) && cd build/$(go env GOARCH)
cmake .. \
  -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF \
  -DCMAKE_INSTALL_PREFIX=$PWD/install
cmake --build . --parallel
cmake --install . --prefix "$PWD/install"
```

Expose the package configuration so tools can discover it:

```bash
export PKG_CONFIG_PATH=$PWD/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}
pkg-config --exists llama && echo "llama.pc ✅"
```

Now `pkg-config` returns the flags needed for the Go bindings:

```bash
pkg-config --cflags llama  # -I.../include
pkg-config --libs llama    # -L.../lib -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a
```

### Static vs shared libraries

*A swift pivot chooses the right feathers.*

The default static build writes a `llama.pc` file with colon-prefixed archives so
`pkg-config --libs llama` resolves to `-l:libllama.a` and related ggml archives.
If you prefer a shared library, rerun CMake with `-DBUILD_SHARED_LIBS=ON` and
install the resulting `.so` instead. Alternatively call
`scripts/setup_llama_cpp.sh --shared` which performs the same steps. Ensure
`PKG_CONFIG_PATH` points to that install directory so CGO picks up `-lllama`
from the new file.

**Takeaway:** edit the `llama.pc` file or enable shared builds to satisfy CGO’s
linker.

`libllama.a` already contains the common routines, so a `-lcommon` flag is unnecessary.

## 3. Export CGO flags

After the build finishes the script prints a `PKG_CONFIG_PATH` export line like:

```bash
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
```

Go invokes `pkg-config` automatically via CGO, so no manual `CGO_*` variables are needed.

If you prefer a persistent setup, append this line to your shell profile.

## Linking multiple ggml archives

*A gentle hover brings extra libraries into focus.*

From v0.3 onward `llama.cpp` splits its matrix kernels across three archives.
Earlier revisions of this guide required explicit linker flags for each archive.
The generated `llama.pc` file now covers these dependencies. As long as
`PKG_CONFIG_PATH` points to the install folder, Go picks up all required
libraries automatically.

**Takeaway:** build once with the script and export `PKG_CONFIG_PATH` to reuse
the static archives across builds.

## 4. Verify the build

*A swift flutter checks our wings.*

Run the helper to confirm your environment. The setup script produces the
`check_llama_env` binary automatically after verifying the archives:

```bash
./check_llama_env        # binary from setup_llama_cpp.sh
# or run directly from sources
go run ./cmd/check_llama_env
```

The tool inspects `libggml-cpu.a` (or `libllama.a` on very old revisions) and looks for the
`ggml_backend_cpu_repack_buffer_type` symbol. If it’s missing in both archives
the library is outdated—rebuild with `scripts/setup_llama_cpp.sh --force`.
It also checks `libggml-cpu.a` for `quantize_row_q4_0` to confirm **k‑quants** were compiled. If this symbol is absent
rebuild the bindings with `--force`.
Finally the helper verifies that no unresolved symbols remain when combining `libllama.a`,
`libggml-cpu.a`, `libggml.a` and `libggml-base.a`.
For shell scripts use `scripts/check_llama_env.sh` as an equivalent check. When
the helper binary is missing the wrapper builds it first. If the verification
fails the wrapper rebuilds llama.cpp with `--force` and re-runs the check
automatically.

`scripts/check_prereqs.sh` performs the same verification and ensures
`third_party/llama.cpp/build/$(go env GOARCH)/libllama.a` exists before tests
start. If the archive is missing but the `.stamp` file remains, rerun the setup
script with `--force` to rebuild.

The command exits silently when `libllama.a` and the CGO flags are in place.
Otherwise it prints a hint to rebuild or source the env file.

## 5. CPU Build Stability

*A steady wingbeat keeps the build from stalling.*

Rebuild the library with AVX flags appropriate for your CPU to avoid `illegal instruction` errors. This step relates to **WRK-12** in [the roadmap](../../general/roadmap.md).

**Takeaway:** match the build to your CPU features to ensure stability.

## Cross-compiling to ARM64

*A chirp leaps across architectures.*

When targeting Raspberry Pi 5 or other ARM64 hardware, compile the library with the provided toolchain file. It acts as a small placeholder for future native builds:

```bash
cmake -B build/arm64 -DCMAKE_TOOLCHAIN_FILE=toolchain_arm64.cmake
      -DGGML_K_QUANTS=ON ..
cmake --build build/arm64 --parallel $(nproc)
```

Then run `scripts/setup_llama_cpp.sh --arch arm64` to copy the archive into `${LLAMA_OUT_DIR:-third_party/llama.cpp/build}/arm64`. If `aarch64-linux-gnu-gcc` is available the script performs the cross build automatically. Afterwards load the environment:

```bash
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/arm64/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

This ensures the Go binaries link against the ARM library when building multi-arch Docker images.

To prepare both architectures in one pass run:

```bash
scripts/setup_llama_cpp.sh --arch amd64,arm64
```

The helper cycles through each target and places the archives under
`third_party/llama.cpp/build/<arch>` so subsequent builds just load the
appropriate `pkg-config` path.

## Cross-compiling to AMD64

*A brisk flap returns to familiar ground.*

Install the x86_64 cross toolchain on an ARM64 host:

```bash
sudo apt-get update
sudo apt-get install -y gcc-x86-64-linux-gnu g++-x86-64-linux-gnu
```

With the compilers in place run:

```bash
scripts/setup_llama_cpp.sh --arch amd64
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
fluxibri build -p linux/amd64
```
The helper detects a cross compilation on ARM64 and selects `x86_64-linux-gnu-gcc` automatically when present.
Set `PKG_CONFIG_PATH` to `third_party/llama.cpp/build/amd64/install/lib/pkgconfig` so Go finds the x86 library during multi-arch builds.
This prepares the library and containers for x86_64 images.

## Debugging unresolved ggml symbols

*A determined hum merges our libraries into one.*

Run `nm -u lib*.a | grep ggml_` inside the `install/lib` directory to
check whether `libllama.a` still references missing `ggml_*` symbols.
If any appear, either combine all archives into a single fat archive or
switch to shared libraries.

### Option A: Build a fat archive

```bash
cd third_party/llama.cpp/build/$(go env GOARCH)/install/lib
ar -M <<EOF2
CREATE libllama_all.a
ADDLIB libllama.a
ADDLIB libggml.a
ADDLIB libggml-cpu.a
ADDLIB libggml-base.a
SAVE
END
EOF2
```

Update the CGO flags so Go links `libllama_all.a` instead of the
separate archives.

### Option B: Enable shared libraries

Configure CMake with `-DBUILD_SHARED_LIBS=ON` and ensure
`PKG_CONFIG_PATH` and `LD_LIBRARY_PATH` include the install directory so
CGO finds `libllama.so`.

When linking each archive manually keep the order
`-llama -lggml -lggml-cpu -lggml-base`.

**Takeaway:** unresolved symbols vanish once all ggml archives are
linked or the shared build is active.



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
