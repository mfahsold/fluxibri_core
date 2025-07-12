---
title: LlamaCPP Setup
summary: Build the llama.cpp library and export CGO flags.
updated: 2026-11-05
---

*A nimble hummingbird lines up the build steps before taking flight.*

This guide explains how to build the `llama.cpp` library and configure the Go binding.

### Quickstart snippet

*A tiny glide reveals the easiest path.*

The [Quickstart](../../README.md#quickstart) shows the commands in context. After building the library you can run:

```bash
source local_env/llama_env.sh
```

to load the CGO variables.

## 1. Build llama.cpp

Run the helper once after cloning:

```bash
scripts/install_go_local.sh
```

It downloads the sources into `third_party/llama.cpp` and builds `libllama.a` under `third_party/llama.cpp/build/<arch>` for your architecture. Pass `--force` to rebuild when the revision changes or when new quantisation helpers appear.

To enable link time optimisation and extra quantisation features use:

```bash
LLAMA_LTO=1 scripts/setup_llama_cpp.sh --lto --arch $(go env GOARCH)
```

This increases the build time but squeezes out a few more tokens per watt.

By default LTO is disabled. The script now also enables the K-quantisation helpers
(`-DLLAMA_K_QUANTS=ON`) and compiles the sources with `-fPIC` while linking with
`-fPIE`. These options prevent linker errors like `can not be used when making a PIE object; recompile with -fPIC`.
The Go bindings now set the same flags via `#cgo` so both the helper and your
regular `go build` use position-independent code.
If the linker complains about missing `quantize_row_*` symbols rebuild with `--force`
to ensure `libllama.a` includes the updated objects.

## 2. Export CGO flags

After the build finishes the script prints export lines like:

```bash
export CGO_CFLAGS="-Ithird_party/llama.cpp -Ithird_party/llama.cpp/common -Ithird_party/llama.cpp/ggml/include"
export CGO_LDFLAGS="-Lthird_party/llama.cpp/build/$(go env GOARCH) -llama -lcurl"
```

You can paste them into your shell or generate the file programmatically:

```bash
go run ./cmd/llama_flags > local_env/llama_env.sh
```

Then source it with:

```bash
source local_env/llama_env.sh
```

**Takeaway:** build once with the script and ensure `CGO_LDFLAGS` points to the `build/<arch>` directory when compiling or testing.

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
