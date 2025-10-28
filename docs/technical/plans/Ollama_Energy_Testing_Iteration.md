# Research Highlights

# # Energy-Aware Scheduling Best Practices

-   **Adaptive backend selection:** Papers on green computing (e.g.,
    HotCarbon 2024) and CNCF energy reports recommend classifying
    workloads by SLA and energy footprint. Apply a tiered policy
    (GREEN/BALANCED/BROWN) where heavy tasks run during renewable
    surplus and defer or downgrade otherwise.
-   **Metrics-driven routing:** Collect realtime telemetry (tokens/sec,
    avg latency, GPU utilization) to feed scheduling decisions. Use
    Prometheus alerts to switch modes preemptively.
-   **Tool awareness:** LocalAI (v3.6.0) exposes function-calling/tool
    metadata via model YAML; Ollama v0.12.6 adds search for tool-capable
    models. Scheduler should inspect request metadata (requires tools?)
    and route to Ollama when tool or model-specific features are needed.
-   **Graceful degradation:** Maintain fallback queue for deferred
    Ollama jobs; allow LocalAI to run reduced-precision models under
    energy constraints.

# # Integration Testing Best Practices

-   **Containerized tests:** Use docker-compose with temporary profiles
    (LocalAI + Ollama) for integration runs. Leverage Go `exec.Command`
    or Testcontainers to orchestrate lifecycle.
-   **Health checks & readiness:** Wait for `/readyz` (LocalAI) and
    `/api/tags` (Ollama) before testing to avoid flaky runs.
-   **Streaming verification:** Use SSE parser to assert incremental
    token delivery; test embedding endpoints independently.
-   **Isolation & cleanup:** Run tests behind environment guard
    (`RUN_INTEGRATION_TESTS=1`) and tear down containers after test
    suite finishes.
-   **Model provisioning:** Pre-pull lightweight models (phi-2,
    llama3:8b) to reduce startup time.

# Iteration Plan

# # Workstream A -- Scheduler Enhancements

1.  **Capability Metadata**
    - Extend backend registry entries with `tool_support`,
        `energy_cost`, and `model_size` metadata.
    - Map LocalAI models using YAML descriptors; mark Ollama models
        with tool-calling support.
2.  **Policy Engine Update**
    - Update energy policy module to consider tool requirements and
        energy mode.
    - Define routing matrix: e.g., `tool_required` → Ollama if
        GREEN/BALANCED; degrade to LocalAI or queue when BROWN.
3.  **Telemetry Integration**
    - Emit new Prometheus metrics (`scheduler_backend_selection`,
        `scheduler_energy_deferrals`).
    - Document Grafana panels for monitoring decisions.
4.  **Config Hooks**
    - Introduce env vars (`SCHED_TOOL_ROUTING`,
        `SCHED_ENERGY_THRESHOLD_*`) with sensible defaults.

# # Workstream B -- Integration Tests

1.  **Compose Profile**
    - Create `tests/docker-compose.integration.yml` referencing
        existing services with lightweight models.
2.  **Test Harness**
    - Add Go integration tests under
        `tests/integration/ollama_localai_test.go` guarded by
        `RUN_INTEGRATION_TESTS`.
    - Ensure tests cover: streaming generation (both backends),
        embeddings, tool-calling handshake (mock payload).
3.  **CI Hook**
    - Document optional CI job that runs nightly with integration
        flag.
4.  **Cleanup & Docs**
    - Add README section describing how to run integration tests
        locally.

# # Deliverables

-   Scheduler updates with energy + tool-aware routing.
-   Integration test suite capable of validating LocalAI/Ollama
    end-to-end.
-   Documentation updates (architecture diagrams, PRD) reflecting new
    capabilities.

# Next Steps

1.  Align stakeholders on plan (this document).
2.  Implement Workstream A tasks sequentially (starting with metadata
    additions).
3.  Build integration test harness after scheduler groundwork is merged.
4.  Update PRD and architecture docs upon completion.
