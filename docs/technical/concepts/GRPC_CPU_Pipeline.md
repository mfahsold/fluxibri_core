---
title: gRPC CPU Pipeline
summary: Implementation plan for a CPU-based prompt-to-answer pipeline with streaming.
updated: 2025-07-12
---

*Featherlight messages dart from node to node, weaving a fast response from tiny models.*

This concept outlines a distributed setup that uses **gRPC** to deliver prompt answers on standard CPUs. A scheduler forwards incoming requests to worker nodes, each hosting a lightweight model such as TinyLLaMA or Phi-1.5. Before generating a reply, workers query a **memvid** knowledge store to enrich the prompt with relevant context. Tokens stream back to the client as soon as they are produced.

## Architecture

1. **Scheduler** – receives prompts and selects an idle worker. It performs health checks and balances load across the cluster.
2. **LLM Service** – runs on each node and loads a quantised model via llama.cpp. It contacts the context builder and streams tokens over gRPC.
3. **Context Builder** – fetches related text chunks from memvid so the model has accurate background information.
4. **Memvid Server** – stores embeddings inside an MP4 file and answers semantic search queries in milliseconds.

The scheduler keeps a persistent gRPC connection to each worker. A request triggers the context search and then the model generates tokens sequentially. The worker sends each token through the stream immediately, reducing the time to first byte.

## Reliability

Workers update heartbeat keys so unhealthy nodes are removed automatically. The scheduler retries requests with a different node if a connection fails. All channels use TLS to keep prompts private.

## Build and installation

*A hummingbird assembles each tool before the first flight.*

1. Run `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` to clone
   **llama.cpp** and compile `libllama.a`. The script applies
   `-DCMAKE_POSITION_INDEPENDENT_CODE=ON` automatically. If the linker complains
   about `can not be used when making a PIE object`, rebuild with `--force` so
   `-fPIE` is active.
2. Export the CGO variables:

   ```bash
   go run ./cmd/llama_flags > local_env/llama_env.sh
   source local_env/llama_env.sh
   ```

   `CGO_CFLAGS` and `CGO_LDFLAGS` now point to the freshly built library.
3. Set `SMALL_MODEL_REPO` to a Phi‑1.5 GGUF repo (or adjust
   `SMALL_MODEL_PATH`/`ONNX_MODEL_PATH` if you already downloaded one).
4. Compile the scheduler and worker binaries using `make build`. The target
   fails fast if `libllama.a` is missing.
5. Run `pre-commit` and `go test ./...` to verify the bindings before
   deploying the worker nodes.

**Takeaway:** build llama.cpp once, export the flags and the Go binaries will
compile reproducibly across machines.

## Takeaway

Streaming with gRPC lets even small CPU models feel responsive. Memvid provides quick context and the scheduler ensures every node shares the workload.
