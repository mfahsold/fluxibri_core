---
title: "Fluxibri LocalAI + Ollama Implementation Iteration 1"
summary: Task log for iterating on the LocalAI/Ollama orchestration plan
updated: 2025-10-21
---

# Iteration 1 Task Plan (Low-Hanging Fruit)

| Task | Description | Rationale |
| --- | --- | --- |
| 1. Backend selector gate | Short-circuit llama.cpp branch in `pkg/llm_service` to return error (hint to use LocalAI/Ollama) | Ensures no new usage of llama.cpp without implementing new logic yet. |
| 2. Compose services | Add Ollama service to default `docker-compose.yml`, reuse LocalAI model volume; add health checks | Enables orchestration plane to target Ollama container immediately. |
| 3. Environment defaults | Introduce `OLLAMA_ENDPOINT`, update `.env`, `.env.example`, quickstart scripts so CLI knows where to reach Ollama | Provide necessary configuration scaffolding with minimal risk. |
| 4. Backend registry | Add Ollama entries to `deploy/config/backends.yaml.example`; mark llama.cpp entries as deprecated | Aligns registry with new backend lineup; motivates subsequent scheduler updates. |
| 5. Documentation stub | Mention Ollama service in LocalAI guide & README (operational awareness) | Transparent developer communication without deep rewrites. |

These steps avoid removal of llama.cpp files (handled in later iterations) while shifting defaults and base services.

## Progress After Iteration 1

- ✅ Backend selector now rejects `llama.cpp` requests with a deprecation error (see `pkg/llm_service/service.go`).
- ✅ Docker Compose provisions both `localai` and `ollama` services by default with health checks and shared volumes.
- ✅ Environment defaults include `OLLAMA_*` variables propagated through runtime generation scripts.
- ✅ Backend registry updated with LocalAI/Ollama entries and llama.cpp removed from active roster.
- ✅ Documentation (README, Quickstart, LocalAI guide, env reference) reflects the new service layout.
