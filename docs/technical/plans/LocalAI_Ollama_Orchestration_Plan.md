# LocalAI + Ollama Orchestration Migration Plan

# # 1. Goals

-   Remove reliance on in-process llama.cpp workers and CGO bindings.
-   Make LocalAI the primary (Tier-1) inference runtime, with Ollama as
    the Tier-2 specialty backend.
-   Update orchestrator routing, configuration, and tooling to manage
    LocalAI and Ollama services exclusively.
-   Ensure energy-aware policies and monitoring align with containerised
    backends.

# # 2. Scope

  -----------------------------------------------------------------------
  Area                    In Scope                Out of Scope
  ----------------------- ----------------------- -----------------------
  Backends                Disable llama.cpp       Maintain PowerInfer,
                          adapter, register       SGLang, others as stubs
                          LocalAI/Ollama          

  Services                LocalAI + Ollama Docker Kubernetes manifests
                          services, compose       (documented separately)
                          defaults                

  Configuration           Env vars, quickstart    Removing legacy env var
                          scripts, CLI flags      references (phase 2
                                                  cleanup)

  Documentation           README, quickstart,     Marketing website
                          PRD, AGENTS, reference  
                          guides                  

  Testing                 Unit + integration      Long-running benchmarks
                          tests for               (scheduled later)
                          LocalAI/Ollama pipeline 
  -----------------------------------------------------------------------

# # 3. Architecture Changes

# ## 3.1 Backend Registry

-   Remove `llama.cpp` entries from `deploy/config/backends.yaml`.
-   Add/expand LocalAI and Ollama entries with energy metrics.

# ## 3.2 Orchestrator Routing

-   `FLUXIBRI_BACKEND` defaults to `localai`; `ollama` available for
    specialised routes.
-   New selection logic:
    - `localai` handles general asks, low-latency tasks.
    - `ollama` for larger models / specialty tasks (GPTQ, enterprise).
-   Add energy policy integration:
    - `GREEN`: full throughput on LocalAI + optional parallel Ollama
        jobs.
    - `BROWN`: postpone Ollama jobs; LocalAI operates in low-power
        mode (limit concurrency).

# ## 3.3 Service Layout

``` mermaid
flowchart LR
    user(User/TUI) --> orchestrator
    orchestrator --> localai[LocalAI Service]
    orchestrator --> ollama[Ollama Service]
    localai --> models_localai[(Model Cache)]
    ollama --> models_ollama[(Ollama Library)]
    orchestrator --> energy[Energy Policy Engine]
    energy --> orchestrator
```

# # 4. Implementation Phases

  -----------------------------------------------------------------------
  Phase                   Tasks                   Owners
  ----------------------- ----------------------- -----------------------
  Phase 0 -- Prep         Lock current llama.cpp  Core
                          state, notify           
                          stakeholders, gather    
                          integration test        
                          requirements            

  Phase 1 -- Code         Remove llama.cpp        Core
                          adapter references; add 
                          Ollama adapter +        
                          metrics; update backend 
                          selection               

  Phase 2 -- Services     Update compose files to DevOps
                          include LocalAI &       
                          Ollama services by      
                          default                 

  Phase 3 -- Config       Adjust env files,       Core
                          quickstart scripts, CLI 
                          defaults                

  Phase 4 -- Tests        Create integration      Core
                          tests for LocalAI &     
                          Ollama; remove          
                          llama.cpp-specific      
                          tests                   

  Phase 5 -- Docs         Update README,          Documentation
                          Quickstart, AGENTS, PRD 
  -----------------------------------------------------------------------

# # 5. Risk Mitigation

  -----------------------------------------------------------------------
  Risk                    Impact                  Mitigation
  ----------------------- ----------------------- -----------------------
  LocalAI/Ollama downtime Loss of inference       Provide CLI fallback to
                                                  remote API
                                                  (pre-planned); add
                                                  readiness checks

  Performance regression  Increased latency       Document tuning (thread
                                                  counts, quant models);
                                                  monitor metrics

  Contributor confusion   Wrong assumptions       Update AGENTS.md,
                                                  README, LocalAI/Ollama
                                                  guides

  Missing features        Some llama.cpp-specific Document gaps; plan
                          features absent         follow-up bridging work
  -----------------------------------------------------------------------

# # 6. Success Criteria

-   CI passing without llama.cpp references.
-   `./fluxibri up --non-interactive --quick` brings up LocalAI + Ollama
    by default.
-   `FLUXIBRI_BACKEND=localai` default; `--backend` flag supports
    `ollama`.
-   README/Quickstart/PRD consistent with new architecture.
-   Tests: `go test ./...` and integration suite verifying both
    services.

# # 7. Next Steps

1.  Remove llama.cpp-specific code paths (Phase 1).
2.  Introduce Ollama Docker service in main compose file (Phase 2).
3.  Update configuration defaults & CLI to reflect new backends (Phase
    3).
4.  Write integration tests using LocalAI + Ollama containers (Phase 4).
5.  Update documentation and changelog (Phase 5).
