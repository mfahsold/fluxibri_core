---
title: Architecture Snapshot
summary: ASCII map of the hummingbird stack built on the latest llama.cpp and go-llama.cpp.
updated: 2025-06-21
---

Like a hummingbird sipping the freshest nectar, Fluxibri stays nimble by tracking the latest `llama.cpp` and `go-llama.cpp` sources.

Client (OpenAI API Request)
        |
        v    HTTP (OpenAI JSON)                 +----------------------+
    [ Fluxibri API-Server ]                     |  Retriever Service   |  (optional Info-DB)
        |   (fasthttp)                         /|  (Context Builder)   |\ 
        |                                       +----------------------+
        | gRPC (Generate/Stream)                           ^
        v                                                  | gRPC (ctx)
    +--------------------+        Heartbeat/Register       |
    |  Orchestrator      |<--------------------------------+ 
    |  (Go gRPC server)  |          (NodeRegistry)         |
    +----------+---------+                                 |
       Schedule|Jobs via Redis                 +----------------------+
       & Route v (queues)                      |    Redis Server      |
            +------------+                    /|  (job & result queues)|
            | jobs.small |<---+    +--------+/ +----------------------+
            +------------+    |    |        |
            | jobs.big   |<-- |----+        | XAdd/XRead streams
            +------------+    |             |
                              |             |
          +-------------------v-------------v-------------------+
          |             Worker Nodes (gRPC clients)            |
          |                                                    |
          |  [Worker Micro]    [Worker Small]    [Worker Big]  |
          |  (e.g. Pi 5, 8GB)  (Laptop 16GB CPU) (Server GPU)   |
          |     - TinyLLM         - Phi-3 4bit      - M1-80k    |
          |     - Tools?          - Embeddings?     - GPU accel |
          +----------------------------------------------------+
               ^    ^                    |    ^
               |    +---- Backchannel <--+    | 
   SSE Stream  |         (tools & context)    | 
   to Client   |                              | 
   (via API)  +----------- result tokens ----+

## Keeping llama fresh

Regularly sync the third-party sources to benefit from upstream fixes:

```bash
git -C third_party/llama.cpp pull --ff-only
git -C third_party/go-llama.cpp pull --ff-only
git -C third_party/go-llama.cpp submodule update --init --recursive
git -C third_party/go-llama.cpp/llama.cpp apply -p1 ../patches/1902-cuda.patch
scripts/setup_llama_cpp.sh --arch amd64
```

**Takeaway:** A clean build with the latest `llama.cpp` and `go-llama.cpp` keeps our hummingbird in the air.
