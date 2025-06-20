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
