---
title: "Fluxibri LocalAI Ollama Implementation Steps (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# Iteration 1 Task Plan (Low-Hanging Fruit)

  ----------------------------------------------------------------------------------------
  Task                    Description                              Rationale
  ----------------------- ---------------------------------------- -----------------------
  1\. Backend selector    Short-circuit llama.cpp branch in        Ensures no new usage of
  gate                    `pkg/llm_service` to return error (hint  llama.cpp without
                          to use ollama/Ollama)                   implementing new logic
                                                                   yet.

  2\. Compose services    Add Ollama service to default            Enables orchestration
                          `docker-compose.yml`, reuse ollama      plane to target Ollama
                          model volume; add health checks          container immediately.

  3\. Environment         Introduce `OLLAMA_ENDPOINT`, update      Provide necessary
  defaults                `.env`, `.env.example`, quickstart       configuration
                          scripts so CLI knows where to reach      scaffolding with
                          Ollama                                   minimal risk.

  4\. Backend registry    Add Ollama entries to                    Aligns registry with
                          `deploy/config/backends.yaml.example`;   new backend lineup;
                          mark llama.cpp entries as deprecated     motivates subsequent
                                                                   scheduler updates.

  5\. Documentation stub  Mention Ollama service in ollama guide  Transparent developer
                          & README (operational awareness)         communication without
                                                                   deep rewrites.
  ----------------------------------------------------------------------------------------

These steps avoid removal of llama.cpp files (handled in later
iterations) while shifting defaults and base services.

# # Progress After Iteration 1

-   ✅ Backend selector now rejects `llama.cpp` requests with a
    deprecation error (see `pkg/llm_service/service.go`).
-   ✅ Docker Compose provisions both `ollama` and `ollama` services by
    default with health checks and shared volumes.
-   ✅ Environment defaults include `OLLAMA_*` variables propagated
    through runtime generation scripts.
-   ✅ Backend registry updated with ollama/Ollama entries and
    llama.cpp removed from active roster.
-   ✅ Documentation (README, Quickstart, ollama guide, env reference)
    reflects the new service layout.
