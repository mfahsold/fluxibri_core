# Tech Stack Overview

The table below summarises the key components of Fluxibri, how they are
currently implemented and which alternatives were considered. The
evaluation draws on practical experience from the Go code base and
existing guides.

  -------------------------------------------------------------------------------
  Component         Current Implementation  Evaluation        Alternatives
  ----------------- ----------------------- ----------------- -------------------
  **Local model     `fluxibri model pull`   Works well for    HuggingFace CLI
  management**      downloads `.gguf` files quantised Llama   (heavy Python
                    via HTTP with resume    models on CPU. Go stack); Git LFS
                    support. Models load    bindings require  (clones full repo);
                    via `llama.cpp`         care when         other runtimes like
                    bindings.               upstream changes. `vLLM` or
                                                              `ctransformers` for
                                                              GPU support.

  **Retrieval       Go retriever service    RediSearch is     Dedicated vector
  system**          using RediSearch via    stable and        DBs such as Qdrant
                    the `redissearch` store integrated with   or Milvus
                    by default. Optional    Redis; Memvid is  (feature-rich but
                    MP4-based Memvid store. experimental but  heavier).
                                            promising for     
                                            large datasets.   

  **Orchestrator    Go orchestrator queues  Simple, robust    Full frameworks
  and scheduling**  jobs in Redis Streams   design; decouples like Airflow or Ray
                    and selects workers     worker restarts.  Serve are overkill
                    based on energy mode.                     and lack energy
                                                              awareness.

  **Energy          Separate service reads  Unique approach   Generic smart-home
  management**      PV and battery data and for local         systems could
                    sets `eco`, `balanced`  clusters. Needs   provide the data
                    or `performance`. Can   reliable sensor   but not the
                    wake big worker via     APIs.             orchestration
                    WoL.                                      logic.

  **UI and CLI**    Cobra-based CLI;        Lightweight and   Web dashboard or
                    minimal TUI for tests.  scriptable; no    OpenAI-compatible
                                            GUI yet.          API as future
                                                              option.

  **Thought Evolve  Experimental            Good demo of      Larger models or
  workshop**        multi-agent naming      multi-agent setup classic genetic
                    tool. Uses simple       but results       algorithms offer
                    heuristics to rank      depend heavily on alternatives but
                    suggestions.            heuristics.       lose the local
                                                              focus.

  **Networking &    gRPC connects           Stable for LAN    REST or WebSocket
  builds**          orchestrator and        use; smoke tests  APIs; remote
                    workers, NFS or SMB     cover the         container
                    shares models. Buildx   NodeRegistry and  registries
                    attaches nodes over     registry setup.   
                    TCP 2375 and pushes to                    
                    the local registry.                       
  -------------------------------------------------------------------------------

This overview will be updated as the components evolve.
