# Senior Task: Phase 3.1 - Research & Planning

**Phase**: 3 (Orchestrator llm-d Wiring) **Subtask**: 3.1 (Research &
Planning) **Estimated Time**: 2-3 hours **Difficulty**: HIGH
(Architectural decisions, cross-cutting concerns) **Prerequisites**:
Completed research on Helm tpl, SSE streaming, Gateway API

# # Context

Before implementing the orchestrator → llm-d HTTP client wiring (Tasks
7-11 from PHASE3_ORCHESTRATOR_LLMD_WIRING.md), we need to:

1.  **Complete remaining research** (Helm conditionals, kind setup
    patterns)
2.  **Design the implementation plan** (API contracts, error handling,
    testing strategy)
3.  **Identify technical risks** (race conditions, streaming failures,
    timeout tuning)

**Current Status** (from conversation-summary): - ✅ Research Task 1:
llm-d Gateway API (50+ excerpts) - ✅ Research Task 2: SSE Streaming &
HTTP Client (go-openai pattern) - ✅ Research Task 3: Helm tpl function
(dynamic env vars) - ✅ Research Task 4: kind + Gateway API setup
(extraPortMappings)

**Next**: Plan implementation with architectural decisions documented.

# # Objectives

# ## 1. Complete Final Research (30 min)

**Research Topics Still Needed**: - \[x\] Helm tpl function usage
patterns ✅ - \[x\] kind cluster + Gateway API installation ✅ - \[ \]
**Helm flow control deep dive** (if/range/with in orchestrator.yaml) -
\[ \] **vLLM OpenAI compatibility quirks** (streaming format
differences)

**Deliverables**: - Research notes in PHASE3_RESEARCH_NOTES.md
(consolidate conversation findings) - Code snippets extracted from
go-openai for pkg/llmd/stream.go

# ## 2. Design API Contracts (45 min)

**Define interfaces for `pkg/llmd/`**:

**Types to design** (`pkg/llmd/types.go`):

``` go
// CompletionRequest matches llm-d /v1/completions API
type CompletionRequest struct {
    Model       string   `json:"model"`        // "micro", "small", "big"
    Prompt      string   `json:"prompt"`
    MaxTokens   int      `json:"max_tokens"`
    Temperature float64  `json:"temperature"`
    Stream      bool     `json:"stream"`
}

// CompletionResponse for non-streaming requests
type CompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`  // "text_completion"
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
}

// StreamChunk for SSE streaming responses
type StreamChunk struct {
    ID      string         `json:"id"`
    Object  string         `json:"object"`  // "text_completion"
    Created int64          `json:"created"`
    Model   string         `json:"model"`
    Choices []ChoiceDelta  `json:"choices"`
}

// ChoiceDelta for streaming incremental updates
type ChoiceDelta struct {
    Text         string  `json:"text"`
    Index        int     `json:"index"`
    FinishReason *string `json:"finish_reason,omitempty"`
}
```

**Client interface** (`pkg/llmd/client.go`):

``` go
type Client interface {
    // Completions sends non-streaming request
    Completions(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error)

    // CompletionsStream sends streaming request, returns SSE reader
    CompletionsStream(ctx context.Context, req *CompletionRequest) (*StreamReader, error)
}

type StreamReader struct {
    reader *bufio.Reader
    resp   *http.Response
    // ... (based on go-openai pattern)
}

func (s *StreamReader) Recv() (*StreamChunk, error) {
    // Parse SSE lines, return chunks until [DONE]
}

func (s *StreamReader) Close() error {
    return s.resp.Body.Close()
}
```

**Tier selection logic** (orchestrator):

``` go
// classifyQueryComplexity heuristic (micro/small/big)
func classifyQueryComplexity(query string) TierType {
    // Simple heuristic for Phase 3.1
    if len(query) < 50 {
        return TierMicro
    }
    if containsCodeKeywords(query) {
        return TierBig  // "write a function", "debug this", etc.
    }
    return TierSmall  // Default for general queries
}
```

**Deliverables**: - API contract document:
`docs/technical/architecture/LLMD_CLIENT_API_CONTRACT.md` - Decision:
Completions API vs ChatCompletions API (llm-d v0.2 uses /v1/completions
only)

# ## 3. Design Orchestrator Integration (1 hour)

**Integration points in `pkg/orchestrator/server.go`**:

**Current architecture**:

``` go
type OrchestratorServer struct {
    retriever    RetrieverClient
    workers      map[string]WorkerClient  // HTTP backends (Ollama)
    // ... existing fields
}

func (o *OrchestratorServer) GenerateStream(req *Request, stream Stream) error {
    // Current: Routes to Ollama workers
    worker := o.selectWorker(req)
    return worker.Generate(req, stream)
}
```

**New architecture** (dual-mode):

``` go
type OrchestratorServer struct {
    retriever    RetrieverClient
    workers      map[string]WorkerClient  // HTTP backends (Ollama)
    llmdClient   *llmd.Client             // NEW: llm-d HTTP client
    // ... existing fields
}

func (o *OrchestratorServer) GenerateStream(req *Request, stream Stream) error {
    // Routing decision: llm-d vs HTTP backend
    if o.llmdClient != nil {
        // NEW PATH: Route to llm-d InferencePools
        tier := classifyQueryComplexity(req.Prompt)
        return o.generateStreamLLMD(req, stream, tier)
    }

    // LEGACY PATH: Route to Ollama workers (Phase 1)
    worker := o.selectWorker(req)
    return worker.Generate(req, stream)
}

func (o *OrchestratorServer) generateStreamLLMD(req *Request, stream Stream, tier TierType) error {
    // Build llm-d request
    llmdReq := &llmd.CompletionRequest{
        Model:       string(tier),  // "micro", "small", "big"
        Prompt:      req.Prompt,
        MaxTokens:   req.MaxTokens,
        Temperature: req.Temperature,
        Stream:      true,
    }

    // Send streaming request
    llmdStream, err := o.llmdClient.CompletionsStream(req.Context, llmdReq)
    if err != nil {
        return fmt.Errorf("llm-d stream request failed: %w", err)
    }
    defer llmdStream.Close()

    // Relay SSE chunks to gRPC stream
    for {
        chunk, err := llmdStream.Recv()
        if errors.Is(err, io.EOF) {
            return nil  // Stream completed successfully
        }
        if err != nil {
            return fmt.Errorf("llm-d stream recv failed: %w", err)
        }

        // Convert llm-d chunk to gRPC token
        token := &Token{
            Text:  chunk.Choices[0].Text,
            Final: chunk.Choices[0].FinishReason != nil,
        }

        if err := stream.Send(token); err != nil {
            return fmt.Errorf("gRPC stream send failed: %w", err)
        }
    }
}
```

**Helm template changes**
(`deploy/helm/fluxibri/templates/orchestrator.yaml`):

**Current problem** (lines 340-343 in values.yaml):

``` yaml
# WRONG: Template strings in values.yaml (not evaluated)
llmd:
  endpoint: "{{ .Values.llmd.gateway.service }}.{{ .Values.llmd.gateway.namespace }}.svc.cluster.local"
```

**Solution**: Move to orchestrator.yaml with tpl function:

``` yaml
# deploy/helm/fluxibri/templates/orchestrator.yaml
env:
  {{- if .Values.llmd.enabled }}
  - name: LLMD_ENDPOINT
    value: {{ tpl "{{ .Values.llmd.gateway.service }}.{{ .Values.llmd.gateway.namespace }}.svc.cluster.local" . | quote }}
  - name: LLMD_TIMEOUT
    value: {{ .Values.llmd.timeout | quote }}
  {{- end }}
```

**Deliverables**: - Integration design doc:
`docs/technical/architecture/ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md` -
Decision matrix: When to use llm-d vs Ollama (feature flags, deployment
context)

# ## 4. Identify Technical Risks (30 min)

**Risk Assessment**:

  --------------------------------------------------------------------------
  Risk                Impact                Mitigation
  ------------------- --------------------- --------------------------------
  **SSE parsing       HIGH                  Empty line limit (300), context
  hangs** (infinite                         timeout (30s)
  loop on malformed                         
  stream)                                   

  **Race condition**  HIGH                  Use existing progress_tracker.go
  (token reading vs                         pattern
  dispatch loop)                            

  **Timeout           HIGH                  Sliding window timeout
  mismatch** (llm-d                         (event-based reset)
  69s TTFT vs 15s                           
  orchestrator                              
  timeout)                                  

  **TLS certificate   MEDIUM                Use insecure for dev, proper
  mismatch** (kind                          certs for prod
  ingress vs Gateway                        
  API)                                      

  **Model name        MEDIUM                Document tier → model mapping in
  ambiguity**                               Helm values
  ("micro" vs                               
  "TinyLlama-1.1B")                         

  **vLLM streaming    LOW                   Test with llm-d /v1/completions
  format                                    endpoint
  differences**                             
  --------------------------------------------------------------------------

**Mitigation strategies**: 1. **Streaming timeouts**: Reuse
`pkg/orchestrator/progress_tracker.go` event-based timeout system 2.
**Error propagation**: Wrap all llm-d errors with context
(`fmt.Errorf("llm-d: %w", err)`) 3. **Graceful degradation**: Fall back
to Ollama if llm-d unavailable (health check) 4. **Testing strategy**:
Unit tests (httptest mock), integration tests (kind cluster)

**Deliverables**: - Risk register: Add to
PHASE3_ORCHESTRATOR_LLMD_WIRING.md (Risk Assessment section) - Testing
plan: `docs/testing/LLMD_INTEGRATION_TEST_PLAN.md`

# ## 5. Create Implementation Roadmap (15 min)

**Task breakdown** (revised from Phase 3 spec):

**Task 5: Orchestrator Helm Template Fix** (1-2h) - Move llmd env vars
from values.yaml to orchestrator.yaml - Use tpl function for dynamic
endpoint generation - Add conditional blocks:
`{{- if .Values.llmd.enabled }}` - Test with:
`helm template --dry-run --set llmd.enabled=true`

**Task 6: Create pkg/llmd/ HTTP Client** (2-3h) - Implement types.go
(CompletionRequest, StreamChunk) - Implement client.go (Client
interface, HTTP request setup) - Implement stream.go (StreamReader with
bufio.Reader pattern from go-openai) - Unit tests with httptest.Server
(mock SSE responses)

**Task 7: Orchestrator Integration** (2-3h) - Add llmdClient field to
OrchestratorServer - Implement classifyQueryComplexity() heuristic -
Wire generateStreamLLMD() into GenerateStream() - Integration tests
(mock llm-d endpoint)

**Task 8: kind Cluster Deployment** (1h) - Create kind cluster with
extraPortMappings - Install Gateway API CRDs v1.4.0 - Install llm-d
operator (3-chart Helmfile) - Deploy Fluxibri with llmd.enabled=true -
Verify InferencePools created

**Task 9: E2E Validation** (1h) - Port-forward API server - Test tier
routing (micro/small/big queries) - Verify streaming works (SSE chunks
relayed) - Measure latency (P95 target: \<15s for simple, \<69s for
complex) - Document results in CHANGELOG.md

**Deliverables**: - Updated todo list with task dependencies - Time
estimates validated against research findings

# # Step-by-Step Execution

# ## Step 1: Consolidate Research Notes (30 min)

Create `docs/technical/research/PHASE3_RESEARCH_NOTES.md`:

**Content structure**:

``` markdown
# Phase 3 Research Notes

# # 1. llm-d Gateway API Patterns
- [50+ excerpts from llm-d/llm-d repository]
- API endpoints, HTTPRoute configuration, InferencePool CRDs

# # 2. SSE Streaming Implementation
- [go-openai stream_reader.go excerpts]
- bufio.Reader.ReadBytes('\n') pattern
- Error handling, [DONE] marker detection

# # 3. Helm Template Functions
- [Helm docs excerpts]
- tpl function usage, conditional logic
- Named templates, include vs template

# # 4. kind Cluster Setup
- [kind docs + Gateway API docs excerpts]
- extraPortMappings pattern
- Gateway API CRD installation commands
```

**Extract code snippets** from conversation-summary for easy reference
during implementation.

# ## Step 2: Design API Contracts (45 min)

Create `docs/technical/architecture/LLMD_CLIENT_API_CONTRACT.md`:

**Sections**: 1. **API Versioning**: llm-d v0.2 uses /v1/completions
(not ChatCompletions) 2. **Request/Response Types**: Go structs with
JSON tags 3. **Error Handling**: Standard error wrapping pattern 4.
**Streaming Protocol**: SSE format, \[DONE\] marker 5. **Timeout
Strategy**: Context-based cancellation 6. **Testing Contracts**: Mock
responses for unit tests

**Decision points**: - Use /v1/completions (current) or wait for
/v1/chat/completions (v0.3)? - **Decision**: Use /v1/completions
(available now, tested) - Tier selection: Client-side (orchestrator) or
server-side (llm-d)? - **Decision**: Client-side (simpler, more control)

# ## Step 3: Design Orchestrator Integration (1 hour)

Create
`docs/technical/architecture/ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md`:

**Sections**: 1. **Current Architecture**: Diagram of Orchestrator →
Ollama workers 2. **New Architecture**: Diagram with dual routing
(llm-d + Ollama) 3. **Integration Points**: Code locations, function
signatures 4. **Routing Logic**: Decision tree for llm-d vs Ollama 5.
**Error Handling**: Graceful degradation strategy 6. **Configuration**:
Helm values, environment variables

**Include code examples** from Step 2 above (generateStreamLLMD
implementation).

# ## Step 4: Risk Assessment (30 min)

Update `docs/technical/tasks/PHASE3_ORCHESTRATOR_LLMD_WIRING.md`:

Add **Risk Assessment** section with mitigation table from above.

Create `docs/testing/LLMD_INTEGRATION_TEST_PLAN.md`:

**Test categories**: 1. **Unit Tests** (pkg/llmd/) - SSE parsing (valid
stream, \[DONE\] marker, malformed JSON) - Timeout handling (context
cancellation) - Error propagation (HTTP errors, network failures)

2.  **Integration Tests** (orchestrator + mock llm-d)
    - Tier routing (micro/small/big classification)
    - Streaming relay (SSE → gRPC tokens)
    - Fallback to Ollama (llm-d unavailable)
3.  **E2E Tests** (kind cluster)
    - Simple query → micro tier → TinyLlama response
    - Complex query → big tier → Mistral response
    - Latency validation (P95 \< 15s for simple)

# ## Step 5: Create Implementation Roadmap (15 min)

Update todo list with refined task breakdown and time estimates.

# # Success Criteria

✅ Research notes consolidated in
docs/technical/research/PHASE3_RESEARCH_NOTES.md ✅ API contract
documented in docs/technical/architecture/LLMD_CLIENT_API_CONTRACT.md ✅
Integration design documented with code examples ✅ Risk assessment
table added to Phase 3 spec ✅ Test plan created in
docs/testing/LLMD_INTEGRATION_TEST_PLAN.md ✅ Todo list updated with
refined task breakdown

# # Deliverables

1.  **docs/technical/research/PHASE3_RESEARCH_NOTES.md** (30 min)
2.  **docs/technical/architecture/LLMD_CLIENT_API_CONTRACT.md** (45 min)
3.  **docs/technical/architecture/ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md**
    (1 hour)
4.  **docs/testing/LLMD_INTEGRATION_TEST_PLAN.md** (30 min)
5.  **Updated PHASE3_ORCHESTRATOR_LLMD_WIRING.md** (Risk Assessment
    section)
6.  **Updated todo list** (refined task breakdown)

**Total**: 2.5-3 hours

# # Next Steps

After completing this planning phase: - **Task 5**: Orchestrator Helm
Template Fix (1-2h) - **Task 6**: Create pkg/llmd/ HTTP Client (2-3h)

# # Questions to Answer

**Before implementation**: 1. Should we support both /v1/completions and
/v1/chat/completions APIs? - **Recommendation**: /v1/completions only
(simpler, available now) 2. How to handle model name mapping (tier →
model)? - **Recommendation**: Document in Helm values.yaml comments 3.
What's the fallback strategy if llm-d is down? - **Recommendation**:
Graceful degradation to Ollama workers 4. Should we add metrics for tier
routing decisions? - **Recommendation**: Yes, add Prometheus counters in
Phase 3.2

# # References

-   **Parent Task**:
    [PHASE3_ORCHESTRATOR_LLMD_WIRING.md](PHASE3_ORCHESTRATOR_LLMD_WIRING.md)
-   **Research Context**: See conversation-summary (Research Tasks 1-4)
-   **go-openai Pattern**:
    https://github.com/sashabaranov/go-openai/blob/main/stream_reader.go
-   **llm-d Documentation**: https://github.com/llm-d/llm-d
