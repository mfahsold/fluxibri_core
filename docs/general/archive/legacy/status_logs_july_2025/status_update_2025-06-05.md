# Project Status 2025-06-05

This overview summarizes the current backlog from the README. Entries
are marked according to their progress:

-   **✔ Stable:** Feature works in practice and has tests.
-   **🧪 Needs testing:** Feature implemented but not yet validated.
-   **⏳ Open:** Implementation pending or problems remain.

# # Orchestrator (ORC)

  -----------------------------------------------------------------------
  ID        Short description                         Status
  --------- ----------------------------------------- -------------------
  ORC-02    gRPC-Health-Service                       ✔ Stable

  ORC-03    New RPCs (GenerateStream, Ping,           ✔ Stable
            WakeWorker)                               

  ORC-04    Dynamic node management via NodeRegistry  ⏳ Open
            (auto-register and heartbeat)             

  ORC-06    Policy engine for energy-aware scheduling ⏳ Open
  -----------------------------------------------------------------------

# # Worker (WRK)

  ID       Short description                          Status
  -------- ------------------------------------------ ----------
  WRK-03   Real-time token streaming in Phi-3         ✔ Stable
  WRK-04   Attach big worker (Mistral stub)           ✔ Stable
  WRK-07   Enable multi-CPU threading on Pi 5         ⏳ Open
  WRK-10   Autostart via systemd --user               ⏳ Open
  WRK-14   MoE gating logic and lazy expert loading   ⏳ Open

# # Retrieval (CTX)

-   All items still open and require implementation:
-   CTX-07 Embedding cache in RedisSearch -- 🧪 Needs testing
-   CTX-09 Table-aware chunking heuristic
-   CTX-11 Benchmark suite: Recall@k & latency
-   CTX-14 LangChain agent for shell tools
-   CTX-16 Cross-encoder reranking for top-k results
-   CTX-17 Evaluate self-reflective retrieval loop (Thought Evolve
    prototype)
-   CTX-18 gRPC backchannel for dynamic context fetch via Redis -- 🚧 In
    progress
-   CTX-19 Evaluate MP4 vector store (Memvid)
-   CTX-20 Memvid reindex when battery full
-   CTX-21 Incremental update of the Memvid index
-   CTX-22 Parallelize HybridRetriever
-   CTX-23 Better hint when Memvid is missing

# # Energy Manager (ENG)

-   ENG-02 Integrate PV forecast API -- ⏳ Open
-   ENG-04 Battery degradation learning -- ⏳ Open
-   ENG-06 Export Grafana dashboard -- ⏳ Open
-   ENG-10 Expose energy metrics via gRPC or Redis -- ⏳ Open
-   ENG-11 Predictive scheduling to wake GPU workers -- ⏳ Open

# # CLI & Tools

-   CLI-09 `Fluxibri run` with live stream -- 🧪 Needs testing
-   CLI-11 Naming workshop stub -- 🧪 Needs testing
-   CLI-14 Alpha workshop -- 🧪 Needs testing
-   CLI-15 Alpha name planner -- 🧪 Needs testing

# # Container & Monitoring

  ID       Short description                 Status
  -------- --------------------------------- ----------
  CNT-10   Dockerfile + Compose for worker   ✔ Stable
  MON-11   Prometheus-Exporter               ✔ Stable

# # Deployment & K3s

  ID       Short description                                 Status
  -------- ------------------------------------------------- ---------
  DEP-01   Evaluate k3s as lightweight orchestrator          ⏳ Open
  DEP-02   Provide manifests for orchestrator and workers    ⏳ Open
  DEP-03   Guide for installing k3s and deploying Fluxibri   ⏳ Open

# # CI & Testing

  -------------------------------------------------------------------------------------
  ID        Short description                                       Status
  --------- ------------------------------------------------------- -------------------
  CI-07     GitHub CI badge & coverage badge (current line-rate     ✔ Done
            0.3214 ≈32%, goal 85%)                                  

  TST-06    bg_process fixture CI runtime \< 60 s;                  ✔ Stable
            running_worker\_\* fixtures recommended                 

  QA-08     Chaos-Monkey cron (kill -9 worker); see                 ⏳ Open
            [../tests/README.md](../../technical/tests/README.md)   

  QA-10     RediSearch failover tests                               ✔ Stable

  QA-13     Energy regression alert via Prometheus rule             ⏳ Open

  QA-15     Windows runner smoke (optional)                         ⏳ Open
  -------------------------------------------------------------------------------------

# ## Open Risks

-   Big worker needs a lot of RAM and loads slowly (see README section
    *Main Risks*).
-   Energy API exists only as a stub; real sensor integration is
    missing.
-   Go-based retriever with RediSearch is stable; Memvid backend remains
    experimental.
