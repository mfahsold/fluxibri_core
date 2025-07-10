---
title: Architecture Snapshot
summary: ASCII map of the hummingbird stack built on the latest llama.cpp sources.
updated: 2025-06-21
---

Like a hummingbird sipping the freshest nectar, Fluxibri stays nimble by tracking the latest `llama.cpp` sources.

Client (OpenAI API Request)
        |
        v    HTTP (OpenAI JSON)                 +----------------------+
    [ Fluxibri API-Server ]                     |  Retriever Service   |  (RedisSearch / Memvid)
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

The retriever can read context from RedisSearch or from a **Memvid** MP4 index. When Memvid is active, the context builder writes each snippet into the video file so searches work even offline.

## Keeping llama fresh

Regularly sync the third-party sources to benefit from upstream fixes:

```bash
scripts/setup_llama_cpp.sh --arch amd64   # uses all cores
```

**Takeaway:** A clean build with the latest `llama.cpp` and `llama.cpp` keeps our hummingbird in the air.
