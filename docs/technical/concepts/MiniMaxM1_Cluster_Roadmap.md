---
title: MiniMax-M1 Cluster Roadmap
summary: Steps to run the 80k token model across mixed hardware
updated: 2025-08-30
---

Graceful wings meet heavy weights. This roadmap sketches how the hummingbird stack will carry MiniMax-M1 across a small cluster.

## Machine-level optimisation

- **Memory-mapped weights** keep only the required blocks in RAM. Workers map GGUF segments via `mmap` and rely on the OS to page in experts lazily.
- **Lazy loading** activates experts on first use. Each expert lives in a separate file so nodes can fetch only what they need. An LRU cache keeps hot experts resident as long as memory allows.«d534d6†L11-L18»
- **Quantisation** compresses every expert to 4-bit weights or lower. This keeps a single module below ~11–23 GB and reduces disk reads.
- **Parallel I/O** prefetches upcoming segments with background threads. Nodes share a model registry via HTTP so large weights stay local after the first download.

## Development phases

1. **Proof of concept** – use an existing 4‑bit model with the orchestrator and a single worker. Verify token streaming and registration.
2. **Quantisation & tuning** – import MiniMax-M1-80k, convert to GGUF, quantise, and profile memory. Enable memory mapping and caching.
3. **Expert sharding** – distribute experts across nodes. The orchestrator forwards activation tensors to remote workers when an expert is missing locally.

## OpenAI-compatible API

A tiny fasthttp server exposes `/v1/chat/completions` and forwards requests to the orchestrator. Clients see the same streaming format as OpenAI.

## Asynchronous tools

Workers can request web or database lookups via the backchannel. Lightweight nodes run fetchers or calculators so the main LLM process stays focused on text generation.

## Pseudocode overview

```go
// Orchestrator
jobID := uuid.New()
node := scheduler.PickWorker(prompt)
redis.XAdd(node.Queue, map[string]any{"id": jobID, "prompt": prompt})
for token := range redis.XRead("stream:" + jobID) {
    if token == "[DONE]" { break }
    stream <- token
}
```

```c
// Worker loop
while ((job = nextJob(queue))) {
    state = StartInference(job.prompt)
    while ((token = GenerateNext(state))) {
        if (needsExpert(token)) {
            loadExpert(token.expertID)
            output = runExpert(token.expertID, state)
            apply(state, output)
            continue
        }
        sendToken(job.id, token)
    }
    sendToken(job.id, "[DONE]")
}
```

### Gating stub

```go
func needsExpert(tok Token) bool {
    return strings.HasPrefix(tok.Text, "<expert:")
}

func chooseWorker(prompt string) string {
    mode := energy.CurrentMode()
    if mode == "performance" && len(prompt) > 300 {
        return "big"
    }
    return "small"
}
```


## Architecture

```
Client -> API Server -> Orchestrator -> Redis queues
                                   |-> Worker Big (GPU)
                                   |-> Worker Small (CPU)
                                   `-> Worker Micro (Pi)
```

## Flow diagram

1. Client POSTs to `/v1/chat/completions`.
2. API server calls `GenerateStream` on the orchestrator.
3. Orchestrator selects a worker and writes the job to Redis.
4. Worker streams tokens back via Redis.
5. API server relays tokens to the client using SSE.

## Takeaway

MiniMax-M1 can run locally when weights are mapped, experts load on demand and caching keeps the footprint small. The phased roadmap ensures each step is measurable before scaling out.

