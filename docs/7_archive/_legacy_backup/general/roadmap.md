# PRD Alignment 2025

*A hummingbird hovers over the bigger map, then darts to milestones.*

This roadmap aligns with the Product Requirements Document without
duplicating it. See `docs/Product_Requirements_Document.md` for the full
spec. Key flows: Distributed MoE inference, Local RAG, CLI/Cline
integration, Batch answers, and optional Plugins.

KPIs & Release Gates (derived from PRD) - Recall@10: gate ≥ 0.85 on
reference mini‑corpus; F1@10 ≥ 0.80 - P90 latency: \< 200 ms target (≤
400 ms on low‑end) for end‑to‑end ask→answer - Energy: ≥ 30% better
tokens/Joule vs baseline; ≤ 3 J/token standard model - Offline: core
inference + retrieval usable without internet

Phases (summary) - MVP v0.1 (0--6 m): CLI, FAISS/RedisSearch fallback
RAG, LLM inference, Energy Manager - Beta v0.2 (6--12 m): Warp‑Core
prep, QoS‑Governor, NVML telemetry, dataset loaders - Extension v0.3
(12--18 m): Power‑Budget API, Graph‑Trace export, KG²RAG, 32k context,
TPJ monitoring - 1.0 (18--24 m): 100--300 nodes, Web‑UI, marketplace,
cooperative registration

Takeaway: Planning and tests should reference these gates; marketing
claims are gated by the same KPIs.

# Roadmap Essentials (v0.2 → v0.4)

See also: Open Technical & Mathematical Questions 2025 -
`docs/technical/concepts/Open_Technical_Questions_2025.md`

  -----------------------------------------------------------------------
  Sprint                  Focus                   Key Deliverables
  ----------------------- ----------------------- -----------------------
  1                       Core stabilization      Token stream, Health
                                                  service, central
                                                  settings

  2                       CI & health             GH-Actions, big-worker
                                                  tests

  3                       Energy stub             Wake-on-LAN, Energy API

  4                       Container beta          Dockerfiles, Compose

  5                       Docs & ADR              design documentation,
                                                  queue pattern
  -----------------------------------------------------------------------

# Backlog (Stand \> v0.2.2)

# ## Orchestrator (ORC)

  ------------------------------------------------------------------------------------------------
  ID       Short description                                              Prio      Status
  -------- -------------------------------------------------------------- --------- --------------
  ORC-02   gRPC-Health-Service                                            P0        ✔

  ORC-03   New RPCs (GenerateStream, Ping, WakeWorker)                    P0        ✔

  ORC-04   Dynamic node management via NodeRegistry (auto-register,       P2        
           heartbeat)                                                               

  ORC-05   Plugin architecture for connectors (see [Plugin                P2        
           Architecture](../technical/concepts/Plugin_Architecture.md))             

  ORC-06   Policy engine for energy-aware scheduling and expert routing   P2        
           «ab6903†L130-L145»                                                       

  ORC-07   Heuristic worker picker calling the Energy Manager before      P2        
           dispatch                                                                 

  ORC-08   Motivational prefix for each expert before dispatch (store pep P3        
           IDs in Redis)                                                            

  ORC-09   Fantasy-world prefix and motivational prompt orchestration     P3        
  ------------------------------------------------------------------------------------------------

# ## Worker (WRK)

  -------------------------------------------------------------------------
  ID       Short description                       Prio      Status
  -------- --------------------------------------- --------- --------------
  WRK-03   Real-time token stream in Phi-3         P0        ✔

  WRK-04   Connect big worker (Mistral stub)       P0        ✔

  WRK-07   Enable multi-CPU threading on Pi 5      P1        

  WRK-10   Autostart via systemd --user            P2        

  WRK-12   Provide AVX2/AVX512 build variants to   P2        
           avoid illegal instruction errors                  

  WRK-13   Dedicated GPU worker for                P2        
           vLLM/TensorRT-LLM                                 

  WRK-14   MoE gating logic and lazy expert        P2        
           loading «d534d6†L11-L18»                          

  WRK-15   WebRTC voice gateway with ephemeral     P2        
           tokens                                            
  -------------------------------------------------------------------------

The ultra low power `cmd/worker_micro` worker is still experimental. See
the [Future Features
note](../technic../technical/concepts/FutureFeatures.md#ultra-low-power-worker-raspberry-pi-4)
for details.

# ## Retrieval (CTX)

  -------------------------------------------------------------------------------
  ID             Short description    Prio           Status
  -------------- -------------------- -------------- ----------------------------
  CTX-07         Embedding-Cache in   P1             
                 RedisSearch                         

  CTX-09         Table-aware chunking P1             
                 heuristic                           

  CTX-11         Benchmark suite:     P2             
                 Recall@k & latency                  

  CTX-14         LangChain agent for  P3             
                 shell tools                         

  CTX-16         Cross-encoder        P1             
                 reranking for top-k                 
                 results                             
                 «3e38ba†L17-L26»                    

  CTX-17         Evaluate             P2             
                 self-reflective                     
                 retrieval loop                      
                 *(Thought Evolve                    
                 prototype)*                         

  CTX-18         gRPC backchannel:    P2             🚧 In progress
                 workers fetch                       
                 context on demand                   
                 and rerank snippets                 
                 with a cross-encoder                
                 (see **CTX-16**).                   
                 «e19b7d†L118-L125»                  

  CTX-19         Evaluate MP4 vector  P2             
                 store (Memvid)                      

  CTX-20         Reindex Memvid when  P2             
                 the battery is full                 

  CTX-21         Incremental update   P3             
                 of the Memvid index                 

  CTX-22         Parallelize          P3             
                 HybridRetriever                     

  CTX-23         Better hint when     P2             **Done**
                 Memvid is missing                   

  CTX-19b        Evaluate Memvid      P2             
                 performance on                      
                 Raspberry Pi 4                      

  CTX-24         Pure Go encoder      WIP            
                 using ffmpeg                        
                 bindings                            

  CTX-25         Integrate HNSW index Done           
                 for Go Memvid store                 

  CTX-26         Evaluate memvid-rs   Idea           
                 as a                                
                 high-performance                    
                 backend                             

  CTX-27         Prototype FFI        Idea           
                 wrapper around                      
                 memvid-rs binary                    

  CTX-28         Remove legacy Python Idea           
                 Memvid tests and                    
                 references                          

  CTX-29         Hook Go Memvid stub  Idea           
                 into context_builder                

  CTX-30         Investigate KTX2 as  Idea           
                 GPU-friendly                        
                 container                           

  CTX-31         Prototype active     Idea           
                 learning with ModAL                 

  CTX-32         Benchmark KTX2       Idea           
                 indexing on                         
                 Raspberry Pi 5 GPU                  

  CTX-33         Document CPU         Idea           
                 fallback using                      
                 Raspberry Pi 4                      
                 cluster                             

  CTX-34         DRAGIN-style         P2             
                 retrieval loop with                 
                 single retry                        
                 «29c6e6†L24-L32»                    

  CTX-35         Integrate faiss or   WIP            
                 hnswlib for                         
                 high-performance                    
                 vector search                       
  -------------------------------------------------------------------------------

# ### Memvid action plan

1.  **CTX-26** -- Evaluate `memvid-rs` to decide whether the Rust binary
    should replace the Go stub.
2.  **CTX-24** -- Pure Go encoder using ffmpeg bindings *(work in
    progress).*
3.  **CTX-25** -- Optional HNSW index behind the `memvid_hnsw` build tag
    *(implemented 2025‑07‑07).*
4.  **CTX-29** -- Integrate the Go stub with `context_builder` for
    automatic index creation.
5.  **CTX-30** -- Investigate the KTX2 texture format as a GPU-friendly
    container.
6.  **CTX-23** -- Clear warning logged when the Memvid backend is
    unavailable (implemented 2025‑07‑04).
7.  **CTX-20** -- Trigger a full reindex only when the battery is full.
8.  **CTX-21** -- Enable incremental updates of the MP4 index.
9.  **CTX-19b** -- Benchmark performance on Raspberry Pi 4.
10. **CTX-27** -- Explore an FFI wrapper around `memvid-rs` if the
    binary becomes a bottleneck.
11. **CTX-28** -- Remove any remaining Python test artifacts once the Go
    version stabilises.
12. **CTX-35** -- Integrate faiss or hnswlib to speed up the similarity
    search (CGO wrapper started).
13. **CTX-31** -- Prototype active learning with ModAL.
14. **CTX-32** -- Benchmark KTX2 indexing on the Raspberry Pi 5 GPU.
15. **CTX-33** -- Document CPU fallback using a Raspberry Pi 4 cluster.

More details about experimental ideas such as the [gRPC
backchannel](../technic../technical/concepts/FutureFeatures.md#grpc-backchannel),
[LangGraph
orchestration](../technical/concepts/FutureFeatures.md#langgraph-for-multi-agent-orchestration),
and a [predictive energy
manager](../technical/concepts/FutureFeatures.md#predictive-energy-manager)
can be found in the Future Features document.

# ## Energy Manager (ENG)

  -----------------------------------------------------------------------
  ID                      Short description       Prio
  ----------------------- ----------------------- -----------------------
  ENG-02                  Integrate PV forecast   P1
                          API                     

  ENG-04                  Battery degradation     P2
                          learning                

  ENG-06                  Export Grafana          P2
                          dashboard               

  ENG-08                  Dynamic tariff          P2
                          integration             

  ENG-10                  Expose energy metrics   P2
                          via gRPC or Redis       

  ENG-11                  Predictive scheduling   P2
                          to wake GPU workers     
                          «ab6903†L130-L145»      

  ENG-12                  Prometheus exporter     P2
                          proxy on the Energy     
                          Manager                 
  -----------------------------------------------------------------------

# ## CLI & Tools

  ----------------------------------------------------------------------------------
  ID                      Short description                  Prio
  ----------------------- ---------------------------------- -----------------------
  CLI-09                  `Fluxibri run` with live stream    P2

  CLI-11                  Naming workshop stub               P3
                          (`Fluxibri workshop [--stream]`)   

  CLI-14                  Alpha workshop (`alpha-workshop`)  P3

  CLI-15                  Alpha name planner                 P3
                          (`alpha-name-planner`)             

  CLI-16                  Document Git LFS partial clone and P2
                          cleanup                            

  CLI-17                  Document OpenAI-compatible API     P2
                          server                             

  CLI-18                  Run `go vet` and `staticcheck` in  P2
                          `build_everything.sh` when         
                          `RUN_TESTS=1`; fail CI on issues   

  CLI-19                  Roo Code VS Code integration       P3
                          guide, ASCII diagram and connector 
                          stub                               
  ----------------------------------------------------------------------------------

# ## Vibe Coding (VC)

  -----------------------------------------------------------------------
  ID                      Short description       Prio
  ----------------------- ----------------------- -----------------------
  VC-01                   Evaluate a dedicated    P2
                          Roo Code plugin for     
                          vibe coding sessions.   
                          The plugin should start 
                          local workers, run      
                          tests and highlight     
                          progress.               

  -----------------------------------------------------------------------

# ## Container & Monitoring

  ID       Short description                                  Prio   Status
  -------- -------------------------------------------------- ------ --------
  CNT-10   Dockerfile + Compose for worker                    P3     ✔
  MON-11   Prometheus-Exporter                                P3     ✔
  MON-12   Central health dashboard aggregating gRPC status   P2     

# ## Deployment & K3s

  ID       Short description                                  Prio
  -------- -------------------------------------------------- ------
  DEP-01   Evaluate k3s as lightweight orchestrator           P2
  DEP-02   Provide manifests for orchestrator and workers     P2
  DEP-03   Guide for installing k3s and deploying Fluxibri    P2
  DEP-04   Investigate KubeEdge for federated edge clusters   P2

# ## CI & Testing

  -------------------------------------------------------------------------------------------------------
  ID                Short description                                 Prio              Status
  ----------------- ------------------------------------------------- ----------------- -----------------
  CI-07             GitHub CI Badge & 85 % Coverage Badge             P1                ✔

  TST-06            bg_process Fixture CI-Runtime \< 60 s             P1                ✔

  QA-08             Chaos-Monkey-Cron (kill -9 Worker); see           P1                
                    [tests/README.md](../technical/tests/README.md)                     

  QA-10             RediSearch-Failover-Tests                         P2                ✔

  QA-13             Energy-Regression-Alert via Prometheus Rule       P2                

  QA-15             Windows-Runner-Smoke (optional)                   P3                
  -------------------------------------------------------------------------------------------------------

# ## Build & Release (B-series)

*A sturdy perch keeps our hummingbird steady before each flight.*

  -----------------------------------------------------------------------
  ID                Task              Prio              Effort
  ----------------- ----------------- ----------------- -----------------
  B-1               Builder config    High              3d
                    with fixed                          
                    `HOME`, remote                      
                    cache and matrix                    
                    CI                                  

  B-2               Switch to         High              2d
                    official Redis                      
                    image with                          
                    configurable                        
                    module paths                        

  B-3               VectorStore       High              5d
                    interface with                      
                    adapters for                        
                    pgvector, Qdrant                    
                    and Milvus                          

  B-4               OTEL tracing and  Medium            4d
                    metrics for all                     
                    services                            

  B-5               CUDA worker image Medium            6d
                    and K8s device                      
                    plugin docs                         

  B-6               `make doctor`     Medium            2d
                    command,                            
                    bootstrap script                    
                    and wiki guides                     

  B-7               SBOM generation   Medium            3d
                    and cosign                          
                    signatures in CI                    

  B-8               Testcontainers    Low               4d
                    based integration                   
                    tests                               

  B-9               Helm chart and    Low               4d
                    quick-start video                   
  -----------------------------------------------------------------------

*Takeaway: These build and release improvements align Fluxibri with
proven open-source practices.*

**B-series details**

-   **B-1** sets `env.HOME` inside BuildKit via `config.toml` and
    uploads the shared cache to `ghcr.io/fluxibri/buildcache` for arm64
    and amd64.
-   **B-2** imports Redis Stack modules from the official image so paths
    stay valid on distroless bases.
-   **B-3** creates a `VectorStore` interface under `context_builder`
    and implements adapters for pgvector, Qdrant and Milvus.
-   **B-4** instruments all services with OpenTelemetry and exports
    traces to Tempo while metrics flow to Prometheus.
-   **B-5** ships a CUDA-enabled worker image and documents the
    Kubernetes device plugin setup.
-   **B-6** adds a `make doctor` sanity check and a bootstrap script for
    new developers.
-   **B-7** attaches SBOM data and signs container images with `cosign`
    during CI.
-   **B-8** introduces Testcontainers-based integration tests for a
    realistic stack.
-   **B-9** provides a Helm chart and short demo video. \### Security &
    Hardening (SEC)

  ID       Short description                         Prio
  -------- ----------------------------------------- ------
  SEC-01   TLS support for Buildx TCP connections    P3
  SEC-02   Firewall rules script for worker nodes    P3
  SEC-03   Secrets vault integration                 P3
  SEC-04   TLS and optional mTLS for gRPC services   P1

# ## Business & Licensing

  ID       Short description                                    Prio
  -------- ---------------------------------------------------- ------
  BIZ-01   Evaluate token-based compute marketplace prototype   P2
  BIZ-02   Define dual-license or pro-module scheme             P2
  BIZ-03   Collect early adopter testimonials for the website   P2

# # Modular Code Tree (Essentials)

    fluxibri/
    ├ orchestrator/  # gRPC-API, CLI, Settings
    ├ llm_service/   # Worker-Module
    ├ context_builder/  # Go retriever (RediSearch/Memvid)
    ├ infra/         # Compose & Deployment
    deploy/compose/  # example Compose setup

# # Best-Practice Foundation

Version pinning with a monthly upgrade slot; Go modules are updated via
`go get -u ./...` and `go mod tidy`. Docker multi-arch Buildx + QEMU
(arm64 / amd64). Systemd restart + Prometheus hooks for all services.

# # Go Module Updates

Automated tools like Dependabot or Renovate can open pull requests for
outdated dependencies each month. Merge once CI passes or update locally
with:

``` bash
go get -u ./...
go mod tidy
```

Review breaking changes before bumping major versions.

Full history is preserved in
[docs/archive/roadmap_archive.md](archive/roadmap_archive.md).

# # Implementation hints

``` go
// chooseWorker demonstrates ORC-07 heuristics
func chooseWorker(prompt string) string {
    mode := energy.CurrentMode()
    if mode == "performance" && len(prompt) > 300 {
        return "big"
    }
    return "small"
}
```

``` go
// needsExpert is a minimal gate used by WRK-14
func needsExpert(token Token) bool {
    return strings.HasPrefix(token.Text, "<expert:")
}
```
