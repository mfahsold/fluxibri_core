# Ask Command UX - Implementation Delta Analysis

**Status**: Research & Planning Phase **Decision**: Option A (Unified
QueryMetadata System) - Approved 2025-10-20 **Timeline**: 3-4 days
implementation **Risk Level**: Low (well-defined scope, research-backed)

# # Executive Summary

Fluxibri currently has **two separate, non-integrated query analysis
systems**:

1.  **QueryComplexity** (ACTIVE): `pkg/orchestrator/query_complexity.go`
    - Purpose: Worker tier routing (micro/small/big)
    - Has: Simple/Medium/Complex classification, WorkerTier(),
        ConfidenceThreshold()
    - Missing: MaxTokens logic, sampling parameters, query type
        classification
2.  **QueryType** (ARCHIVED): `docs/archive/query_classifier.go`
    - Purpose: Task-specific optimization
        (Math/Code/Factual/Definition/Reasoning/Creative)
    - Has: MaxTokens (7/256/50/512/768/1024), GetOptimalSampling(),
        AdjustMaxTokensForComplexity()
    - Status: **Archived, but server.go still tries to call these
        functions (broken references)**

**Problem**: Code won't compile. `pkg/orchestrator/server.go` line 653
calls `ClassifyQuery()` which doesn't exist in active codebase.

**Solution**: Create unified `QueryMetadata` system that merges both
approaches into single coherent architecture.

------------------------------------------------------------------------

# # Current State Analysis

# ## 1. QueryComplexity (Active System)

**File**: `pkg/orchestrator/query_complexity.go` (342 lines)

**Purpose**: Determines worker tier for cascade routing based on
FrugalGPT research.

**Core Components**:

``` go
type QueryComplexity int

const (
    ComplexitySimple  QueryComplexity = iota  // FAQ, lookups (<50 tokens expected)
    ComplexityMedium                          // RAG, summaries (50-200 tokens)
    ComplexityComplex                         // Generation, reasoning (>200 tokens)
)

// Methods:
func (c QueryComplexity) String() string
func (c QueryComplexity) WorkerTier() string              // Returns "micro"/"small"/"big"
func (c QueryComplexity) ConfidenceThreshold() float64    // Returns 0.7/0.75/0.85
func (c QueryComplexity) TimeoutSeconds() int             // Returns 15/30/60
func evaluateQueryComplexity(query string, contextCount int) QueryComplexity
```

**Strengths**: - ✅ Well-integrated into cascade routing - ✅ Used
throughout `worker_cascade.go` - ✅ Confidence thresholds calibrated
(0.7/0.75/0.85) - ✅ Pattern matching for simple queries (FAQ,
single-fact) - ✅ Math detection (using `pkg/queryanalysis`) - ✅ Token
count estimation - ✅ Multilingual support (English, German, French,
Chinese)

**Weaknesses**: - ❌ No MaxTokens recommendations - ❌ No sampling
parameter guidance - ❌ No query type classification (math vs factual vs
creative) - ❌ No keyword intelligence ("explain" → 2x tokens) - ❌
Doesn't distinguish between "What is X?" (50 tokens) vs "Explain X"
(1024 tokens)

**Integration Points**:

``` go
// server.go line 750-755
complexity := evaluateQueryComplexity(rawQuery, contextCount)
logging.Logger.Sugar().Infow("[QUERY_COMPLEXITY]",
    "session_id", sessionID,
    "complexity", complexity.String(),
    "worker_tier", complexity.WorkerTier(),
    "confidence_threshold", complexity.ConfidenceThreshold(),
)

// worker_cascade.go line 60
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    sessionID string,
    jobID string,
    preparedQuery string,
    promptText string,
    complexity QueryComplexity,  // ← Uses QueryComplexity directly
    backend string,
    clientID string,
    adapters []string,
    advice *workerutil.LatentAdvice,
    hints *CascadeHints,
    queryType string,              // ← But also needs queryType (BROKEN!)
    systemPromptSuffix string,
    maxTokens int,
    samplingParams SamplingParams,
) (*CascadeResult, error)
```

**Current Call Site** (server.go):

``` go
cascadeRes, err := s.executeWorkerCascade(
    ctx,
    sessionID,
    jobID,
    preparedQuery,
    promptText,
    complexity,          // ← From evaluateQueryComplexity()
    backend,
    clientID,
    adapters,
    latentAdvice,
    hints,
    queryType.String(),  // ← BROKEN! queryType doesn't exist
    systemPromptSuffix,  // ← BROKEN! From archived file
    maxTokens,           // ← BROKEN! From archived file
    samplingParams,      // ← BROKEN! From archived file
)
```

------------------------------------------------------------------------

# ## 2. QueryType (Archived System)

**File**: `docs/archive/query_classifier.go` (783 lines)

**Purpose**: Task-specific optimization with MaxTokens and sampling
parameters.

**Core Components**:

``` go
type QueryType int

const (
    QueryTypeMath       QueryType = iota  // 7 tokens, temp=0.0 (greedy)
    QueryTypeCode                         // 256 tokens, temp=0.0
    QueryTypeFactual                      // 50 tokens, temp=0.2
    QueryTypeDefinition                   // 512 tokens, temp=0.4
    QueryTypeReasoning                    // 768 tokens, temp=0.6
    QueryTypeCreative                     // 1024 tokens, temp=0.9
)

type SamplingParams struct {
    Temperature      float32
    MinP             float32
    TopK             int
    TopP             float32
    RepeatPenalty    float32
    FrequencyPenalty float32
    PresencePenalty  float32
    MaxTokens        int
}

// Methods:
func (qt QueryType) String() string
func (qt QueryType) GetSystemPromptSuffix() string
func (qt QueryType) GetMaxTokens() int
func (qt QueryType) GetOptimalSampling() SamplingParams
func ClassifyQuery(query string) QueryType
func AdjustMaxTokensForComplexity(query string, baseMaxTokens int) int
```

**MaxTokens Recommendations** (Research-Backed):

``` go
QueryTypeMath:       7 tokens   (e.g., "42" or "Paris")
QueryTypeCode:       256 tokens (code snippets)
QueryTypeFactual:    50 tokens  (1-2 sentences)
QueryTypeDefinition: 512 tokens (2-4 paragraphs) ← This fixes truncation!
QueryTypeReasoning:  768 tokens (step-by-step)
QueryTypeCreative:   1024 tokens (narrative)
```

**Keyword Intelligence** (AdjustMaxTokensForComplexity):

``` go
"comprehensive/detailed/thorough" → 4x multiplier (512 → 2048)
"explain/describe/elaborate"      → 2x multiplier (512 → 1024)
"brief/quick/summarize"           → 0.5x multiplier (512 → 256)
```

**Sampling Parameter Guidance**:

``` go
Math:       temp=0.0, greedy (deterministic)
Code:       temp=0.0, greedy
Factual:    temp=0.2, MinP=0.1 (low randomness)
Definition: temp=0.4, MinP=0.05 (balanced)
Reasoning:  temp=0.6, MinP=0.03 (exploration)
Creative:   temp=0.9, MinP=0.01 (high diversity)
```

**Strengths**: - ✅ Comprehensive MaxTokens logic (fixes truncation) -
✅ Research-backed sampling parameters (llama.cpp docs, Wei et
al. NeurIPS 2022) - ✅ Keyword intelligence (explain, comprehensive,
briefly) - ✅ Task-specific system prompts - ✅ MinP sampling (superior
to TopP/TopK)

**Weaknesses**: - ❌ Archived (not in active codebase!) - ❌ No
integration with worker cascade - ❌ No confidence threshold logic - ❌
Doesn't map to worker tiers - ❌ No timeout recommendations

**Broken References** (server.go line 653-664):

``` go
// Phase 1: Query Classification
phase1Start := time.Now()
queryType := ClassifyQuery(rawQuery)              // ❌ DOESN'T EXIST
samplingParams := queryType.GetOptimalSampling()  // ❌ BREAKS
systemPromptSuffix := queryType.GetSystemPromptSuffix() // ❌ BREAKS
maxTokens := samplingParams.MaxTokens
if maxTokens == 0 {
    maxTokens = queryType.GetMaxTokens()          // ❌ BREAKS
}

// Phase 1.5: Adjust MaxTokens based on query complexity keywords
baseMaxTokens := maxTokens
maxTokens = AdjustMaxTokensForComplexity(rawQuery, maxTokens) // ❌ DOESN'T EXIST
```

------------------------------------------------------------------------

# ## 3. CLI Integration Status

**File**: `cmd/fluxibri/commands/ask.go`

**Current Implementation**:

``` go
// Lines 87-88: New variables
var askMaxTokens int
var askMode string

// Lines 457-458: Flag definitions
flagSet.IntVar(&askMaxTokens, "max-tokens", 0, "Maximum tokens (overrides auto-detection)")
flagSet.StringVar(&askMode, "mode", "auto", "Generation mode: fast/auto/comprehensive/expert")

// Lines 264-267: Wire to gRPC request
req := &pb.QueryRequest{QueryText: question}
if askMaxTokens > 0 {
    req.MaxTokens = int32(askMaxTokens)
}
if askMode != "" && askMode != "auto" {
    req.Mode = askMode
}
```

**Status**: ✅ Flags defined and wired to protobuf (ready to use)

------------------------------------------------------------------------

# ## 4. Protobuf Updates

**File**: `proto/fluxibri/orchestrator/grpc_api.proto`

**Current State**:

``` protobuf
message QueryRequest {
    string query_text = 1;
    string session_id = 2;
    int32 top_k = 3;
    int32 max_tokens = 4;    // ✅ NEW: Client override
    string mode = 5;          // ✅ NEW: fast/auto/comprehensive/expert
}
```

**Status**: ✅ Compiled and ready (generated `grpc_api.pb.go`)

------------------------------------------------------------------------

# ## 5. Mode Preset Logic

**File**: `pkg/orchestrator/server.go` (lines 667-708)

**Current Implementation**:

``` go
clientMaxTokens := int(req.GetMaxTokens())
clientMode := strings.ToLower(strings.TrimSpace(req.GetMode()))

if clientMaxTokens > 0 {
    // Explicit MaxTokens override from --max-tokens flag
    maxTokens = clientMaxTokens
} else if clientMode != "" && clientMode != "auto" {
    // Mode-based presets (--mode fast|comprehensive|expert)
    switch clientMode {
    case "fast":
        maxTokens = 150
        samplingParams.Temperature = 0.2
    case "comprehensive":
        maxTokens = 1024
        samplingParams.Temperature = 0.5
    case "expert":
        maxTokens = 2048
        samplingParams.Temperature = 0.6
        // TODO: Enable web research and CoT steering
    default:
        logging.Logger.Sugar().Warnw("Unknown mode", "requested_mode", clientMode)
    }
}
```

**Status**: ⚠️ Partially implemented (works when QueryType exists, but
fails to compile)

------------------------------------------------------------------------

# # Target State - Unified QueryMetadata

# ## Proposed Architecture

**New File**: `pkg/orchestrator/query_metadata.go`

**Core Components**:

``` go
// QueryMetadata contains COMPLETE query analysis metadata for routing AND generation
type QueryMetadata struct {
    // Query Classification (from QueryType)
    Type QueryType  // Math/Code/Factual/Definition/Reasoning/Creative

    // Complexity Analysis (from QueryComplexity)
    Complexity QueryComplexity  // Simple/Medium/Complex

    // Routing Parameters
    WorkerTier           string   // "micro"/"small"/"big"
    ConfidenceThreshold  float64  // 0.7/0.75/0.85
    TimeoutSeconds       int      // 15/30/60

    // Generation Parameters
    MaxTokens           int      // 7-4096 tokens (task-appropriate)
    Temperature         float32  // 0.0-0.9 (task-specific)
    MinP                float32  // Min-P sampling threshold
    TopK                int      // Top-K (disabled when MinP active)
    TopP                float32  // Top-P (disabled when MinP active)
    RepeatPenalty       float32  // Repetition penalty
    FrequencyPenalty    float32  // Frequency penalty
    PresencePenalty     float32  // Presence penalty

    // Task-Specific Configuration
    SystemPromptSuffix  string   // Task-specific instruction
    ShouldUseCoT        bool     // Enable Chain-of-Thought
    ShouldUseWebResearch bool    // Enable web research (future)

    // Metadata
    KeywordMultiplier   float64  // Detected keyword multiplier (explain=2x, comprehensive=4x)
    DetectedKeywords    []string // Matched keywords
}

// AnalyzeQuery is the SINGLE ENTRY POINT for query analysis
// Returns complete metadata for routing AND generation
func AnalyzeQuery(query string, contextCount int) QueryMetadata {
    // Step 1: Classify query type (Math/Code/Factual/Definition/Reasoning/Creative)
    queryType := classifyQueryType(query)

    // Step 2: Evaluate complexity (Simple/Medium/Complex)
    complexity := evaluateQueryComplexityInternal(query, contextCount)

    // Step 3: Get base sampling parameters
    samplingParams := queryType.GetOptimalSampling()

    // Step 4: Adjust MaxTokens for keywords (explain/comprehensive/briefly)
    baseMaxTokens := samplingParams.MaxTokens
    adjustedMaxTokens, multiplier, keywords := adjustMaxTokensWithKeywords(query, baseMaxTokens)

    // Step 5: Map to worker tier
    workerTier := complexity.WorkerTier()

    // Step 6: Assemble complete metadata
    return QueryMetadata{
        Type:                 queryType,
        Complexity:           complexity,
        WorkerTier:           workerTier,
        ConfidenceThreshold:  complexity.ConfidenceThreshold(),
        TimeoutSeconds:       complexity.TimeoutSeconds(),
        MaxTokens:            adjustedMaxTokens,
        Temperature:          samplingParams.Temperature,
        MinP:                 samplingParams.MinP,
        // ... (all sampling params)
        SystemPromptSuffix:   queryType.GetSystemPromptSuffix(),
        ShouldUseCoT:         queryType == QueryTypeReasoning,
        KeywordMultiplier:    multiplier,
        DetectedKeywords:     keywords,
    }
}

// Client override methods
func (m QueryMetadata) WithMaxTokens(tokens int) QueryMetadata {
    m.MaxTokens = tokens
    return m
}

func (m QueryMetadata) WithFastPreset() QueryMetadata {
    m.MaxTokens = 150
    m.Temperature = 0.2
    return m
}

func (m QueryMetadata) WithComprehensivePreset() QueryMetadata {
    m.MaxTokens = 1024
    m.Temperature = 0.5
    return m
}

func (m QueryMetadata) WithExpertPreset() QueryMetadata {
    m.MaxTokens = 2048
    m.Temperature = 0.6
    m.ShouldUseCoT = true
    m.ShouldUseWebResearch = true
    return m
}

// Convert to SamplingParams for llama.cpp workers
func (m QueryMetadata) ToSamplingParams() SamplingParams {
    return SamplingParams{
        Temperature:      m.Temperature,
        MinP:             m.MinP,
        TopK:             m.TopK,
        TopP:             m.TopP,
        RepeatPenalty:    m.RepeatPenalty,
        FrequencyPenalty: m.FrequencyPenalty,
        PresencePenalty:  m.PresencePenalty,
        MaxTokens:        m.MaxTokens,
    }
}
```

------------------------------------------------------------------------

# # Integration Changes Required

# ## 1. server.go Ask() Method

**Before** (BROKEN):

``` go
// Phase 1: Query Classification
queryType := ClassifyQuery(rawQuery)  // ❌ DOESN'T EXIST
samplingParams := queryType.GetOptimalSampling()  // ❌ BREAKS
systemPromptSuffix := queryType.GetSystemPromptSuffix()  // ❌ BREAKS
maxTokens := queryType.GetMaxTokens()  // ❌ BREAKS
maxTokens = AdjustMaxTokensForComplexity(rawQuery, maxTokens)  // ❌ DOESN'T EXIST

// Phase 2: Complexity evaluation
complexity := evaluateQueryComplexity(rawQuery, contextCount)

// Phase 3: Client overrides
if clientMaxTokens > 0 {
    maxTokens = clientMaxTokens
} else if clientMode == "fast" {
    maxTokens = 150
    samplingParams.Temperature = 0.2
}

// Phase 4: Execute cascade
cascadeRes, err := s.executeWorkerCascade(
    ctx, sessionID, jobID, preparedQuery, promptText,
    complexity,          // ← Partial metadata
    backend, clientID, adapters,
    latentAdvice, hints,
    queryType.String(),  // ← BROKEN!
    systemPromptSuffix,  // ← BROKEN!
    maxTokens,           // ← Scattered logic
    samplingParams,      // ← Scattered logic
)
```

**After** (UNIFIED):

``` go
// Phase 1: Single analysis call returns EVERYTHING
metadata := AnalyzeQuery(rawQuery, contextCount)

// Phase 2: Apply client overrides
clientMaxTokens := int(req.GetMaxTokens())
clientMode := strings.ToLower(strings.TrimSpace(req.GetMode()))

if clientMaxTokens > 0 {
    metadata = metadata.WithMaxTokens(clientMaxTokens)
} else if clientMode != "" && clientMode != "auto" {
    switch clientMode {
    case "fast":
        metadata = metadata.WithFastPreset()
    case "comprehensive":
        metadata = metadata.WithComprehensivePreset()
    case "expert":
        metadata = metadata.WithExpertPreset()
    }
}

logging.Logger.Sugar().Infow("[QUERY_ANALYSIS] Complete metadata",
    "session_id", sessionID,
    "query_type", metadata.Type.String(),
    "complexity", metadata.Complexity.String(),
    "worker_tier", metadata.WorkerTier,
    "max_tokens", metadata.MaxTokens,
    "temperature", metadata.Temperature,
    "keyword_multiplier", metadata.KeywordMultiplier,
    "detected_keywords", metadata.DetectedKeywords,
)

// Phase 3: Execute cascade with complete metadata
cascadeRes, err := s.executeWorkerCascade(
    ctx, sessionID, jobID, preparedQuery, promptText,
    metadata,  // ← Single parameter with everything!
    backend, clientID, adapters,
    latentAdvice, hints,
)
```

**Benefits**: - ✅ Single function call replaces 5+ broken calls - ✅
Complete metadata in one place - ✅ Type-safe (no scattered
strings/ints) - ✅ Easy to log and debug - ✅ Client overrides apply
atomically

------------------------------------------------------------------------

# ## 2. worker_cascade.go Signature Simplification

**Before** (14 parameters):

``` go
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    sessionID string,
    jobID string,
    preparedQuery string,
    promptText string,
    complexity QueryComplexity,  // ← Partial metadata
    backend string,
    clientID string,
    adapters []string,
    advice *workerutil.LatentAdvice,
    hints *CascadeHints,
    queryType string,              // ← Broken string
    systemPromptSuffix string,     // ← Separate param
    maxTokens int,                 // ← Separate param
    samplingParams SamplingParams, // ← Separate param
) (*CascadeResult, error)
```

**After** (8 parameters):

``` go
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    sessionID string,
    jobID string,
    preparedQuery string,
    promptText string,
    metadata QueryMetadata,  // ← Everything in one!
    backend string,
    clientID string,
    adapters []string,
    advice *workerutil.LatentAdvice,
    hints *CascadeHints,
) (*CascadeResult, error) {
    // Use metadata fields directly
    currentTier := metadata.WorkerTier
    confidenceThreshold := metadata.ConfidenceThreshold
    maxTokens := metadata.MaxTokens
    samplingParams := metadata.ToSamplingParams()
    systemPromptSuffix := metadata.SystemPromptSuffix

    // ... cascade logic unchanged
}
```

**Benefits**: - ✅ 14 params → 8 params (43% reduction) - ✅ Single
source of truth - ✅ No parameter confusion - ✅ Easier to extend (add
fields to QueryMetadata, not function signature)

------------------------------------------------------------------------

# ## 3. CLI Flag Wiring

**Current** (ask.go line 264-267):

``` go
req := &pb.QueryRequest{QueryText: question}
if askMaxTokens > 0 {
    req.MaxTokens = int32(askMaxTokens)
}
if askMode != "" && askMode != "auto" {
    req.Mode = askMode
}
```

**Status**: ✅ Already correct! No changes needed.

Orchestrator receives these values via protobuf and applies them in
Phase 2 (client overrides).

------------------------------------------------------------------------

# # Migration Path

# ## Step 1: Create QueryMetadata Core (Day 1)

**Files to Create**: 1. `pkg/orchestrator/query_metadata.go` (main
implementation) - QueryMetadata struct - AnalyzeQuery() function -
classifyQueryType() (from archived ClassifyQuery) -
adjustMaxTokensWithKeywords() (from archived
AdjustMaxTokensForComplexity) - Client override methods (WithMaxTokens,
WithFastPreset, etc.)

2.  `pkg/orchestrator/query_metadata_test.go`
    - TestAnalyzeQuery (all 6 types)
    - TestKeywordAdjustments (explain/comprehensive/briefly)
    - TestModePresets (fast/auto/comprehensive/expert)
    - TestClientOverrides

**Estimated Time**: 4-6 hours

------------------------------------------------------------------------

# ## Step 2: Integrate into Orchestrator (Day 2)

**File**: `pkg/orchestrator/server.go`

**Changes**: 1. Replace lines 653-708 (broken Phase 1-1.6) with:
`go    metadata := AnalyzeQuery(rawQuery, contextCount)`

2.  Apply client overrides (lines 667-708 → simplified):

    ``` go
    if clientMaxTokens > 0 {
        metadata = metadata.WithMaxTokens(clientMaxTokens)
    } else if clientMode == "fast" {
        metadata = metadata.WithFastPreset()
    } else if clientMode == "comprehensive" {
        metadata = metadata.WithComprehensivePreset()
    } else if clientMode == "expert" {
        metadata = metadata.WithExpertPreset()
    }
    ```

3.  Update executeWorkerCascade() call (line 828):

    ``` go
    cascadeRes, err := s.executeWorkerCascade(
        ctx, sessionID, jobID, preparedQuery, promptText,
        metadata,  // ← Single parameter
        backend, clientID, adapters,
        latentAdvice, hints,
    )
    ```

**Estimated Time**: 2-3 hours

------------------------------------------------------------------------

# ## Step 3: Refactor Worker Cascade (Day 2-3)

**File**: `pkg/orchestrator/worker_cascade.go`

**Changes**: 1. Update function signature (line 60):
`go    func (s *Server) executeWorkerCascade(        ctx context.Context,        sessionID string,        jobID string,        preparedQuery string,        promptText string,        metadata QueryMetadata,  // ← Replaces 6 params        backend string,        clientID string,        adapters []string,        advice *workerutil.LatentAdvice,        hints *CascadeHints,    ) (*CascadeResult, error)`

2.  Extract values from metadata (line 75):

    ``` go
    currentTier := metadata.WorkerTier
    confidenceThreshold := metadata.ConfidenceThreshold
    maxTokens := metadata.MaxTokens
    samplingParams := metadata.ToSamplingParams()
    systemPromptSuffix := metadata.SystemPromptSuffix
    ```

3.  Update all call sites (2 locations in server.go)

**Estimated Time**: 3-4 hours

------------------------------------------------------------------------

# ## Step 4: Testing & Validation (Day 3-4)

**Unit Tests**: 1. `pkg/orchestrator/query_metadata_test.go` (80%+
coverage) 2. Update existing tests for new function signatures

**Integration Tests**: 1. Rebuild with `./scripts/quickstart.sh` 2. Test
queries: - `./fluxibri ask "What is quantum physics?"` → 512 tokens (no
truncation) - `./fluxibri ask "Explain quantum physics"` → 1024 tokens
(2x keyword) -
`./fluxibri ask "Comprehensive explanation of quantum physics"` → 2048
tokens (4x) - `./fluxibri ask "Briefly explain quantum physics"` → 256
tokens (0.5x) - `./fluxibri ask "2+2" --mode fast` → 150 tokens,
temp=0.2 - `./fluxibri ask "What is AI?" --mode comprehensive` → 1024
tokens - `./fluxibri ask "How does a car engine work?" --mode expert` →
2048 tokens - `./fluxibri ask "Explain relativity" --max-tokens 3000` →
3000 tokens (override)

**Estimated Time**: 4-6 hours

------------------------------------------------------------------------

# # Breaking Changes Analysis

**Potential Breaking Changes**: 1. ❌ **NONE** - All changes are
internal to orchestrator package 2. ✅ CLI flags (`--max-tokens`,
`--mode`) are additive (backward compatible) 3. ✅ Protobuf changes are
additive (existing clients still work) 4. ✅ Redis pub/sub streaming
unchanged 5. ✅ Worker gRPC interface unchanged

**Backward Compatibility**: - ✅ Existing queries without flags work
exactly as before (auto mode) - ✅ Confidence thresholds unchanged
(0.7/0.75/0.85) - ✅ Worker tiers unchanged (micro/small/big) - ✅
Cascade routing logic unchanged - ✅ Only improvement: Better MaxTokens
(512 instead of 150 for definitions)

------------------------------------------------------------------------

# # Risk Assessment

**Technical Risks**: 🟢 LOW - Well-defined scope (single package) - No
external API changes - Backward compatible - Comprehensive test coverage

**Implementation Risks**: 🟢 LOW - Clear migration path - Incremental
changes - Rollback strategy: Keep archived file as reference

**Testing Risks**: 🟢 LOW - Easy to validate (end-to-end test queries) -
Observable behavior (logs show metadata) - Performance unchanged (same
cascade logic)

------------------------------------------------------------------------

# # Success Criteria

**Functional**: - ✅ Code compiles (no undefined references) - ✅
Definition queries return 512 tokens (not 150) - ✅ Keyword intelligence
works (explain → 2x, comprehensive → 4x) - ✅ Mode presets work
(fast/comprehensive/expert) - ✅ Client overrides work (--max-tokens,
--mode) - ✅ No truncation for "What is quantum physics?"

**Technical**: - ✅ 80%+ test coverage for query_metadata.go - ✅ All
existing tests pass - ✅ Worker cascade accepts QueryMetadata
parameter - ✅ Logs show complete metadata in one place

**Quality**: - ✅ DRY: Single AnalyzeQuery() function - ✅ Type-safe: No
scattered strings/ints - ✅ Maintainable: Easy to add new query types -
✅ Documented: Comprehensive code comments

------------------------------------------------------------------------

# # Next Steps

1.  ✅ **Decision Approved**: Option A (Unified QueryMetadata)
2.  🔄 **Create UX Flow Documentation**: User-facing behavior
    specifications
3.  🔄 **Create Implementation Plan**: Step-by-step code changes with
    examples
4.  ⏳ **Implement QueryMetadata Core**: Create
    pkg/orchestrator/query_metadata.go
5.  ⏳ **Integrate into Orchestrator**: Fix broken server.go references
6.  ⏳ **Refactor Worker Cascade**: Simplify function signature
7.  ⏳ **Test & Validate**: End-to-end testing, no truncation

**Estimated Timeline**: 3-4 days (6-8 hours per day)

**First Task**: Document UX flows from user perspective → Then implement
