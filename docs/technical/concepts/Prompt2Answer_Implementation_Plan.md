---
title: Prompt-to-Answer Implementation Plan
summary: Detailed steps to deploy the distributed Prompt-to-Answer pipeline.
updated: 2026-12-12
---

*A nimble hum guides each request across our cluster.*

This document expands on the existing [Prompt-to-Answer Pipeline](Prompt2Answer_Pipeline.md) and shows how to set up a multi-node environment with Redis heartbeats and memvid retrieval. The goal is a lightweight yet robust system that runs on laptops or desktops without extra databases.


## Prerequisites

*A gentle flap ensures every tool is ready.*

1. Install the packages from [System Requirements](../technical/guides/System_Requirements.md) or run:

   ```bash
   ./fluxibri install --yes
   ```
2. Build the native library and export the environment:

   ```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```
   Detailed instructions for this step are in the [Local CPU Build guide](../technical/guides/Local_CPU_Build.md#2-compile-llamacpp).
3. Launch a MemVid server as described in [MemVid Server](../technical/guides/MemVid_Server.md)[^memvid_repo].

## Components and registry
1. **Orchestrator** – entry point written in Go. It exposes gRPC endpoints and reads worker information from Redis.
2. **Workers** – small binaries hosting a local LLM such as TinyLLaMA or Phi-1.5. Each worker registers itself in Redis using `HSET node:<id>` and refreshes a heartbeat key every few seconds.
3. **Retriever** – converts prompts to embeddings and searches memvid for context chunks.
4. **memvid** – the vector store storing embeddings in MP4 files for sub-100 ms lookup.

Example registration:

```bash
HSET node:$ID status idle modelClass gemma addr 10.0.0.5
EXPIRE node:$ID 30
```

Workers send `SETEX node:$ID:hb 10 OK` so the orchestrator knows they are alive.

### CPU inference setup

*Tiny cores flutter yet hold immense knowledge.*

Each worker loads a quantised GGUF model with `llama.cpp`[^llama]. Models like TinyLLaMA and Phi‑1.5 fit in under 2 GB when quantised to 4‑bit[^quant]. The service uses memory‑mapped loading and spawns `runtime.NumCPU()` threads so laptops respond quickly without draining RAM.

To ensure the static library links reliably the helper script compiles
`llama.cpp` with `-fPIC` and links with `-fPIE`. The Go binding repeats these
flags via `#cgo` so even plain `go build` produces position independent
binaries. Rebuild with `scripts/setup_llama_cpp.sh --force` whenever linker
errors mention `recompile with -fPIC`.
On arm64 hosts the helper selects `--arch arm64` automatically. Cross-compiling
from x86_64 uses `toolchain_arm64.cmake`.
The orchestrator also reads `infra/nodes.yaml` for a persistent inventory:

```yaml
worker_small:
  ip: 127.0.0.2
  mac: "54:E1:AD:0C:06:BE"
worker_big:
  ip: 127.0.0.3
  mac: "04:7B:CB:C4:C2:2C"
```

Set `ORCHESTRATOR_HOST` and `ORCHESTRATOR_GRPC_PORT` in the `.env` so each worker connects to the correct node. More details are documented in the [Node Registry guide](../technical/guides/NodeRegistry.md).

## Request flow

```go
func handlePrompt(p string) (string, error) {
    ctxEmb := embedModel.Encode(p)
    res := memvidClient.Search(ctxEmb, 5)
    ctx := concatChunks(res)
    w := chooseWorker(redisNodes, modelClass)
    model := w.model
    if useLoRA {
        model = lora.MetaMix(model, adapter)
    }
    return callWorkerRPC(w.addr, p, ctx, model)
}
```

*Wings beat as adapters join the tune.* Workers read an optional `adapters` list from each job and call `lora.MetaMix` before generation. The helper merges the base weights with all listed `.safetensors` files so specialised knowledge flows through the answer.

The orchestrator picks an idle worker, attaches optional LoRA adapters and streams the request via TLS-secured gRPC. Each worker expands the prompt with the retrieved context and returns tokens as soon as they are generated. On failure the orchestrator retries with a different node and marks the first one as faulty.

## Communication variants

- **Direct gRPC** – low latency, orchestrator connects to `worker.addr` and waits for the reply.
- **Redis Streams** – optional queue for offline mode. Jobs are pushed to `jobs:<class>` and workers use consumer groups to acknowledge them.

Both modes add the memvid context and model configuration to the payload so the worker can answer precisely.

## Context builder

*A patient hum gathers snippets for every reply.*

Place Markdown files in `CTX_DOC_DIR` and build the index once:

```bash
go run ./cmd/context_builder
go run ./cmd/retriever
```

The retriever exposes a gRPC endpoint that the orchestrator calls before each job. See the [Context Builder Workflow](../technical/guides/Context_Builder_Workflow.md) for details and references to early memvid experiments.[^memvid]

To use the MP4-based index set `CTX_STORE=memvid` in the `.env`. Without this flag the retriever falls back to the RediSearch backend.

## Reliability notes

- Workers update their heartbeat key to keep the registry fresh. Missing heartbeats remove the node automatically.
- The orchestrator retries jobs with exponential backoff. Failed nodes are marked with `status=error` in Redis.
- Logs contain a request ID and node name using the [zap](https://github.com/uber-go/zap) package.

## CPU-friendly models

*A quiet beat runs through small wings.*

TinyLLaMA 1.1B and Phi-1.5 keep memory use under 2\u202fGB when quantised to GGUF 4-bit. Workers load the model once at startup using mmap support from llama.cpp so multiple requests run without reloading. Each worker handles one request at a time. Start the process with enough threads to match the core count for best throughput.

Both models consistently rank near the top of the HuggingFace leaderboard for sub‑2 B parameter models and reach **5–12 tokens/s** on common laptop CPUs[^hwbench][^hf]. Their small footprint lets a single node host several workers in parallel while still answering with respectable accuracy.


## sLLAMA approach

*Even lighter wings may carry us further.*

sLLAMA trims the layer width of the LLaMA architecture to squeeze under one billion parameters without losing too much accuracy. Investigate whether a fluxibri-specific checkpoint could run on entry-level laptops. The goal is to keep latency below one second per reply while fitting entirely in memory.

## Streaming tokens

*A steady breeze returns each token as soon as it forms.*

The gRPC `GenerateStream` RPC streams tokens to the orchestrator. The worker loops over llama.cpp's prediction API and sends every token through `stream.Send` until the model signals completion. Streaming shortens the time to first token and allows the orchestrator to relay output immediately.

## Implementation notes

*The hummingbird polishes its nest with care.*

Compile llama.cpp as a static library with position independent code. Bindings from go-llama.cpp link against this archive. Run `pre-commit` and the Go tests so the pipeline stays reliable. See [Local CPU Build](../technical/guides/Local_CPU_Build.md#2-compile-llamacpp) for the full build steps.[^build]
The helper `fluxibri devstack --build` wraps these steps and ensures `libllama.a` exists before the workers start.

```go
func verifyLlama() error {
    arch := runtime.GOARCH
    lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
    out, err := exec.Command("nm", "-g", lib).Output()
    if err != nil {
        return err
    }
    repack := regexp.MustCompile(`[TW] .*ggml_backend_cpu_repack_buffer_type`)
    quant := regexp.MustCompile(`[TW] .*quantize_row_q4_0`)
    if !repack.Match(out) || !quant.Match(out) {
        return errors.New("rebuild llama.cpp with --force")
    }
    return nil
}
```

Workers call this helper during startup to refuse running with a faulty library.

```go
func verifyLlama() error {
    arch := runtime.GOARCH
    lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
    out, err := exec.Command("nm", "-g", lib).Output()
    if err != nil {
        return err
    }
    repack := regexp.MustCompile(`[TW] .*ggml_backend_cpu_repack_buffer_type`)
    quant := regexp.MustCompile(`[TW] .*quantize_row_q4_0`)
    if !repack.Match(out) || !quant.Match(out) {
        return errors.New("rebuild llama.cpp with --force")
    }
    return nil
}
```

The workers call this helper during startup to refuse running with a faulty library.
## Security

All gRPC calls should use TLS. Redis may also run with TLS and authentication. Workers can optionally verify the orchestrator certificate for mutual TLS.

## Takeaway

Heartbeats and memvid make the pipeline responsive even on small hardware. Load balancing across nodes keeps latency low while retries provide fault tolerance.

[^build]: Build instructions taken from the Local CPU guide lines 16–45【ca2144†L1-L35】.
[^memvid]: Blog posts and early papers are listed under the references section of the MP4 Vector Store guide【97b22f†L248-L261】.
[^llama]: The official repository detailing build flags and supported models lives at <https://github.com/ggerganov/llama.cpp>.
[^memvid_repo]: MemVid source code and examples are hosted at <https://github.com/Olow304/memvid>.
[^quant]: The ONNX Runtime quantization guide explains INT4 CPU optimizations <https://onnxruntime.ai/docs/performance/model-optimizations/quantization.html>.
[^hwbench]: Token rates from the Local Hardware Performance table lines 13–20【fe88c1†L13-L20】.
[^hf]: Ranked results appear on the HuggingFace Open LLM Leaderboard <https://huggingface.co/spaces/HuggingFaceH4/open_llm_leaderboard>.
