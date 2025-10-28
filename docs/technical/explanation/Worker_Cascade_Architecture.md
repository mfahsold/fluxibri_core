# Worker Cascade & Status Streaming Architecture

# # 🎯 **Overview**

The Worker Cascade system implements FrugalGPT-style (arXiv:2305.05176)
progressive LLM routing to minimize latency and energy consumption while
maintaining answer quality. Combined with real-time status streaming via
Redis PubSub, users gain full visibility into query processing
pipelines.

**Related reading:** -
`docs/technical/architecture/Worker_Cascade_Mechanics.md` -- trigger
formulas, heuristics, and telemetry payloads -
`docs/technical/architecture/cascade_metrics_quick_ref.md` -- one-page
cheatsheet for operators

# ## **Core Principles**

1.  **Complexity-Based Routing**: Classify queries
    (simple/medium/complex) and route to appropriate worker tier
    (micro/small/big)
2.  **Confidence-Based Escalation**: Start with smallest capable model,
    escalate only when confidence \< threshold
3.  **Partial Context Preservation**: Carry forward partial answers when
    escalating to preserve computation
4.  **Real-Time Transparency**: Stream status events so users see tier
    selection, confidence scores, and escalation decisions

# ## **Expected Impact**

-   **Latency Reduction**: 40-60% faster responses for simple/medium
    queries (micro: \<5s, small: \<10s vs big: 30-180s)
-   **Energy Efficiency**: 70%+ queries handled by smaller workers
    (micro: 2-3W, small: 5-8W vs big: 15-25W)
-   **Cost Optimization**: Reduce token processing costs by routing
    appropriately (inspired by FrugalGPT 98% cost reduction)
-   **User Experience**: No more silent timeouts - users see "tier:
    small (confidence 0.65 \< 0.70) → escalate to big"

------------------------------------------------------------------------

# # 📊 **Architecture Diagram**

    ┌─────────────────────────────────────────────────────────────────────────────┐
    │                            USER CLI (./fluxibri ask)                        │
    │                                                                             │
    │  $ ./fluxibri ask "What is Redis?"                                          │
    │      │                                                                       │
    │      └─────> gRPC Ask() ────────────────────────────────────┐              │
    └─────────────────────────────────────────────────────────────┼───────────────┘
                                                                   │
                                                                   ▼
    ┌─────────────────────────────────────────────────────────────────────────────┐
    │                        ORCHESTRATOR (pkg/orchestrator/server.go)            │
    │                                                                             │
    │  Ask() Entry Point:                                                         │
    │    ├─> 1. evaluateQueryComplexity(prompt)                                  │
    │    │     ├─ Regex pattern matching (8 simple, 3 medium, 11 complex)        │
    │    │     ├─ Returns: QueryComplexity{type, tier, threshold, timeout}       │
    │    │     └─ publishStatus("CASCADE_START", complexity, tier, threshold)    │
    │    │                                                                         │
    │    ├─> 2. executeWorkerCascade(jobID, query, complexity)                   │
    │    │     │                                                                   │
    │    │     ├─── TIER ATTEMPT LOOP ─────────────────────────────────┐         │
    │    │     │                                                         │         │
    │    │     │   ┌─> 2a. Select Worker Tier (micro/small/big)        │         │
    │    │     │   │    └─> publishStatus("CASCADE_ATTEMPT", tier, attempt) │     │
    │    │     │   │                                                     │         │
    │    │     │   ├─> 2b. Enqueue Job to Redis Stream                 │         │
    │    │     │   │    ├─ jobs.micro (for micro tier)                 │         │
    │    │     │   │    ├─ jobs.small (for small tier)                 │         │
    │    │     │   │    └─ jobs.big   (for big tier)                   │         │
    │    │     │   │    └─> publishStatus("QUEUED", queue, node)       │         │
    │    │     │   │                                                     │         │
    │    │     │   ├─> 2c. Wait for Worker Result (timeout=10/30/180s) │         │
    │    │     │   │    └─ Worker publishes PROGRESS, COMPLETED events │         │
    │    │     │   │                                                     │         │
    │    │     │   ├─> 2d. Estimate Confidence(answer)                 │         │
    │    │     │   │    ├─ Heuristics: length, completeness, keyword match │     │
    │    │     │   │    └─> Returns: 0.0-1.0 confidence score          │         │
    │    │     │   │    └─> publishStatus("CASCADE_CONFIDENCE", confidence) │    │
    │    │     │   │                                                     │         │
    │    │     │   └─> 2e. Decision: Accept or Escalate?               │         │
    │    │     │        ├─ If confidence ≥ threshold: ACCEPT ✓         │         │
    │    │     │        │   └─> publishStatus("CASCADE_COMPLETE", tier) │         │
    │    │     │        │   └─> Return answer to user                  │         │
    │    │     │        │                                                │         │
    │    │     │        └─ If confidence < threshold: ESCALATE ↗       │         │
    │    │     │            ├─> publishStatus("CASCADE_ESCALATE",      │         │
    │    │     │            │     from_tier, to_tier, reason)          │         │
    │    │     │            ├─> Preserve partial_context               │         │
    │    │     │            └─> Loop to next tier (retry) ──────────┘         │
    │    │     │                                                                 │
    │    │     └─────────────────────────────────────────────────────────────┘ │
    │    │                                                                         │
    │    └─> 3. Return Final Answer                                              │
    │         ├─ CascadeResult{answer, confidence, tier, escalated, attempts}   │
    │         └─ Log metrics: total_latency, final_tier, escalation_count       │
    │                                                                             │
    └──────────────────────────────────────────────┬──────────────────────────────┘
                                                    │
                                              Redis PubSub
                                           status:<job_id>
                                                    │
                                ┌───────────────────┴───────────────────┐
                                │                                       │
                                ▼                                       ▼
    ┌────────────────────────────────────────┐  ┌──────────────────────────────────┐
    │  WORKER_MICRO (jobs.micro queue)      │  │  WORKER_SMALL (jobs.small queue) │
    │                                        │  │                                  │
    │  • Model: Qwen 0.5B / Phi-2           │  │  • Model: Gemma 2B / Qwen 1.8B   │
    │  • Context: 2K tokens                  │  │  • Context: 4K tokens            │
    │  • Timeout: 10s                        │  │  • Timeout: 30s                  │
    │  • Power: 2-3W                         │  │  • Power: 5-8W                   │
    │  • Use Cases: FAQs, definitions        │  │  • Use Cases: Summaries, lists   │
    │  • Publishes: CLAIMED, PROGRESS,       │  │  • Publishes: CLAIMED, PROGRESS, │
    │                COMPLETED                │  │                COMPLETED         │
    └────────────────────────────────────────┘  └──────────────────────────────────┘

                                ▼
    ┌──────────────────────────────────────────────────────────────────────────────┐
    │  WORKER_BIG (jobs.big queue)                                                 │
    │                                                                              │
    │  • Model: Mistral 7B / Llama 3 8B                                            │
    │  • Context: 8K tokens                                                        │
    │  • Timeout: 180s                                                             │
    │  • Power: 15-25W                                                             │
    │  • Use Cases: Generation, analysis, reasoning                                │
    │  • Terminal Tier: confidence = 1.0 (never escalates further)                │
    │  • Publishes: CLAIMED, PROGRESS, COMPLETED                                  │
    └──────────────────────────────────────────────────────────────────────────────┘

                                ▼ (all status events flow here)
    ┌──────────────────────────────────────────────────────────────────────────────┐
    │                 CLI STATUS HUD (cmd/fluxibri/status_hud.go)                  │
    │                                                                              │
    │  startAskHUD(ctx, clientID):                                                 │
    │    ├─> Redis.Subscribe("status-announce:<clientID>")  // get job_id         │
    │    ├─> Redis.Subscribe("status:<job_id>")             // get events         │
    │    │                                                                          │
    │    └─> statusHUD.handleEvent(ev):                                           │
    │         │                                                                     │
    │         ├─ case "CASCADE_START":                                            │
    │         │    Display: "🎯 Complexity: medium → tier: small"                  │
    │         │                                                                     │
    │         ├─ case "CASCADE_ATTEMPT":                                          │
    │         │    Display: "🔄 Tier small (attempt 1, 30s timeout)"               │
    │         │                                                                     │
    │         ├─ case "QUEUED":                                                   │
    │         │    Display: "[job:abc] waiting for worker_small"                  │
    │         │                                                                     │
    │         ├─ case "CLAIMED":                                                  │
    │         │    Display: "worker_small (warming) [jobs.small]"                 │
    │         │                                                                     │
    │         ├─ case "PROGRESS":                                                 │
    │         │    Display: "worker_small=42 tok@1.9 tps (22s elapsed)"           │
    │         │    Update HUD line dynamically (\r overwrite in TTY)              │
    │         │                                                                     │
    │         ├─ case "CASCADE_CONFIDENCE":                                       │
    │         │    Display: "✓ Confidence: 0.91 (threshold: 0.85) → accept"       │
    │         │                                                                     │
    │         ├─ case "CASCADE_ESCALATE":                                         │
    │         │    Display: "↗️ Escalate small → big: low_confidence"             │
    │         │                                                                     │
    │         ├─ case "CASCADE_COMPLETE":                                         │
    │         │    Display: "✓ Final tier: small (2 attempts, 1200ms total)"      │
    │         │                                                                     │
    │         └─ case "COMPLETED":                                                │
    │              Display: "worker_small=127 tok ✓"                              │
    │              Finish HUD, print final answer                                 │
    │                                                                              │
    │  Output (stderr - live updating):                                           │
    │    🎯 Complexity: medium → tier: small                                       │
    │    🔄 Tier small (attempt 1, 30s timeout)                                    │
    │    [job:abc123] worker_small=42 tok@1.9 tps [jobs.small] (15s elapsed)     │
    │    ✓ Confidence: 0.91 (threshold: 0.85) → accept                            │
    │    ✓ Final tier: small (1 attempt, 1200ms total)                            │
    │                                                                              │
    │  Output (stdout - final answer):                                            │
    │    Redis is an in-memory data structure store used as a database, cache... │
    └──────────────────────────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # 🔄 **Query Processing Flow (Detailed)**

# ## **Example: Simple Query** ("What is Redis?")

        1. User: ./fluxibri ask "What is Redis?"
       └─> CLI sends gRPC Ask(prompt="What is Redis?")

        2. Orchestrator: evaluateQueryComplexity()
       ├─ Pattern match: "what is" (FAQ pattern) → ComplexitySimple
       ├─ Tier: micro
       ├─ Threshold: 0.70
       ├─ Timeout: 10s
       └─> Publish: CASCADE_START {complexity="simple", tier="micro", threshold=0.70}

        3. HUD Display:
       🎯 Complexity: simple → tier: micro

        4. Orchestrator: executeWorkerCascade()
       └─> Attempt 1 (micro tier):
           ├─> Publish: CASCADE_ATTEMPT {tier="micro", attempt=1, timeout_sec=10}
           ├─> HUD: 🔄 Tier micro (attempt 1, 10s timeout)
           │
           ├─> enqueueJob(jobs.micro)
           ├─> Publish: QUEUED {queue="jobs.micro", node="worker_micro_01"}
           ├─> HUD: [job:abc] waiting for worker_micro
           │
           ├─> worker_micro claims job
           ├─> Publish: CLAIMED {worker="worker_micro", queue="jobs.micro"}
           ├─> HUD: worker_micro (warming) [jobs.micro]
           │
           ├─> worker_micro generates tokens
           ├─> Publish: PROGRESS {worker="worker_micro", tokens=25, rate_tps=2.3, elapsed_ms=8200}
           ├─> HUD: worker_micro=25 tok@2.3 tps (8.2s elapsed)
           │
           ├─> worker_micro completes: "Redis is an in-memory data structure store..."
           ├─> Publish: COMPLETED {worker="worker_micro", tokens=45, duration_ms=9100}
           │
           ├─> estimateConfidence(answer) → 0.89 (high)
           ├─> Publish: CASCADE_CONFIDENCE {confidence=0.89, threshold=0.70, decision="accept"}
           ├─> HUD: ✓ Confidence: 0.89 (threshold: 0.70) → accept
           │
           └─> Publish: CASCADE_COMPLETE {final_tier="micro", attempts=1, total_latency_ms=9100}
               HUD: ✓ Final tier: micro (1 attempt, 9100ms total)

        5. Return Answer:
       Redis is an in-memory data structure store used as a database, cache, and message broker...

# ## **Example: Escalation** ("Explain quantum computing")

        1. User: ./fluxibri ask "Explain quantum computing"
       └─> Pattern match: "explain" → ComplexitySimple (looks simple but needs depth)

        2. Attempt 1 (micro tier):
       ├─> micro worker generates: "Quantum computing uses qubits which can be 0 and 1..."
       ├─> estimateConfidence() → 0.52 (low - answer too brief, lacks depth)
       ├─> Publish: CASCADE_CONFIDENCE {confidence=0.52, threshold=0.70, decision="escalate"}
       ├─> HUD: ✗ Confidence: 0.52 (threshold: 0.70) → escalate
       │
       └─> Publish: CASCADE_ESCALATE {from_tier="micro", to_tier="small", reason="low_confidence"}
           HUD: ↗️ Escalate micro → small: low_confidence

        3. Attempt 2 (small tier):
       ├─> Preserve partial_context: "Quantum computing uses qubits which can be 0 and 1..."
       ├─> New prompt: "[PARTIAL_CONTEXT] ... [ORIGINAL_QUERY] Explain quantum computing. Continue with more detail."
       ├─> Publish: CASCADE_ATTEMPT {tier="small", attempt=2, has_partial_context=true}
       ├─> HUD: 🔄 Tier small (attempt 2, 30s timeout) [continuing from partial]
       │
       ├─> small worker generates: "...exploits superposition and entanglement. Applications include cryptography, drug discovery..."
       ├─> estimateConfidence() → 0.79 (medium - better but still incomplete for expert-level)
       ├─> Publish: CASCADE_CONFIDENCE {confidence=0.79, threshold=0.85, decision="escalate"}
       │
       └─> Publish: CASCADE_ESCALATE {from_tier="small", to_tier="big", reason="low_confidence"}
           HUD: ↗️ Escalate small → big: low_confidence

        4. Attempt 3 (big tier - terminal):
       ├─> big worker generates comprehensive answer (500+ tokens)
       ├─> Confidence = 1.0 (terminal tier, no further escalation)
       ├─> Publish: CASCADE_CONFIDENCE {confidence=1.0, decision="accept"}
       ├─> HUD: ✓ Confidence: 1.00 (terminal tier) → accept
       │
       └─> Publish: CASCADE_COMPLETE {final_tier="big", attempts=3, escalated=true, total_latency_ms=45200}
           HUD: ✓ Final tier: big (3 attempts, 45.2s total)

        5. Return Final Answer:
       [Comprehensive quantum computing explanation with applications, limitations, current research...]

------------------------------------------------------------------------

# # 📈 **Performance Metrics**

# ## **Latency Distribution (Projected)**

  Query Type                       Tier    Avg Latency   \% of Queries   Energy/Query
  -------------------------------- ------- ------------- --------------- --------------
  Simple (FAQ, definitions)        micro   5-10s         40%             15-30 mJ
  Medium (summaries, lists)        small   10-30s        35%             50-150 mJ
  Complex (generation, analysis)   big     30-180s       20%             300-1500 mJ
  Escalated (simple→small)         small   15-35s        3%              65-180 mJ
  Escalated (small→big)            big     40-200s       2%              350-1650 mJ

# ## **Cascade Efficiency Gains**

-   **Without Cascade** (all queries → big tier):
    - Avg latency: 60s (median of 30-180s range)
    - Avg energy: 450 mJ
-   **With Cascade** (smart routing):
    - Avg latency: 18s (40% × 7.5s + 35% × 20s + 25% × 80s)
    - Avg energy: 115 mJ (40% × 22mJ + 35% × 100mJ + 25% × 400mJ)
-   **Improvements**:
    - **70% latency reduction** (60s → 18s)
    - **74% energy reduction** (450mJ → 115mJ)
    - **3.3x throughput increase** (same hardware processes 3.3x more
        queries/hour)

# ## **Escalation Rate Targets**

-   **Healthy cascade**: \<10% escalation rate
    - 90%+ queries answered at initial tier
    - 5-7% escalate once (micro→small or small→big)
    - \<3% escalate twice (micro→small→big)
-   **If escalation \>15%**: Complexity classifier needs tuning
    (patterns too aggressive)
-   **If escalation \<5%**: Workers may be over-provisioned (consider
    smaller models)

------------------------------------------------------------------------

# # 🔧 **Implementation Components**

# ## **1. Query Complexity Evaluator** (`pkg/orchestrator/query_complexity.go`)

**Purpose**: Classify queries into simple/medium/complex based on regex
patterns

**Key Functions**:

``` go
func evaluateQueryComplexity(query string) QueryComplexity {
    // 8 simple patterns: "what is", "define", "when was", "who is", etc.
    // 3 medium patterns: "summarize", "list all", "explain how"
    // 11 complex patterns: "write a", "create detailed", "analyze", "compare and contrast", etc.

    return QueryComplexity{
        Type:      ComplexitySimple,  // or Medium, Complex
        Tier:      "micro",            // micro, small, big
        Threshold: 0.70,               // 0.70, 0.85, 1.0
        Timeout:   10,                 // 10s, 30s, 180s
    }
}
```

**Patterns**: - **Simple (→ micro)**:
`(?i)^(what is|define|when was|who is|where is|opening hours|how many|how much)` -
**Medium (→ small)**:
`(?i)(summarize|list all|explain how|describe|outline)` - **Complex (→
big)**:
`(?i)(write a|create|generate|analyze|compare and contrast|develop|design|implement|optimize|integrate|comprehensive|detailed)`

**Tests**: 17 test cases covering edge cases, ambiguous queries,
multi-word patterns

------------------------------------------------------------------------

# ## **2. Worker Cascade Router** (`pkg/orchestrator/worker_cascade.go`)

**Purpose**: Execute multi-tier routing with confidence-based escalation

**Key Functions**:

``` go
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    jobID string,
    preparedQuery string,
    promptText string,
    complexity QueryComplexity,
    backend string,
    clientID string,
    temperature float32,
    adapters []string,
) (*CascadeResult, error) {
    // Loop: attempt → enqueue → wait → estimate confidence → decide

    for {
        // 1. Build job for current tier
        j := job{JobID: jobID, Role: currentTier, Timeout: complexity.TimeoutSeconds(), ...}

        // 2. Enqueue to tier-specific queue (jobs.micro / jobs.small / jobs.big)
        s.enqueueJob(ctx, j, node)

        // 3. Wait for worker result (with timeout)
        result := s.waitForJobResult(ctx, jobID, timeout)

        // 4. Estimate confidence (heuristic: length, completeness, keywords)
        confidence := estimateConfidence(result.AnswerText, promptText, complexity)

        // 5. Decide: accept or escalate?
        if confidence >= confidenceThreshold {
            return &CascadeResult{AnswerText: result, Confidence: confidence, WorkerTier: currentTier, ...}
        }

        // 6. Escalate to next tier
        partialContext = result.AnswerText  // preserve partial answer
        currentTier = escalateTier(currentTier)
        attempts++
    }
}
```

**Confidence Estimation** (heuristic, interim until LLM-as-judge):

``` go
func estimateConfidence(answer, query string, complexity QueryComplexity) float64 {
    score := 0.6  // baseline

    // Length check
    if len(answer) > 50:  score += 0.1
    if len(answer) > 150: score += 0.1

    // Completeness (has ending punctuation)
    if strings.HasSuffix(answer, ".") || strings.HasSuffix(answer, "!") {
        score += 0.05
    }

    // Query keyword presence (ensures answer is relevant)
    keywords := extractKeywords(query)
    matches := 0
    for _, kw := range keywords {
        if strings.Contains(strings.ToLower(answer), strings.ToLower(kw)) {
            matches++
        }
    }
    if matches > 0: score += 0.1 * float64(matches) / float64(len(keywords))

    return min(score, 1.0)
}
```

**Escalation Logic**:

    micro (0.7 threshold) → confidence < 0.7 → small
    small (0.85 threshold) → confidence < 0.85 → big
    big (terminal) → confidence = 1.0 (never escalates)

------------------------------------------------------------------------

# ## **3. Status Publisher** (`pkg/orchestrator/server.go`)

**Purpose**: Emit JSON events to Redis PubSub for HUD consumption

**Implementation**:

``` go
func (s *Server) publishStatus(ctx context.Context, jobID, event string, extra map[string]any) {
    payload := map[string]any{
        "ts":     time.Now().Format(time.RFC3339),
        "event":  event,
        "job_id": jobID,
    }
    for k, v := range extra {
        payload[k] = v
    }

    data, _ := json.Marshal(payload)
    s.RDB.Publish(ctx, "status:"+jobID, string(data))
}
```

**Event Types**: - `CASCADE_START` - Initial complexity evaluation -
`CASCADE_ATTEMPT` - Starting tier attempt - `CASCADE_CONFIDENCE` -
Confidence score + decision - `CASCADE_ESCALATE` - Escalation event -
`CASCADE_COMPLETE` - Final cascade result - `QUEUED` - Job enqueued to
Redis stream - `CLAIMED` - Worker claimed job - `PROGRESS` - Token
generation progress - `COMPLETED` - Job finished successfully -
`FAILED` - Job failed with error

------------------------------------------------------------------------

# ## **4. Status HUD** (`cmd/fluxibri/status_hud.go`)

**Purpose**: Subscribe to status events and render live progress display

**Implementation**:

``` go
type statusHUD struct {
    jobID               string
    interactive         bool  // TTY mode (live updating) vs non-interactive (multi-line)
    writer              io.Writer
    workers             map[string]*workerProgress

    // Cascade tracking (NEW)
    cascadeComplexity   string
    cascadeCurrentTier  string
    cascadeAttempts     int
    cascadeConfidence   float64
    cascadeEscalated    bool

    // ... existing fields (context, warp, etc.)
}

func (h *statusHUD) handleEvent(ev *statusEvent) bool {
    switch ev.Event {
    case "CASCADE_START":
        h.cascadeComplexity = stringField(ev.Fields["complexity"])
        h.cascadeCurrentTier = stringField(ev.Fields["initial_tier"])
        fmt.Fprintf(h.writer, "🎯 Complexity: %s → tier: %s\n", h.cascadeComplexity, h.cascadeCurrentTier)

    case "CASCADE_ATTEMPT":
        h.cascadeCurrentTier = stringField(ev.Fields["tier"])
        h.cascadeAttempts, _ = intField(ev.Fields["attempt"])
        timeout, _ := intField(ev.Fields["timeout_sec"])
        fmt.Fprintf(h.writer, "🔄 Tier %s (attempt %d, %ds timeout)\n", h.cascadeCurrentTier, h.cascadeAttempts, timeout)

    case "CASCADE_CONFIDENCE":
        h.cascadeConfidence, _ = floatField(ev.Fields["confidence"])
        threshold, _ := floatField(ev.Fields["threshold"])
        decision := stringField(ev.Fields["decision"])
        icon := "✓"
        if decision == "escalate" {
            icon = "↗"
        }
        fmt.Fprintf(h.writer, "%s Confidence: %.2f (threshold: %.2f) → %s\n", icon, h.cascadeConfidence, threshold, decision)

    case "CASCADE_ESCALATE":
        fromTier := stringField(ev.Fields["from_tier"])
        toTier := stringField(ev.Fields["to_tier"])
        reason := stringField(ev.Fields["reason"])
        fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s\n", fromTier, toTier, reason)

    // ... handle other events (PROGRESS, COMPLETED, etc.)
    }
}
```

**Display Modes**: - **Interactive (TTY)**: One-line updates with `\r`
overwrite
`[job:abc] worker_small=42 tok@1.9 tps [jobs.small] (15s elapsed)`

-   **Non-Interactive (pipes/logs)**: Multi-line output

        🎯 Complexity: medium → tier: small
        🔄 Tier small (attempt 1, 30s timeout)
        [job:abc] waiting for worker_small
        worker_small (warming) [jobs.small]
        worker_small=42 tok@1.9 tps (15s elapsed)
        ✓ Confidence: 0.91 (threshold: 0.85) → accept
        ✓ Final tier: small (1 attempt, 1200ms total)

------------------------------------------------------------------------

# # 🧪 **Testing Strategy**

# ## **Unit Tests** (`pkg/orchestrator/*_test.go`)

1.  **Query Complexity Tests** (17 cases):
    - Simple patterns: "What is X?", "Define Y"
    - Medium patterns: "Summarize Z", "List all W"
    - Complex patterns: "Write a detailed X", "Analyze Y and Z"
    - Edge cases: Empty query, multi-word patterns, case sensitivity
    - Performance: \<10µs per classification
2.  **Cascade Routing Tests**:
    - Mock workers returning answers with varying lengths/quality
    - Test confidence estimation (0.0-1.0 range)
    - Test escalation logic (micro→small→big)
    - Test partial context preservation
    - Test timeout handling (10s/30s/180s)
3.  **Status Publishing Tests**:
    - Mock Redis client
    - Verify event JSON structure
    - Test all event types (CASCADE_START, ATTEMPT, CONFIDENCE,
        ESCALATE, COMPLETE)

# ## **Integration Tests** (`tests/integration/cascade_test.go`)

1.  **E2E Simple Query** (no escalation):

    ``` bash
    ./fluxibri ask "What is Redis?"
# Expected: micro tier, 5-10s latency, confidence >0.7
    ```

2.  **E2E Medium Query** (no escalation):

    ``` bash
    ./fluxibri ask "Summarize TransLog features"
# Expected: small tier, 10-30s latency, confidence >0.85
    ```

3.  **E2E Complex Query** (direct big route):

    ``` bash
    ./fluxibri ask "Write detailed API guide for Fluxibri microservices"
# Expected: big tier, 30-180s latency, confidence 1.0
    ```

4.  **E2E Escalation** (micro→small→big):

    ``` bash
    ./fluxibri ask "Explain quantum computing for experts"
# Expected: 3 attempts, final tier big, escalation events visible
    ```

# ## **HUD Display Tests**

1.  **TTY Mode** (interactive):
    - Verify `\r` overwrite updates
    - Verify ANSI escape sequences stripped
    - Test terminal width adaptation
2.  **Non-TTY Mode** (pipes):
    - Verify multi-line output
    - No ANSI escapes
    - Grep-able format
3.  **Event Parsing**:
    - Test all 9 event types
    - Test malformed JSON handling
    - Test missing fields (graceful degradation)

------------------------------------------------------------------------

# # 📚 **References**

# ## **Research Papers**

-   FrugalGPT (arXiv:2305.05176): Cascade routing, confidence
    thresholds, 98% cost reduction
-   CRAG (Corrective RAG): Self-assessment and fallback chains
-   Graph-of-Thoughts: Multi-path reasoning with confidence scoring

# ## **Implementation Files**

-   **Complexity**: `pkg/orchestrator/query_complexity.go` (191 lines,
    17 tests)
-   **Cascade**: `pkg/orchestrator/worker_cascade.go` (260 lines)
-   **Server Integration**: `pkg/orchestrator/server.go` (lines
    2732-2815)
-   **HUD**: `cmd/fluxibri/status_hud.go` (659 lines)
-   **HUD Startup**: `cmd/fluxibri/main.go` (lines 2180-2300)

# ## **Configuration**

-   **.env**: Worker timeouts (JOB_TIMEOUT_SEC, JOB_TIMEOUT_MICRO,
    JOB_TIMEOUT_SMALL)
-   **Worker Tiers**: micro (Qwen 0.5B), small (Gemma 2B), big (Mistral
    7B)
-   **Redis Channels**: `status:<job_id>`, `status-announce:<client_id>`

# ## **Related Documents**

-   [Status Streaming
    Architecture](/docs/technical/architecture/Status_Streaming_Architecture.md) -
    Full status event catalog
-   [Product Requirements
    Document](/docs/Product_Requirements_Document.md) - Worker cascade
    PRD section
-   [AGENTS.md](/AGENTS.md) - Developer guidelines for status system
