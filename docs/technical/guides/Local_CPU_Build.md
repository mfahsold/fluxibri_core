---
title: Local CPU Build
summary: Run Fluxibri entirely with llama.cpp on your local machine.
updated: 2026-12-20
---

# Local CPU Build

Fluttering like a hummingbird ready for takeoff, your workstation can run Fluxibri without a GPU.

This guide summarises how to compile the C++ bindings, set up the environment and launch the services directly.

## 1. Prepare the Repository

1. Install Go >= 1.25 and CMake.
2. Clone the repository and initialise the llama submodule:
   ```bash
   git clone https://github.com/mfahsold/fluxibri_core.git
   cd fluxibri_core
   ```
   Run `scripts/setup_llama_cpp.sh` to clone `third_party/llama.cpp` and build
   `libllama.a`. The build system uses the checked-in sources and does not clone
   anything else.

### Quickstart snippet

*A gentle breeze simplifies the journey.*

Check the [Quickstart](../../README.md#quickstart) for the full snippet. The helper compiles llama.cpp with `-DGGML_K_QUANTS=ON`. After building the library you can run:

```bash
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

which sets the CGO variables for subsequent `go build` commands.

## 2. Compile llama.cpp

Run the helper script once per architecture. Initialise the submodule first:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
```

Then execute:
```bash
bash scripts/setup_llama_cpp.sh --verbose
```
It compiles `libllama.a` under `third_party/llama.cpp/build/<arch>/`.
The helper now passes `--parallel $(cores)` to CMake, where `cores` uses
`nproc` if available and otherwise `sysctl -n hw.ncpu` on macOS. Override the
number of jobs with `MAKE_JOBS` or set `CMAKE_BUILD_PARALLEL_LEVEL` before
running the script.

The Go wrapper `pkg/llm_service/llama_native.go` now includes the official
`llama.h` headers. The library built by the script is linked via CGO flags, so
no inline stubs remain.

## 3. Export CGO Flags

Load the required compiler and linker paths so `go build` can find the static library:
```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```
Check the variables with `env | grep CGO_`.

`PKG_CONFIG_PATH` must be absolute when running tests so `pkg-config` finds
`llama.pc` correctly. Use `$(pwd)` to create the path:
```bash
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
```

## 4. Configure the Models

Copy the sample environment file and point `SMALL_MODEL_REPO` or `SMALL_MODEL_PATH` to a tiny model for testing:
```bash
cp .env.example .env
```
Set `FLUXIBRI_BACKEND=llama.cpp` to use the local backend. Run `go run ./cmd/fluxibri model env` to fetch the weights or call `./fluxibri model env` after building the CLI.

## 5. Build and Launch

`scripts/quickstart.sh` builds `fluxibri` automatically.
For custom or cross‑compiled binaries see the [Onboarding Overview](../../onboarding/README.md), then run:
```bash
./fluxibri devstack --build
```
This command builds the CLI and starts all services in the foreground. Press Ctrl‑C to stop them.

## 6. Run the Tests

Use the standard Go test suite to verify your build:
```bash
CGO_ENABLED=1 go test -tags llama ./...
```
All tests should pass when the CGO flags and model paths are correct.

Your hummingbird is now airborne. Later you can explore containerised builds or GPU backends, but this setup lets you experiment locally at full speed.
