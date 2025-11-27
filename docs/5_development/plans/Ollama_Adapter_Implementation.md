# Ollama Backend Adapter Implementation Plan

# # Goals

1.  Provide a first-class Ollama adapter in `pkg/llm_service` with
    streaming generation, embeddings, and token metrics.
2.  Adhere to Fluxibri's preference for gRPC transport when feasible;
    leverage HTTP streaming for Ollama's current API while planning for
    potential gRPC bridge.
3.  Integrate adapter with existing energy-aware scheduler and
    configuration system.
4.  Update architecture documentation and diagrams to reflect the new
    backend.

# # Functional Requirements

-   **Streaming Generation:** Consume Ollama `/api/generate` SSE stream
    (or WebSocket) and relay tokens via callback.
-   **Embeddings:** Call `/api/embeddings` and return vector slice.
-   **Error Handling:** Surface detailed errors and retry hints; respect
    request timeouts.
-   **Metrics:** Measure prompt/response tokens, latency, tokens/sec,
    and register with Prometheus metrics package.
-   **Configuration:** Use `OLLAMA_ENDPOINT`, optional API key headers,
    model override per request.

# # Constraints & Considerations

-   Ollama currently exposes HTTP endpoints; no native gRPC.
-   Adapter must not require CGO; pure Go HTTP client preferred.
-   Support for tool-calling responses (JSON) in future iteration;
    current scope focuses on text streaming.
-   Ensure concurrency safety and context cancellation compliance.

# # Implementation Steps (Iteration 1)

  ---------------------------------------------------------------------------
  Step                    Description                 Output
  ----------------------- --------------------------- -----------------------
  1                       Add configuration bindings  Config updates, env
                          (`OLLAMA_ENDPOINT`,         defaults
                          `OLLAMA_API_KEY`, etc.) and 
                          helper accessor             

  2                       Create `ollamaService`      New adapter code
                          implementing `Service`      
                          interface with              
                          streaming/embedding support 

  3                       Integrate into              Backend selection logic
                          `NewFromEnv`,               
                          `FLUXIBRI_BACKEND=ollama`   
                          path                        

  4                       Add unit tests              `pkg/llm_service` tests
                          (table-driven) with mocked  
                          HTTP responses              

  5                       Instrument metrics          Telemetry integration
                          (tokens/sec, latency) via   
                          `metrics` package           
  ---------------------------------------------------------------------------

# # Iteration 2 (Future)

-   Tool-calling support (`/api/chat`).
-   Model preloading (using `OLLAMA_MODELS`) during quickstart.
-   gRPC bridge exploration (if upstream adds gRPC support or we proxy
    via Envoy).

# # Documentation Tasks

-   Update
    `docs/4_explanation/architecture/Fluxibri_ollama_Ollama_Architecture.md`
    to mention adapter details.
-   Refresh `ollama_Backend_Integration_Guide.md` with Ollama-specific
    content.
-   Update changelog with adapter rollout.

# # Testing Strategy

-   Unit tests using HTTP test server (simulate SSE stream).
-   Optional integration test leveraging docker-compose profile
    `ollama`.
-   Ensure `go test ./pkg/llm_service` passes without network dependency
    by mocking responses.

# # Risks & Mitigations

-   **Streaming Parser Bugs:** Use robust SSE decoder (bufio + JSON
    parsing) and add regression tests.
-   **Slow responses:** Respect context timeout; add config knob for
    request timeout.
-   **API changes:** Document Ollama version dependency (v0.12.6).
