---
title: LLM Backend Modularity
summary: How Fluxibri selects backends and plugs in new runtimes.
updated: 2025-07-03
---

# LLM Backend Modularity

A nimble flier swaps brains mid-flight, yet the flock stays in formation.

Fluxibri separates text generation into modular backends. The environment variable `FLUXIBRI_BACKEND` chooses the implementation at runtime. The default is `llama.cpp` for local GGUF models. Alternatives include the ONNX runtime and network engines such as `vllm`, `tensorrt` or `llama-server`.

## Extending the interface

Each backend implements the `Service` interface in `pkg/llm_service`:

```
Generate(ctx, req)
Embed(ctx, req)
Close()
```

A new backend should provide these methods and be registered in `NewFromEnv` with its own configuration variables. Build tags keep optional dependencies separate. For example `onnx.go` is compiled with `-tags=onnx`, while `vllm.go` uses pure HTTP calls.

To add a runtime:

1. Implement the interface in a new file (e.g. `gguf.go`).
2. Guard heavy dependencies with a build tag when needed.
3. Extend `NewFromEnv` to handle `FLUXIBRI_BACKEND=<name>`.
4. Provide a setup script if the backend requires extra binaries.

## Takeaway

Llama.cpp now serves as the baseline so small CPU-only nodes work out of the box. The modular interface still lets us plug in ONNX, TensorRT or MLC without rewriting the orchestrator.

