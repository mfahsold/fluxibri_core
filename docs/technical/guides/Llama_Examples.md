---
title: Llama Examples
summary: Compile llama.cpp samples and run a tiny model.
updated: 2027-08-20
---

*A gentle flutter builds the demo binaries.*

Run the helper to compile the examples:

```bash
bash scripts/build_llama_examples.sh
```

This mirrors the standard build but enables `LLAMA_BUILD_EXAMPLES` while tests remain disabled.
The binaries appear under `third_party/llama.cpp/build/$(go env GOARCH)/bin`.

Point `run_small_model.sh` at any GGUF file to verify the setup:

```bash
MODEL_PATH=/path/to/tiny.gguf THREADS=4 scripts/run_small_model.sh
```

The wrapper calls `llama-cli` with the chosen model and thread count and prints a short reply.
