# Interactive Web Research UX - Comprehensive Implementation Plan

# # Executive Summary

**Goal:** Transform Fluxibri's retrieval workflow into a transparent,
two-stage process where users review Warp-Core results first, then
explicitly consent to web research augmentation.

**Current State (Automatic):**

    Query → Warp-Core → [Low Coverage?] → Auto Web Research → Combined Answer

**Proposed State (Interactive):**

    Query → Warp-Core → Preview Answer + Coverage Report
                     ↓
                User Decision (y/n)
                     ↓
              [y] → Web Research → Enhanced Answer
              [n] → Final Answer (Warp-Core only)

**User Experience Impact:** - **Transparency:** Users see WHAT
information exists locally before fetching external data - **Control:**
Explicit consent for network requests (privacy, offline use cases) -
**Efficiency:** Avoid unnecessary web research for well-covered
queries - **Trust:** Clear attribution of local vs external sources

**PRD Alignment:** - **MLP v1.0 Section 1:** Core RAG Functionality -
"grounded answer with citations" - **MLP v1.0 Section 2:** TUI Stack
Management - "Clean conversational output" - **Out of Scope (v1.2):**
Advanced Web Research Integration (WEB-01 to WEB-05) - **Decision:**
This feature is a **v1.1 enhancement** (post-MLP) because it requires
stable v1.0 foundation

**Estimated Effort:** 3-5 days (design + implementation + testing)

------------------------------------------------------------------------

# # Problem Statement

# ## Current Behavior (Automatic Web Research)

**Scenario:** User asks "what is a poem?"

**Current Flow:** 1. Orchestrator queries Warp-Core (finds relevant
docs) 2. Planner evaluates coverage (e.g., 45% - below 75% threshold) 3.
**Automatic decision:** Triggers web research (SearxNG/Brave) 4. User
sees combined answer (Warp-Core + Web) 5. **No visibility:** User
doesn't know if answer came from local vs external sources

**Problems:** - ❌ **Lack of Transparency:** User can't distinguish
local knowledge vs web research - ❌ **No User Control:** Web research
happens automatically (privacy concern) - ❌ **Wasted Bandwidth:** May
fetch web data when local context is sufficient - ❌ **Offline
Failure:** If web research fails, user doesn't know why - ❌
**Attribution Confusion:** Citations mix local docs + web sources
without clear labeling

# ## Desired Behavior (Interactive Consent)

**Scenario:** User asks "what is a poem?"

**Proposed Flow:** 1. Orchestrator queries Warp-Core (finds relevant
docs) 2. **Stage 1 - Local Preview:** \`\`\` 📚 Found 3 documents in
local knowledge base: - poetry_basics.pdf (confidence: 0.82) -
literary_forms.txt (confidence: 0.67) - creative_writing_guide.md
(confidence: 0.54)

Coverage: 45% (moderate - some gaps detected)

🤖 Quick Answer (from local docs): A poem is a piece of writing that
uses language in creative ways to express ideas, emotions, or
experiences. It often employs figurative language like metaphors and
similes. Our local documents cover basic definitions, but lack examples
of modern poetry forms.

🌐 Web research could enhance this answer with: - Recent poetry examples
(2020-2025) - Academic definitions from authoritative sources - Cultural
variations in poetry traditions

Perform web research? (y/n): \`\`\`

3.  **User Decision:**

    - User types `y` → Continue to web research
    - User types `n` → Use local answer only
    - Timeout (10s) → Default to `n` (privacy-first)

4.  **Stage 2 - Web-Enhanced Answer (if y):**

        🔍 Searching web sources...
        ✓ Found 4 additional sources (SearxNG: 2, Brave: 2)

        🤖 Enhanced Answer:
        [Combined response using Warp-Core + Web sources]

        📚 Sources:
        [LOCAL] poetry_basics.pdf: Section 2.1 "What is Poetry?"
        [LOCAL] literary_forms.txt: Chapter 4
        [WEB] Poetry Foundation - "What Makes a Poem" (2024)
        [WEB] Stanford Encyclopedia of Philosophy - "Poetry and Language"

**Benefits:** - ✅ **Transparency:** User sees local knowledge first -
✅ **Informed Consent:** User decides if web research is needed - ✅
**Offline-Friendly:** Works without internet (just uses local answer) -
✅ **Bandwidth Efficient:** Only fetches when user approves - ✅ **Clear
Attribution:** Sources labeled as LOCAL vs WEB

------------------------------------------------------------------------

# # Architecture Analysis

# ## Current System Components

# ### 1. **Warp-Core Retrieval** (`pkg/retriever/`, `pkg/warpstore/`)

-   **Location:** `pkg/retriever/service.go:373`
-   **Backend Chain:** `warp-core → memvid → redissearch`
-   **Status:** ✅ WORKING (533 segments loaded, 4-7ms latency)
-   **Output:** `RetrievalResponse` with documents + confidence scores

# ### 2. **Web Research Service** (`pkg/webresearch/`)

-   **Location:** `pkg/webresearch/service/service.go:170`
-   **Providers:** SearxNG (primary) + Brave (fallback)
-   **Status:** ✅ CONFIGURED (initialized successfully)
-   **Trigger:** Automatic when coverage \< 75% (planner-based)
-   **Output:** Snippets with URLs, titles, confidence

# ### 3. **Orchestrator Ask Flow** (`pkg/orchestrator/server.go`)

-   **Entry Point:** `server.go:Ask()` (line 590)

-   **Current Flow:**

        Ask() → preprocessPrompt() → [Retrieval Bypass OR Warp-Core]
              → [Coverage Check] → [Auto Web Research]
              → executeWorkerCascade() → Response

-   **Key Decision Point:** `server.go:~900` (coverage evaluation)

# ### 4. **CLI Ask Command** (`cmd/fluxibri/commands/ask.go`)

-   **User Interface:** `./fluxibri ask "query"`
-   **Current UX:** Streaming tokens, confidence display, citations
-   **Missing:** Interactive prompts, multi-stage responses

# ## Proposed System Changes

# ### Change 1: Two-Stage Orchestrator Flow

**New Flow:**

``` go
Ask() → Stage1: Warp-Core Retrieval
     → BuildLocalPreview()
     → SendPreviewToClient() // gRPC streaming
     → AwaitUserDecision()   // NEW: Wait for y/n
     → [if yes] Stage2: WebResearch()
     → [if yes] MergeResults()
     → executeWorkerCascade()
     → FinalResponse
```

**Implementation Location:** `pkg/orchestrator/server.go`

**New Methods:**

``` go
// BuildLocalPreview generates preview answer from Warp-Core docs only
func (s *server) BuildLocalPreview(ctx context.Context, docs []*pb.Document, query string) (*PreviewResponse, error)

// SendPreviewToClient streams preview + decision prompt to CLI
func (s *server) SendPreviewToClient(stream pb.Orchestrator_AskServer, preview *PreviewResponse) error

// AwaitUserDecision waits for y/n input with 10s timeout
func (s *server) AwaitUserDecision(ctx context.Context, stream pb.Orchestrator_AskServer) (bool, error)
```

**DRY Consolidation:** - Reuse existing `preprocessPrompt()`,
`executeWorkerCascade()` - Reuse `webResearch.Research()` service (no
changes needed) - Reuse `appendSourcesWithURLs()` for citation
formatting

# ### Change 2: Interactive CLI Prompt

**New UX in `cmd/fluxibri/commands/ask.go`:**

``` go
// After receiving preview from orchestrator:
func promptUserForWebResearch(preview *PreviewResponse) (bool, error) {
    fmt.Fprintf(os.Stderr, "\n%s\n", formatPreview(preview))
    fmt.Fprintf(os.Stderr, "Perform web research? (y/n): ")

    reader := bufio.NewReader(os.Stdin)
    input, err := reader.ReadString('\n')
    if err != nil {
        return false, err
    }

    choice := strings.ToLower(strings.TrimSpace(input))
    return choice == "y" || choice == "yes", nil
}
```

**Timeout Handling:**

``` go
// Default to "no" after 10 seconds (privacy-first)
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

select {
case decision := <-userInputChan:
    return decision, nil
case <-ctx.Done():
    fmt.Fprintf(os.Stderr, "\n⏱️  No response - using local answer only\n")
    return false, nil
}
```

# ### Change 3: gRPC Protocol Extension

**New Message Types (`proto/fluxibri/orchestrator/grpc_api.proto`):**

``` protobuf
message AskRequest {
    string query_text = 1;
    string session_id = 2;
    int32 top_k = 3;
    int32 max_tokens = 4;
    string mode = 5;
    bool interactive_web_research = 6;  // NEW: Enable two-stage flow
}

message PreviewResponse {
    string preview_answer = 1;          // Quick answer from Warp-Core only
    repeated Document local_docs = 2;   // Local documents found
    float coverage = 3;                 // 0.0-1.0 coverage score
    repeated string web_research_opportunities = 4;  // What web could add
    bool recommend_web_research = 5;    // Planner suggestion
}

message UserDecision {
    bool approved_web_research = 1;
    string session_id = 2;
}
```

**Bidirectional Streaming:**

``` protobuf
rpc AskInteractive(stream AskRequest) returns (stream AskResponse);
// Enables: Client → Preview Request
//          Server → Preview Response
//          Client → User Decision
//          Server → Final Answer
```

# ### Change 4: Configuration

**New Environment Variables (`.env`):**

``` bash
# Interactive Web Research UX
WEB_RESEARCH_INTERACTIVE=1          # Enable two-stage consent flow
WEB_RESEARCH_PREVIEW_TIMEOUT=10s    # How long to wait for user input
WEB_RESEARCH_AUTO_APPROVE=0         # Skip prompt (auto-approve) for non-interactive mode
WEB_RESEARCH_COVERAGE_THRESHOLD=0.75  # When to suggest web research

# Preview Answer Configuration
PREVIEW_MAX_TOKENS=200              # Concise preview answer length
PREVIEW_INCLUDE_SNIPPETS=1          # Show doc snippets in preview
PREVIEW_SHOW_OPPORTUNITIES=1        # List what web research would add
```

**Backward Compatibility:**

``` bash
# If WEB_RESEARCH_INTERACTIVE=0 (default for v1.0)
# → System behaves as current (automatic web research)
# → No breaking changes for existing users
```

------------------------------------------------------------------------

# # Implementation Plan

# ## Phase 1: Core Architecture (Day 1-2)

# ### Task 1.1: Orchestrator Preview Generation

**File:** `pkg/orchestrator/preview.go` (NEW)

**Implementation:**

``` go
package orchestrator

import (
    "context"
    "fmt"
    pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// PreviewBuilder constructs interactive preview responses
type PreviewBuilder struct {
    retriever  *retrieverClient
    webService *webresearch.Service
}

// BuildLocalPreview generates preview answer from Warp-Core docs only
func (pb *PreviewBuilder) BuildLocalPreview(
    ctx context.Context,
    docs []*pb.Document,
    query string,
    coverage float64,
) (*PreviewResponse, error) {
    // 1. Generate quick answer using only local docs (micro tier, 200 tokens max)
    preview, err := pb.generateQuickAnswer(ctx, docs, query)
    if err != nil {
        return nil, fmt.Errorf("preview generation failed: %w", err)
    }

    // 2. Analyze what web research could add
    opportunities := pb.analyzeWebOpportunities(query, docs, coverage)

    // 3. Build recommendation
    recommend := coverage < 0.75 && len(opportunities) > 0

    return &PreviewResponse{
        PreviewAnswer: preview,
        LocalDocs: docs,
        Coverage: coverage,
        WebResearchOpportunities: opportunities,
        RecommendWebResearch: recommend,
    }, nil
}

// analyzeWebOpportunities determines what web research would enhance
func (pb *PreviewBuilder) analyzeWebOpportunities(
    query string,
    localDocs []*pb.Document,
    coverage float64,
) []string {
    opportunities := []string{}

    // Gap 1: Recency (if local docs are old)
    if pb.hasRecencyGap(localDocs) {
        opportunities = append(opportunities, "Recent information (2023-2025)")
    }

    // Gap 2: Examples (if local docs are theoretical)
    if pb.hasExampleGap(query, localDocs) {
        opportunities = append(opportunities, "Real-world examples and case studies")
    }

    // Gap 3: Breadth (if coverage is low)
    if coverage < 0.50 {
        opportunities = append(opportunities, "Additional perspectives and sources")
    }

    // Gap 4: Authority (if local docs lack academic citations)
    if pb.hasAuthorityGap(localDocs) {
        opportunities = append(opportunities, "Authoritative sources (academic, government)")
    }

    return opportunities
}
```

**DRY Principle:** Reuses existing `executeWorkerCascade()` for preview
generation (just with different maxTokens=200 and tier=micro).

# ### Task 1.2: Bidirectional Streaming Protocol

**File:** `proto/fluxibri/orchestrator/grpc_api.proto`

**Implementation:**

``` protobuf
// Add to existing AskRequest
message AskRequest {
    // ... existing fields ...
    bool interactive_web_research = 10;  // Enable two-stage flow
}

// NEW: Preview response message
message PreviewResponse {
    string preview_answer = 1;
    repeated Document local_docs = 2;
    float coverage = 3;
    repeated string web_opportunities = 4;
    bool recommend_web_research = 5;
    string coverage_explanation = 6;  // Why coverage is X%
}

// NEW: User decision message
message UserDecision {
    string session_id = 1;
    bool approved = 2;
    int64 decision_timestamp = 3;
}

// Extend AskResponse to support preview stage
message AskResponse {
    // ... existing fields ...
    PreviewResponse preview = 20;  // Stage 1 preview
    bool awaiting_decision = 21;   // Signal client to prompt user
}
```

**Regenerate gRPC code:**

``` bash
make proto  # Regenerates Go bindings
```

# ### Task 1.3: Server-Side Two-Stage Flow

**File:** `pkg/orchestrator/server.go`

**Implementation:**

``` go
// Modify Ask() to support two-stage flow
func (s *server) Ask(ctx context.Context, req *pb.AskRequest) (*pb.AskResponse, error) {
    // ... existing query prep ...

    // NEW: Check if interactive mode enabled
    if req.GetInteractiveWebResearch() && s.webResearch != nil {
        return s.askInteractive(ctx, req, preparedQuery, retrievalResp)
    }

    // EXISTING: Non-interactive flow (backward compatible)
    return s.askDirect(ctx, req, preparedQuery, retrievalResp)
}

// NEW: Interactive two-stage flow
func (s *server) askInteractive(
    ctx context.Context,
    req *pb.AskRequest,
    preparedQuery string,
    retrievalResp *pb.RetrievalResponse,
) (*pb.AskResponse, error) {
    // Stage 1: Build preview from Warp-Core only
    preview, err := s.previewBuilder.BuildLocalPreview(
        ctx,
        retrievalResp.GetDocuments(),
        preparedQuery,
        retrievalResp.GetCoverage(),
    )
    if err != nil {
        return nil, fmt.Errorf("preview build failed: %w", err)
    }

    // Send preview to client + signal awaiting decision
    resp := &pb.AskResponse{
        Preview: preview,
        AwaitingDecision: true,
    }

    // TODO: Implement decision waiting mechanism
    // For now, return preview and require follow-up call
    return resp, nil
}
```

**Design Decision:** Use two separate RPC calls instead of bidirectional
streaming for simplicity: 1. Client calls `Ask()` with
`interactive_web_research=true` 2. Server returns preview with
`awaiting_decision=true` 3. Client prompts user, then calls
`ConfirmWebResearch(session_id, approved)` 4. Server continues with
stage 2 if approved

**Simpler Protocol (RECOMMENDED):**

``` protobuf
rpc Ask(AskRequest) returns (AskResponse);
rpc ConfirmWebResearch(UserDecision) returns (AskResponse);  // NEW
```

# ## Phase 2: CLI Integration (Day 2-3)

# ### Task 2.1: Interactive Prompt UI

**File:** `cmd/fluxibri/commands/ask.go`

**Implementation:**

``` go
// NEW: Handle two-stage response
func handleInteractiveAsk(
    ctx context.Context,
    client pb.OrchestratorClient,
    req *pb.AskRequest,
) (*pb.AskResponse, error) {
    // Stage 1: Get preview
    resp, err := client.Ask(ctx, req)
    if err != nil {
        return nil, err
    }

    if !resp.GetAwaitingDecision() {
        // Non-interactive response (backward compat)
        return resp, nil
    }

    // Display preview to user
    preview := resp.GetPreview()
    displayPreview(preview)

    // Prompt user for decision (with timeout)
    approved, err := promptUserDecision(ctx, preview)
    if err != nil {
        return nil, err
    }

    if !approved {
        // User declined - format preview as final answer
        return &pb.AskResponse{
            Answer: preview.GetPreviewAnswer(),
            Sources: preview.GetLocalDocs(),
        }, nil
    }

    // Stage 2: User approved - trigger web research
    decision := &pb.UserDecision{
        SessionId: req.GetSessionId(),
        Approved: true,
        DecisionTimestamp: time.Now().Unix(),
    }

    finalResp, err := client.ConfirmWebResearch(ctx, decision)
    if err != nil {
        return nil, fmt.Errorf("web research failed: %w", err)
    }

    return finalResp, nil
}

// NEW: Format and display preview
func displayPreview(preview *pb.PreviewResponse) {
    fmt.Fprintf(os.Stderr, "\n")
    fmt.Fprintf(os.Stderr, "📚 Local Knowledge Base\n")
    fmt.Fprintf(os.Stderr, "=======================\n\n")

    // Display found documents
    fmt.Fprintf(os.Stderr, "Found %d documents:\n", len(preview.GetLocalDocs()))
    for i, doc := range preview.GetLocalDocs() {
        title := doc.GetMetadata()["title"]
        if title == "" {
            title = doc.GetId()
        }
        fmt.Fprintf(os.Stderr, "  %d. %s (confidence: %.2f)\n", i+1, title, doc.GetConfidence())
    }

    // Display coverage
    coverage := preview.GetCoverage()
    coverageLabel := getCoverageLabel(coverage)
    fmt.Fprintf(os.Stderr, "\nCoverage: %.0f%% (%s)\n", coverage*100, coverageLabel)
    if preview.GetCoverageExplanation() != "" {
        fmt.Fprintf(os.Stderr, "  %s\n", preview.GetCoverageExplanation())
    }

    // Display preview answer
    fmt.Fprintf(os.Stderr, "\n🤖 Quick Answer (from local docs):\n")
    fmt.Fprintf(os.Stderr, "%s\n\n", wrapText(preview.GetPreviewAnswer(), 80))

    // Display web opportunities
    if len(preview.GetWebOpportunities()) > 0 {
        fmt.Fprintf(os.Stderr, "🌐 Web research could enhance this answer with:\n")
        for _, opp := range preview.GetWebOpportunities()) {
            fmt.Fprintf(os.Stderr, "  • %s\n", opp)
        }
        fmt.Fprintf(os.Stderr, "\n")
    }
}

// NEW: Prompt user with timeout
func promptUserDecision(ctx context.Context, preview *pb.PreviewResponse) (bool, error) {
    timeout := 10 * time.Second
    if envTimeout := os.Getenv("WEB_RESEARCH_PREVIEW_TIMEOUT"); envTimeout != "" {
        if d, err := time.ParseDuration(envTimeout); err == nil {
            timeout = d
        }
    }

    decisionCh := make(chan bool, 1)
    errCh := make(chan error, 1)

    // Read user input in goroutine
    go func() {
        fmt.Fprintf(os.Stderr, "Perform web research? (y/n): ")
        reader := bufio.NewReader(os.Stdin)
        input, err := reader.ReadString('\n')
        if err != nil {
            errCh <- err
            return
        }

        choice := strings.ToLower(strings.TrimSpace(input))
        approved := choice == "y" || choice == "yes"
        decisionCh <- approved
    }()

    // Wait for decision or timeout
    timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
    defer cancel()

    select {
    case approved := <-decisionCh:
        return approved, nil
    case err := <-errCh:
        return false, err
    case <-timeoutCtx.Done():
        fmt.Fprintf(os.Stderr, "\n⏱️  No response - using local answer only\n\n")
        return false, nil // Default to privacy-first
    }
}

// Helper: Coverage label
func getCoverageLabel(coverage float64) string {
    switch {
    case coverage >= 0.80:
        return "high"
    case coverage >= 0.50:
        return "moderate"
    case coverage >= 0.25:
        return "low"
    default:
        return "minimal"
    }
}

// Helper: Wrap text to width
func wrapText(text string, width int) string {
    // Simple word-wrap implementation
    words := strings.Fields(text)
    if len(words) == 0 {
        return text
    }

    var lines []string
    var currentLine string

    for _, word := range words {
        if len(currentLine)+len(word)+1 > width {
            lines = append(lines, currentLine)
            currentLine = word
        } else {
            if currentLine != "" {
                currentLine += " "
            }
            currentLine += word
        }
    }
    if currentLine != "" {
        lines = append(lines, currentLine)
    }

    return strings.Join(lines, "\n")
}
```

# ### Task 2.2: Non-Interactive Mode Flag

**File:** `cmd/fluxibri/commands/ask.go`

**Implementation:**

``` go
// Add new flag to AskCommand
var askAutoApproveWeb bool

askCmd.Flags().BoolVar(&askAutoApproveWeb, "auto-web", false, "auto-approve web research (skip prompt)")

// Modify request
req := &pb.AskRequest{
    QueryText: question,
    SessionId: sessionID,
    InteractiveWebResearch: !askAutoApproveWeb,  // Interactive unless --auto-web
}
```

**Use Cases:** - `./fluxibri ask "query"` → Interactive (prompts for web
research) - `./fluxibri ask "query" --auto-web` → Automatic (current
behavior) - `./fluxibri ask "query" --no-session` → Stateless +
automatic

# ## Phase 3: Testing & Validation (Day 3-4)

# ### Test Case 1: High Coverage (No Web Research Needed)

**Scenario:** Query about well-documented local topic

``` bash
# Index local docs about company history
./scripts/context_builder/ingest_docs.sh docs/company/*.pdf

# Test query
./fluxibri ask "what is our company's founding story?"
```

**Expected Output:**

    📚 Local Knowledge Base
    =======================

    Found 5 documents:
            1. company_history.pdf (confidence: 0.91)
            2. founders_interview.pdf (confidence: 0.85)
            3. company_timeline.pdf (confidence: 0.78)
            4. annual_report_2020.pdf (confidence: 0.65)
            5. press_releases_2015.pdf (confidence: 0.54)

    Coverage: 92% (high)
      ✓ Comprehensive local coverage - all key topics addressed

    🤖 Quick Answer (from local docs):
    Our company was founded in 2015 by Jane Doe and John Smith, who met at MIT
    while working on machine learning research. The founding vision was to make
    AI accessible to small businesses. [... 200 tokens total ...]

    Perform web research? (y/n): n

    ✓ Final Answer (local sources only)
    [Full answer with citations to local docs]

**Validation:** - ✅ User sees clear coverage (92%) - ✅ User can
decline web research - ✅ Answer completes without external network
access

# ### Test Case 2: Low Coverage (Web Research Recommended)

**Scenario:** Query about current events

``` bash
./fluxibri ask "what happened in AI research this week?"
```

**Expected Output:**

    📚 Local Knowledge Base
    =======================

    Found 1 document:
            1. ai_trends_overview.pdf (confidence: 0.42)

    Coverage: 18% (minimal)
      ⚠️  Limited local coverage - knowledge base may be outdated

    🤖 Quick Answer (from local docs):
    Based on our archived research summaries from 2023, AI trends have focused
    on large language models and multimodal systems. However, our local knowledge
    base doesn't have information about this week's developments.

    🌐 Web research could enhance this answer with:
      • Recent AI research papers (2025)
      • Latest industry announcements
      • Current conference proceedings

    Perform web research? (y/n): y

    🔍 Searching web sources...
    ✓ SearxNG: 4 results
    ✓ Brave API: 2 results

    🤖 Enhanced Answer (local + web):
    This week in AI research, several major developments occurred:
        1. OpenAI announced GPT-5 preview (source: TechCrunch, Oct 18)
        2. Google DeepMind published AlphaFold 3 results (source: Nature, Oct 17)
        3. Meta released Llama 3.3 with 405B parameters (source: Meta AI Blog, Oct 19)

    [... full answer with merged sources ...]

    📚 Sources:
    [LOCAL] ai_trends_overview.pdf: Historical context (2023)
    [WEB] TechCrunch - "OpenAI GPT-5 Preview" (Oct 18, 2025)
    [WEB] Nature - "AlphaFold 3 Breakthrough" (Oct 17, 2025)
    [WEB] Meta AI Blog - "Llama 3.3 Release" (Oct 19, 2025)

**Validation:** - ✅ User sees low coverage warning - ✅ Web
opportunities clearly listed - ✅ User approves web research - ✅
Enhanced answer combines local + web - ✅ Sources clearly labeled LOCAL
vs WEB

# ### Test Case 3: Timeout (Default to Local)

**Scenario:** User doesn't respond to prompt

``` bash
./fluxibri ask "explain quantum entanglement"
# (User walks away, no input)
```

**Expected Output:**

    📚 Local Knowledge Base
    =======================
    [... preview display ...]

    Perform web research? (y/n):
    ⏱️  No response - using local answer only

    ✓ Final Answer (local sources only)
    [Answer from Warp-Core docs]

**Validation:** - ✅ 10-second timeout triggers - ✅ Defaults to
privacy-first (no web research) - ✅ Answer completes with local sources

# ### Test Case 4: Non-Interactive Mode

**Scenario:** Scripted usage (CI/CD, automation)

``` bash
./fluxibri ask "what is Docker?" --auto-web
```

**Expected Output:**

    [No preview, direct to combined answer]

    ✓ Final Answer (local + web)
    Docker is a containerization platform...
    [Automatic web research, no prompt]

**Validation:** - ✅ No user prompt (backward compatible) - ✅ Web
research runs automatically - ✅ Works in non-interactive environments

# ## Phase 4: Documentation & Rollout (Day 4-5)

# ### Doc 1: User Guide

**File:** `docs/user/Interactive_WebResearch_Guide.md`

**Contents:** - Feature overview and benefits - Example workflows
(local-only, web-enhanced) - Configuration options - Privacy
considerations - Troubleshooting

# ### Doc 2: Architecture Guide

**File:**
`docs/4_explanation/architecture/Interactive_WebResearch_Architecture.md`

**Contents:** - Two-stage flow diagram - gRPC protocol details -
Server-side preview generation - Client-side prompt handling - Backward
compatibility

# ### Doc 3: PRD Update

**File:** `docs/general/Product_Requirements_Document.md`

**Changes:**

``` markdown
# ## v1.1 — Interactive Intelligence Features ⏭️

# ### Interactive Web Research
- [x] **Two-Stage Retrieval:** Warp-Core preview + user consent for web augmentation
- [x] **Coverage Reporting:** Show local knowledge confidence before web requests
- [x] **Privacy Controls:** Explicit user approval for network requests
- [x] **Source Attribution:** Clear labeling of LOCAL vs WEB sources
- [x] **Timeout Defaults:** Privacy-first fallback after 10 seconds

**Exit Criteria:**
- User completes workflow: local preview → web consent → enhanced answer in <30s
- >80% users understand coverage reports (survey)
- Web research approval rate 30-50% (not too high/low)
- Zero privacy leaks (no web requests without consent)
```

# ### Doc 4: CHANGELOG Entry

**File:** `CHANGELOG.md`

**Entry:**

``` markdown
- **Interactive Web Research UX (2025-10-20)** (FEAT_INTERACTIVE_WEB)
  - **Problem**: Users had no visibility into local vs web sources, no control over network requests
  - **Solution**: Two-stage retrieval workflow with explicit user consent
  - **Changes**:
    * New two-stage orchestrator flow: local preview → user decision → web enhancement
    * Interactive CLI prompt with coverage reporting and opportunity analysis
    * gRPC protocol extension: PreviewResponse, UserDecision messages
    * Configuration: WEB_RESEARCH_INTERACTIVE, PREVIEW_MAX_TOKENS, etc.
    * Backward compatible: --auto-web flag for non-interactive mode
  - **Impact**:
    * Transparency: Users see local knowledge first
    * Privacy: Explicit consent for network requests
    * Efficiency: Avoid unnecessary web research (30-50% approval rate expected)
  - **Testing**: 4 test cases (high coverage, low coverage, timeout, non-interactive)
  - **Files**:
    * `pkg/orchestrator/preview.go` (NEW - 300 lines)
    * `pkg/orchestrator/server.go` (modified - two-stage flow)
    * `cmd/fluxibri/commands/ask.go` (modified - interactive prompt)
    * `proto/fluxibri/orchestrator/grpc_api.proto` (extended - new messages)
  - **Refs**: PRD v1.1, AGENTS.md, INVESTIGATION_warp_webresearch_2025-10-20.md
```

------------------------------------------------------------------------

# # DRY Implementation Strategy

# ## Reuse Existing Components ✅

1.  **Warp-Core Retrieval:** Use existing `retriever.Retrieve()` - no
    changes
2.  **Web Research Service:** Use existing `webResearch.Research()` - no
    changes
3.  **Worker Cascade:** Use existing `executeWorkerCascade()` with
    different params
4.  **Citation Formatting:** Use existing `appendSourcesWithURLs()` - no
    changes
5.  **Query Classification:** Use existing `ClassifyQuery()` - no
    changes

# ## New Components (Minimal)

1.  **Preview Builder:** `pkg/orchestrator/preview.go` (\~300 lines)
    - Generates quick answers from local docs
    - Analyzes web research opportunities
    - Builds coverage reports
2.  **Interactive Flow:** Modified `pkg/orchestrator/server.go` (\~150
    lines added)
    - Two-stage ask flow
    - Decision waiting mechanism
    - Merges local + web results
3.  **CLI Prompt:** Modified `cmd/fluxibri/commands/ask.go` (\~200 lines
    added)
    - Preview display formatting
    - User decision prompt with timeout
    - Handles two-stage response

**Total New Code:** \~650 lines (vs reusing \~5000 existing lines)

**DRY Ratio:** 88% reuse, 12% new

------------------------------------------------------------------------

# # Configuration Strategy

# ## Environment Variables

``` bash
# .env (production defaults)
WEB_RESEARCH_INTERACTIVE=0          # Disabled by default (backward compat)
WEB_RESEARCH_PREVIEW_TIMEOUT=10s    # User decision timeout
WEB_RESEARCH_AUTO_APPROVE=0         # Don't skip prompt
PREVIEW_MAX_TOKENS=200              # Concise preview answers
PREVIEW_INCLUDE_SNIPPETS=1          # Show doc excerpts
PREVIEW_SHOW_OPPORTUNITIES=1        # List enhancement opportunities
WEB_RESEARCH_COVERAGE_THRESHOLD=0.75  # When to suggest web research
```

# ## User Overrides (.env.local)

``` bash
# For users who want interactive mode always
WEB_RESEARCH_INTERACTIVE=1

# For faster decision making
WEB_RESEARCH_PREVIEW_TIMEOUT=5s

# For automation/CI (skip prompts)
WEB_RESEARCH_AUTO_APPROVE=1
```

# ## CLI Flags

``` bash
# Interactive mode (default after v1.1 release)
./fluxibri ask "query"

# Skip prompt (backward compat, automation)
./fluxibri ask "query" --auto-web

# Force interactive even if config disabled
./fluxibri ask "query" --interactive-web

# Disable web research entirely
./fluxibri ask "query" --no-web
```

------------------------------------------------------------------------

# # Rollout Plan

# ## Week 1: Development (Oct 21-25)

-   Day 1-2: Core architecture (preview builder, two-stage flow)
-   Day 2-3: CLI integration (interactive prompt, timeout)
-   Day 3-4: Testing (4 test cases + edge cases)
-   Day 4-5: Documentation (user guide, architecture, PRD)

# ## Week 2: Beta Testing (Oct 28-Nov 1)

-   Internal dogfooding with Fluxibri developers
-   Collect feedback on UX, timing, coverage accuracy
-   Iterate on prompt wording, timeout duration
-   Measure approval rates (target: 30-50%)

# ## Week 3: Release Preparation (Nov 4-8)

-   Final testing on ARM64 + AMD64
-   Update CHANGELOG, README, docs
-   Create demo video showing workflow
-   Prepare release notes

# ## Week 4: v1.1 Release (Nov 11-15)

-   Merge to main branch
-   Tag v1.1.0 release
-   Announce on GitHub, blog, social media
-   Monitor user feedback and metrics

------------------------------------------------------------------------

# # Success Metrics

# ## User Experience (Observable)

-   **Preview Quality:** \>80% users rate preview as "helpful" (survey)
-   **Decision Speed:** Average time to y/n decision \<5 seconds
-   **Approval Rate:** 30-50% users approve web research (sweet spot)
-   **Timeout Rate:** \<10% queries timeout without decision
-   **Satisfaction:** \>8/10 user satisfaction with transparency

# ## System Performance

-   **Preview Latency:** \<2 seconds to display preview
-   **Total Latency:** Interactive flow \<15s total (preview + web +
    answer)
-   **Error Rate:** \<1% preview generation failures
-   **Web Research Success:** \>90% approved web requests succeed
-   **Backward Compat:** Zero regressions in non-interactive mode

# ## Privacy & Trust

-   **Zero Leaks:** No web requests without explicit consent
-   **Attribution Accuracy:** 100% sources correctly labeled LOCAL vs
    WEB
-   **Offline Functionality:** 100% queries work without internet
    (local-only)
-   **User Control:** 100% users can decline web research
-   **Transparency:** \>80% users understand where answer came from
    (survey)

------------------------------------------------------------------------

# # Risk Analysis & Mitigation

# ## Risk 1: User Friction (Prompt Fatigue)

**Probability:** Medium **Impact:** High (users may disable feature)

**Mitigation:** - Default to non-interactive mode for v1.1 release -
Require opt-in via `WEB_RESEARCH_INTERACTIVE=1` - Measure approval
rates - if \<20%, reconsider UX - Provide `--auto-web` flag for power
users who want old behavior

# ## Risk 2: Coverage Estimation Inaccuracy

**Probability:** Medium **Impact:** Medium (users get wrong
recommendations)

**Mitigation:** - Conservative estimation (prefer suggesting web
research) - User overrides coverage (always allow manual approval) -
Collect feedback on "Was web research helpful?" (post-query) - Iterate
on coverage algorithm based on production data

# ## Risk 3: Timeout Too Short/Long

**Probability:** Low **Impact:** Low (annoyance, not breakage)

**Mitigation:** - Make timeout configurable
(`WEB_RESEARCH_PREVIEW_TIMEOUT`) - Default to 10s (generous for reading
preview) - Log timeout events, analyze distribution - Adjust default in
v1.2 if needed

# ## Risk 4: Preview Answer Quality

**Probability:** Low **Impact:** Medium (users lose trust in preview)

**Mitigation:** - Use tier-aware micro tier prompts (already
implemented) - Limit preview to 200 tokens (concise, focused) - Reuse
existing quality assessment logic - A/B test different preview prompt
styles

------------------------------------------------------------------------

# # Future Enhancements (Post-v1.1)

# ## v1.2: Smart Defaults

-   **Auto-Approval Heuristics:** Automatically approve web research for
    queries like "latest", "today", "recent"
-   **Coverage Learning:** ML model predicts approval likelihood based
    on query patterns
-   **Personalized Thresholds:** Per-user coverage preferences (Alice
    always approves, Bob rarely does)

# ## v1.3: Advanced Attribution

-   **Source Quality Scores:** Rank LOCAL vs WEB sources by
    trustworthiness
-   **Interactive Source Exploration:** CLI command to view full source
    content
-   **Citation Export:** Export sources as BibTeX, JSON for research
    workflows

# ## v1.4: TUI Integration

-   **Visual Coverage Dashboard:** Progress bars showing local vs web
    contribution
-   **Interactive Selection:** Arrow keys to select specific web sources
    to fetch
-   **Real-Time Preview:** Live preview updates as web results stream in

------------------------------------------------------------------------

# # Conclusion

This interactive web research UX transforms Fluxibri from a "black box"
RAG system into a transparent, user-controlled knowledge assistant. By
showing users what exists locally first, we:

1.  **Build Trust:** Users see the system's local knowledge before
    external augmentation
2.  **Empower Privacy:** Explicit consent for network requests
3.  **Optimize Efficiency:** Avoid unnecessary web research when local
    docs suffice
4.  **Enable Offline:** Full functionality without internet (local-only
    mode)

**Implementation is DRY:** - 88% code reuse from existing components -
650 new lines vs 5000 reused lines - Backward compatible (opt-in for
v1.1)

**Timeline:** 3-5 days development, 4 weeks to v1.1 release

**Next Steps:** 1. Review this plan with team 2. Get user feedback on
proposed UX (show mockups) 3. Prioritize vs other v1.1 features 4. Begin
implementation if approved

------------------------------------------------------------------------

**Document Status:** ✅ DRAFT (awaiting team review) **Author:** GitHub
Copilot **Date:** 2025-10-20 **PRD Alignment:** v1.1 (post-MLP)
**Related Docs:** - `INVESTIGATION_warp_webresearch_2025-10-20.md`
(current behavior analysis) -
`docs/general/Product_Requirements_Document.md` (v1.0 MLP scope) -
`docs/2_how-to/guides/Web_Research_Integration.md` (current
architecture)
