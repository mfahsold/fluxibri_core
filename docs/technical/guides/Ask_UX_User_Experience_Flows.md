---
title: "Ask Command UX - User Experience Flows"

summary: Quick reference for the two-stage retrieval workflow with user consentsummary: User-facing behavior specifications for intelligent query handling

updated: 2025-10-20updated: 2025-10-20

------



# Interactive Web Research UX - Executive Summary# Ask Command UX - User Experience Flows



## What Changed?**Focus**: End-user experience, not implementation details

**Audience**: Product owners, UX reviewers, testers

**Before (v1.0 - Automatic):****Purpose**: Define WHAT users experience, not HOW it's implemented

```

User Query → Warp-Core → Auto Web Research (if coverage <75%) → Answer---

```

❌ User has no visibility into local vs web sources  ## Core UX Principles

❌ Web requests happen automatically (privacy concern)  

❌ Can't work offline if web research fails1. **Intelligent by Default**: Users don't need to configure anything for good results

2. **Transparent**: Users can see WHY the system made choices (via --verbose)

**After (v1.1 - Interactive):**3. **Controllable**: Power users can override defaults with flags

```4. **Predictable**: Same query returns consistent behavior

User Query → Warp-Core → Preview Answer + Coverage Report5. **Progressive Enhancement**: Simple queries are fast, complex queries get more resources

                                    ↓6. **Privacy-First**: Users control when external data is fetched (v1.1+)

                          User Decision (y/n)

                                    ↓---

                    [y] → Web Research → Enhanced Answer

                    [n] → Final Answer (local only)## User Flow 1: Simple Query (No Flags)

```

✅ User sees local knowledge first  ### Scenario: New user asks a definition question

✅ Explicit consent for web requests (privacy-first)  

✅ Works offline (local-only mode)  **User Action**:

✅ Clear source attribution (LOCAL vs WEB)```bash

./fluxibri ask "What is quantum physics?"

---```



## User Experience**Expected Behavior**:

1. System analyzes query:

### Example 1: High Local Coverage (user declines web)   - Detects: QueryTypeDefinition (concept explanation)

   - Complexity: Medium (multi-sentence explanation needed)

```bash   - Worker tier: "small" (balanced model)

$ ./fluxibri ask "What is a poem?"   - MaxTokens: **512** (not 150!) - enough for 2-4 paragraphs

   - Temperature: 0.4 (balanced clarity/creativity)

📚 Local Knowledge Base

=======================2. System routes to appropriate worker:

Found 3 documents:   - Starts with "small" tier worker

  1. poetry_basics.pdf (confidence: 0.82)   - Confidence threshold: 0.75

  2. literary_forms.txt (confidence: 0.67)   - If confidence < 0.75 → escalates to "big" tier

  3. creative_writing_guide.md (confidence: 0.54)

3. User sees:

Coverage: 72% (moderate)   ```

   Quantum physics is the branch of physics that deals with the behavior 

🤖 Quick Answer (from local docs):   of matter and energy at the atomic and subatomic scale. Unlike classical 

A poem is a piece of writing that uses language in creative ways to express    physics, which describes the macroscopic world, quantum physics reveals 

ideas, emotions, or experiences. It often employs figurative language like    that particles can exist in superposition (multiple states simultaneously) 

metaphors and similes. Our local documents cover basic definitions, but lack    and exhibit wave-particle duality.

examples of modern poetry forms.   

   Key principles include Heisenberg's uncertainty principle, wave function 

🌐 Web research could enhance this answer with:   collapse, and quantum entanglement. These phenomena have led to 

  • Modern poetry examples (2020-2025)   revolutionary technologies like semiconductors, lasers, and quantum 

  • Academic definitions from authoritative sources   computing.

   

Perform web research? (y/n): n   [Streaming completes naturally - NO TRUNCATION]

   ```

✓ Final Answer (local sources only)

[Full 512-token answer from local docs]**Success Criteria**:

- ✅ Answer is **complete** (not cut off at 150 tokens)

📚 Sources:- ✅ Answer is **appropriate length** (2-4 paragraphs, ~384 words)

[LOCAL] poetry_basics.pdf: Section 2.1- ✅ Answer is **coherent** (not truncated mid-sentence)

[LOCAL] literary_forms.txt: Chapter 4- ✅ Response time < 30 seconds (medium complexity tier)

- ✅ User didn't need to configure anything

⏱️  Response time: 5.2s (no network requests)

```**Current Bug** (Before Fix):

- ❌ Answer truncates at 150 tokens: "...deals with the behavior of matter and energy at the macroscop" [END]

### Example 2: Low Local Coverage (user approves web)- ❌ User frustrated: "Why did it stop?"

- ❌ User must manually retry with `--max-tokens 2000` flag

```bash

$ ./fluxibri ask "What happened in AI research this week?"---



📚 Local Knowledge Base## User Flow 2: Keyword Intelligence (Automatic Scaling)

=======================

Found 1 document:### Scenario 2a: User asks for BRIEF answer

  1. ai_trends_2023.pdf (confidence: 0.38)

**User Action**:

Coverage: 18% (minimal)```bash

  ⚠️ Limited local coverage - knowledge base may be outdated./fluxibri ask "Briefly explain quantum physics"

```

🤖 Quick Answer (from local docs):

Our local knowledge base has outdated information from 2023. Current **Expected Behavior**:

week's developments are not available locally.1. System detects keyword "briefly":

   - Base MaxTokens: 512 (QueryTypeDefinition)

🌐 Web research could enhance this answer with:   - Keyword multiplier: 0.5x (brevity requested)

  • Recent AI research papers (2025)   - **Final MaxTokens: 256** (concise answer)

  • Latest industry announcements   - Temperature: 0.4

  • Breaking news from AI labs

2. User sees:

⚡ Recommendation: Web research is highly recommended   ```

   Quantum physics studies atomic/subatomic behavior where particles 

Perform web research? (y/n): y   exhibit wave-particle duality and superposition. Key concepts: 

   uncertainty principle, entanglement, wave function collapse. 

🔍 Searching web sources...   Applications: semiconductors, lasers, quantum computing.

✓ SearxNG: 6 results   ```

✓ Brave API: 4 results

**Success Criteria**:

🤖 Enhanced Answer (local + web):- ✅ Answer is **concise** (~192 words, not 384)

This week in AI research:- ✅ Answer is **complete** (covers key points)

1. OpenAI GPT-5 Preview (Oct 18)- ✅ Faster response time (<15 seconds, less generation needed)

2. DeepMind AlphaFold 3 (Oct 17)

3. Meta Llama 3.3 (Oct 19)---

[... detailed synthesis ...]

### Scenario 2b: User asks for EXPLANATION

📚 Sources:

[LOCAL] ai_trends_2023.pdf: Historical context**User Action**:

[WEB] TechCrunch - "OpenAI GPT-5 Preview"```bash

[WEB] Nature - "AlphaFold 3 Breakthrough"./fluxibri ask "Explain quantum physics"

[... 8 more web sources ...]```



⏱️  Response time: 14.2s (web research included)**Expected Behavior**:

```1. System detects keyword "explain":

   - Base MaxTokens: 512 (QueryTypeDefinition)

---   - Keyword multiplier: 2x (explanation depth requested)

   - **Final MaxTokens: 1024** (detailed explanation)

## Configuration   - Temperature: 0.4



### Enable Interactive Mode2. User sees:

   ```

**In `.env.local` (recommended for local dev):**   Quantum physics is the fundamental theory describing nature at the 

```bash   smallest scales. Let me break this down:

WEB_RESEARCH_INTERACTIVE=1          # Enable two-stage consent flow   

WEB_RESEARCH_PREVIEW_TIMEOUT=10s    # How long to wait for user input   **Wave-Particle Duality**: Particles like electrons behave as both 

```   waves and particles depending on how we observe them. The famous 

   double-slit experiment demonstrates this paradox...

### CLI Flags   

   **Superposition**: Particles can exist in multiple states simultaneously 

```bash   until measured. Schrödinger's cat thought experiment illustrates...

# Interactive mode (default after v1.1 config change)   

./fluxibri ask "query"   **Entanglement**: Particles can be correlated such that measuring one 

   instantly affects the other, regardless of distance...

# Skip prompt - automatic web research (backward compatible)   

./fluxibri ask "query" --auto-web   **Uncertainty Principle**: Heisenberg showed we cannot simultaneously 

   know a particle's exact position and momentum...

# Disable web research entirely   

./fluxibri ask "query" --no-web   **Applications**: These principles enable modern technologies including 

```   semiconductors (computers), lasers, MRI machines, and emerging quantum 

   computers that promise revolutionary computational power...

### Non-Interactive Environments (CI/CD)   

   [~768 words, comprehensive but not exhaustive]

```bash   ```

# In CI/CD pipelines, use --auto-web to skip prompts

./fluxibri ask "generate report" --auto-web**Success Criteria**:

- ✅ Answer is **detailed** (5-7 paragraphs)

# Or set environment variable- ✅ Answer includes **examples** (double-slit, Schrödinger's cat)

export WEB_RESEARCH_AUTO_APPROVE=1- ✅ Answer covers **applications** (real-world relevance)

./fluxibri ask "generate report"- ✅ Still completes (doesn't truncate at 512 tokens)

```

---

---

### Scenario 2c: User asks for COMPREHENSIVE answer

## Implementation Status

**User Action**:

### ✅ Completed (v1.0)```bash

- Warp-Core retrieval (533 segments, 4-7ms latency)./fluxibri ask "Comprehensive explanation of quantum physics"

- Web Research service (SearxNG + Brave)```

- Automatic coverage-based triggering

- Source attribution in answers**Expected Behavior**:

1. System detects keyword "comprehensive":

### 🚧 In Progress (v1.1)   - Base MaxTokens: 512 (QueryTypeDefinition)

- **Preview Builder** (`pkg/orchestrator/preview.go` - NEW)   - Keyword multiplier: 4x (maximum depth requested)

  - Generates quick answers from local docs only   - **Final MaxTokens: 2048** (extensive explanation)

  - Analyzes web research opportunities   - Temperature: 0.5 (slightly more creative for long-form)

  - Builds coverage reports

2. User sees:

- **Two-Stage Orchestrator Flow** (`pkg/orchestrator/server.go` - MODIFIED)   ```

  - Stage 1: Return preview + coverage   [1536-word comprehensive explanation covering:]

  - Wait for user decision   

  - Stage 2: Optional web research + final answer   1. Historical Development (Planck, Einstein, Bohr, Heisenberg)

   2. Core Principles (wave-particle duality, superposition, entanglement)

- **Interactive CLI Prompts** (`cmd/fluxibri/commands/ask.go` - MODIFIED)   3. Mathematical Framework (wave functions, Schrödinger equation)

  - Display preview with formatting   4. Experimental Evidence (double-slit, quantum eraser, Bell tests)

  - Prompt user (y/n) with 10-second timeout   5. Interpretations (Copenhagen, Many-Worlds, Pilot Wave)

  - Handle two-stage response flow   6. Applications (semiconductors, lasers, MRI, atomic clocks)

   7. Quantum Computing (qubits, gates, algorithms)

- **gRPC Protocol Extension** (`proto/fluxibri/orchestrator/grpc_api.proto` - EXTENDED)   8. Open Questions (measurement problem, quantum gravity)

  - New messages: `PreviewResponse`, `UserDecision`   

  - New RPC: `ConfirmWebResearch`   [Full comprehensive answer, NOT truncated]

   ```

### ⏳ Pending (v1.1)

- Testing (4 test cases: high coverage, low coverage, timeout, non-interactive)**Success Criteria**:

- Documentation updates (user guide, architecture docs)- ✅ Answer is **comprehensive** (8+ sections, ~1536 words)

- Beta testing with internal users- ✅ Answer includes **historical context**

- Performance benchmarking (latency, approval rates)- ✅ Answer covers **interpretations** (philosophical depth)

- ✅ Answer discusses **current research** (quantum computing)

---- ✅ No truncation (uses full 2048 token budget)



## Timeline---



- **Week 1 (Oct 21-25)**: Development (core architecture + CLI integration)## User Flow 3: Mode Presets (Power User Control)

- **Week 2 (Oct 28-Nov 1)**: Beta testing (internal dogfooding)

- **Week 3 (Nov 4-8)**: Release preparation (docs, demos, changelog)### Scenario 3a: Fast Mode (Speed Over Detail)

- **Week 4 (Nov 11-15)**: v1.1 release + public announcement

**User Action**:

**Estimated Effort:** 3-5 days development + 4 weeks total to release```bash

./fluxibri ask "What is quantum physics?" --mode fast

---```



## Success Metrics**Expected Behavior**:

1. System applies "fast" preset:

### User Experience (Target)   - MaxTokens: 150 (brief answer)

- **Preview Quality**: >80% users rate preview as "helpful"   - Temperature: 0.2 (low randomness, faster generation)

- **Decision Speed**: <5 seconds average time to y/n   - Worker tier: "micro" (fastest model)

- **Approval Rate**: 30-50% users approve web research (sweet spot)   - Confidence threshold: 0.7 (lower bar, fewer escalations)

- **Timeout Rate**: <10% queries timeout without decision

- **Satisfaction**: >8/10 rating for transparency2. User sees:

   ```

### System Performance   Quantum physics is the study of atomic and subatomic particles. 

- **Preview Latency**: <2 seconds to display preview   It reveals phenomena like superposition, wave-particle duality, 

- **Total Latency**: <15 seconds (preview + web + answer)   and entanglement. Applications include semiconductors and quantum 

- **Error Rate**: <1% preview generation failures   computing.

- **Web Success**: >90% approved web requests succeed   ```

- **Backward Compat**: Zero regressions in `--auto-web` mode

**Success Criteria**:

### Privacy & Trust- ✅ Answer is **concise** (1-2 sentences, ~112 words)

- **Zero Leaks**: No web requests without explicit consent- ✅ Response time **< 10 seconds** (fast tier)

- **Attribution Accuracy**: 100% sources correctly labeled LOCAL vs WEB- ✅ Answer is **accurate** (not dumbed down, just brief)

- **Offline Functionality**: 100% queries work without internet- ✅ User explicitly chose speed over detail (no surprise)

- **User Control**: 100% users can decline web research

- **Transparency**: >80% users understand answer provenance**Use Cases**:

- Quick lookups during conversation

---- Mobile/low-bandwidth scenarios

- Rapid prototyping/brainstorming

## Design Principles (DRY Approach)

---

### Reuse Existing Components ✅

1. **Warp-Core Retrieval**: No changes, use existing `retriever.Retrieve()`### Scenario 3b: Comprehensive Mode (Detail Over Speed)

2. **Web Research Service**: No changes, use existing `webResearch.Research()`

3. **Worker Cascade**: No changes, use existing `executeWorkerCascade()`**User Action**:

4. **Citation Formatting**: No changes, use existing `appendSourcesWithURLs()````bash

5. **Query Classification**: No changes, use existing `ClassifyQuery()`./fluxibri ask "What is quantum physics?" --mode comprehensive

```

### New Components (Minimal)

1. **Preview Builder**: `pkg/orchestrator/preview.go` (~300 lines)**Expected Behavior**:

2. **Interactive Flow**: Modified `pkg/orchestrator/server.go` (~150 lines added)1. System applies "comprehensive" preset:

3. **CLI Prompt**: Modified `cmd/fluxibri/commands/ask.go` (~200 lines added)   - MaxTokens: 1024 (detailed answer)

   - Temperature: 0.5 (balanced exploration)

**Total New Code**: ~650 lines (vs reusing ~5000 existing lines)     - Worker tier: "small" or "big" (quality models)

**DRY Ratio**: 88% reuse, 12% new   - Confidence threshold: 0.85 (high bar, more escalations)



---2. User sees:

   ```

## FAQ   [Detailed 5-7 paragraph explanation as in Flow 2b]

   [~768 words, comprehensive coverage]

### Q: Will this break existing workflows?   ```

**A:** No. Interactive mode is opt-in (requires `WEB_RESEARCH_INTERACTIVE=1`). Default behavior is unchanged. Use `--auto-web` flag for scripts/automation.

**Success Criteria**:

### Q: What if I don't respond to the prompt?- ✅ Answer is **detailed** (5-7 paragraphs)

**A:** After 10 seconds (configurable via `WEB_RESEARCH_PREVIEW_TIMEOUT`), system defaults to privacy-first (uses local answer only, no web research).- ✅ Answer includes **examples** and **applications**

- ✅ Response time < 45 seconds (willing to wait for quality)

### Q: Can I still use automatic web research?- ✅ User explicitly chose detail over speed

**A:** Yes. Either:

- Set `WEB_RESEARCH_INTERACTIVE=0` (default in v1.1)**Use Cases**:

- Use `--auto-web` flag- Research/learning scenarios

- Set `WEB_RESEARCH_AUTO_APPROVE=1` for automation- Documentation writing

- In-depth explanations needed

### Q: How do I know if web research would help?

**A:** The preview shows:---

- Coverage percentage (0-100%)

- Coverage explanation (why X%)### Scenario 3c: Expert Mode (Maximum Resources)

- List of what web research could add

- Recommendation (based on coverage threshold)**User Action**:

```bash

### Q: What happens if web research fails?./fluxibri ask "What is quantum physics?" --mode expert

**A:** You already have the local answer from the preview. Web research failure just means no enhancement (graceful degradation).```



### Q: Does this work offline?**Expected Behavior**:

**A:** Yes! Just decline web research (or let timeout default to "no"). You'll get the full local answer without any network requests.1. System applies "expert" preset:

   - MaxTokens: 2048 (comprehensive analysis)

---   - Temperature: 0.6 (exploration encouraged)

   - Worker tier: "big" (most powerful model)

## Related Documents   - Chain-of-Thought: Enabled (step-by-step reasoning)

   - Web Research: Enabled (future feature)

- **Comprehensive Plan**: `docs/technical/plans/Interactive_WebResearch_UX_Plan.md` (18,000+ words, complete implementation guide)   - Confidence threshold: 0.9 (very high bar)

- **UX Flows**: `docs/technical/guides/Ask_UX_User_Experience_Flows.md` (User Flow 8: Interactive Web Research)

- **Investigation**: `INVESTIGATION_warp_webresearch_2025-10-20.md` (Background research, current behavior analysis)2. User sees:

- **PRD**: `docs/general/Product_Requirements_Document.md` (v1.1 scope update)   ```

- **CHANGELOG**: Entry in `CHANGELOG.md` under `[Unreleased]` section   [Chain-of-Thought reasoning visible:]

   

---   <thinking>

   This is a broad physics question requiring historical context, 

## Quick Start (for Developers)   mathematical foundations, experimental evidence, and modern 

   applications. I should structure this comprehensively...

### 1. Enable Interactive Mode   </thinking>

```bash   

# Add to .env.local   [Comprehensive 1536-word explanation as in Flow 2c]

echo "WEB_RESEARCH_INTERACTIVE=1" >> .env.local   [Includes citations from web research if enabled]

```   [Full expert-level depth]

   ```

### 2. Test with Query

```bash**Success Criteria**:

./fluxibri ask "what is a poem?"- ✅ Answer is **expert-level** (8+ sections, technical depth)

# Should show preview + prompt- ✅ Chain-of-Thought reasoning visible (transparency)

```- ✅ Web research integrated (future feature)

- ✅ Response time < 90 seconds (willing to wait for max quality)

### 3. Development Build- ✅ User explicitly chose maximum resources

```bash

# After implementing changes:**Use Cases**:

./scripts/quickstart.sh --build-only- Academic research

./fluxibri up --quick- Technical writing

```- Decision-making scenarios

- Learning complex topics

### 4. Run Tests

```bash---

# Test coverage, timeout, non-interactive modes

make test## User Flow 4: Explicit Token Override

# OR specific test

go test -v ./pkg/orchestrator -run TestInteractiveWebResearch### Scenario: User knows EXACTLY how long they want the answer

```

**User Action**:

---```bash

./fluxibri ask "What is quantum physics?" --max-tokens 3000

**Status**: ✅ Planning complete, ready for implementation  ```

**Next Step**: Begin Phase 1 development (core architecture)  

**Blockers**: None - aligned with PRD v1.1 scope  **Expected Behavior**:

**Owner**: Development team  1. System OVERRIDES all automatic detection:

**Reviewer**: Product team (UX validation needed)   - Query type analysis: **Still runs** (for temperature/sampling)

   - Keyword detection: **Ignored** (explicit override wins)
   - Mode presets: **Ignored** (explicit override wins)
   - **Final MaxTokens: 3000** (exactly as requested)

2. User sees:
   ```
   [Very comprehensive explanation using full 3000 token budget]
   [~2250 words, extensive coverage]
   ```

**Success Criteria**:
- ✅ System respects **exact** token count requested
- ✅ No keyword multipliers applied (user knows what they want)
- ✅ Answer uses close to 3000 tokens (budget fully utilized)
- ✅ Quality params (temperature, sampling) still optimized for query type

**Use Cases**:
- Exact length requirements (e.g., 500-word summary)
- API integrations (predictable output length)
- Testing/debugging (reproducible behavior)

---

## User Flow 5: Math Queries (Edge Case)

### Scenario: User asks simple arithmetic

**User Action**:
```bash
./fluxibri ask "What is 2+2?"
```

**Expected Behavior**:
1. System detects QueryTypeMath:
   - MaxTokens: **7** (very short, just the number)
   - Temperature: 0.0 (greedy decoding, deterministic)
   - Worker tier: "micro" (fastest model sufficient)
   - System prompt: "Answer with ONLY the final numeric result"

2. User sees:
   ```
   4
   ```

**Success Criteria**:
- ✅ Answer is **exact** (just "4", not "The answer is 4" or explanations)
- ✅ Response time **< 5 seconds** (micro tier, minimal tokens)
- ✅ Answer is **deterministic** (always "4", never "four" or "2+2=4")

**Contrast with Current Bug**:
- Before fix: System might allocate 150-512 tokens for "2+2?" (wasteful)
- After fix: System allocates 7 tokens (optimal)

---

## User Flow 6: Verbose Mode (Transparency)

### Scenario: User wants to understand WHY system made choices

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --verbose
```

**Expected Behavior** (stderr output):
```
[ask] Analyzing query...
[ask] Query type detected: definition (512 base tokens)
[ask] Complexity: medium (worker tier: small)
[ask] No keywords detected (multiplier: 1.0x)
[ask] Final MaxTokens: 512
[ask] Temperature: 0.4 (balanced clarity/creativity)
[ask] Worker tier: small (confidence threshold: 0.75)
[ask] Sending query to orchestrator...
[ask] Streaming tokens: █████████████████████████ 425/512 tokens
[ask] ✓ Response complete (no escalation needed)
[ask] Confidence: 0.82 (above threshold 0.75)
[ask] Latency: 24.3s (small tier)
```

**Success Criteria**:
- ✅ User sees **decision rationale** (why 512 tokens?)
- ✅ User sees **cascade behavior** (did it escalate?)
- ✅ User sees **performance metrics** (latency, confidence)
- ✅ User can **debug issues** (if truncation happens, logs show why)

**Use Cases**:
- Debugging unexpected behavior
- Understanding system decisions
- Performance optimization
- Learning how the system works

---

## User Flow 7: Streaming Progress (Real-Time Feedback)

### Scenario: User sees tokens appear in real-time

**User Action**:
```bash
./fluxibri ask "Explain quantum physics"
```

**Expected Behavior** (streaming output):
```
Quantum physics is the branch of physics that deals█
Quantum physics is the branch of physics that deals with the behavior█
Quantum physics is the branch of physics that deals with the behavior of matter█
[... tokens stream continuously ...]
[... user sees progress in real-time ...]
[... NO sudden cutoff at 150 tokens ...]
[... streaming continues until natural completion or 1024 token limit ...]

✓ Complete
```

**Success Criteria**:
- ✅ Tokens appear **immediately** (< 1 second TTFT)
- ✅ Tokens stream **continuously** (no long pauses)
- ✅ Streaming **completes naturally** (no abrupt cutoff)
- ✅ User sees **progress** (knows system is working)
- ✅ User can **interrupt** (Ctrl+C stops gracefully)

**Contrast with Current Bug**:
- Before fix: Tokens stream smoothly... then SUDDEN CUTOFF at "...macroscop" [END]
- After fix: Tokens stream smoothly until natural completion or 1024 token limit

---

## User Flow 8: Escalation (Cascade Behavior)

### Scenario: Initial answer doesn't meet confidence threshold

**User Action**:
```bash
./fluxibri ask "Explain the philosophical implications of quantum mechanics"
```

**Expected Behavior**:
1. System detects:
   - Query type: QueryTypeReasoning (complex multi-step thinking)
   - Complexity: Complex (worker tier: "big" preferred)
   - MaxTokens: 768 (base) × 2 (explain keyword) = **1536**

2. Cascade routing:
   - Attempt 1: "small" tier worker (ComplexityMedium matched)
   - Confidence: 0.68 (below 0.75 threshold)
   - **Decision: ESCALATE to "big" tier**
   - Attempt 2: "big" tier worker
   - Confidence: 0.88 (above 0.85 threshold)
   - **Decision: ACCEPT**

3. User sees:
   ```
   [1152-word comprehensive explanation of quantum measurement problem,
    observer effect, Copenhagen vs Many-Worlds interpretation, philosophical
    debates about determinism, realism, and consciousness...]
   
   [Answer is COMPLETE - no truncation]
   ```

**Success Criteria**:
- ✅ System **automatically escalates** (user doesn't need to retry)
- ✅ Final answer is **high quality** (confidence 0.88)
- ✅ Answer uses **full token budget** (1536 tokens allocated)
- ✅ User sees **seamless experience** (escalation is transparent)

**With --verbose**:
```
[ask] Attempt 1: small tier (confidence: 0.68, threshold: 0.75)
[ask] ⚠️  Low confidence - escalating to big tier...
[ask] Attempt 2: big tier (confidence: 0.88, threshold: 0.85)
[ask] ✓ Confidence acceptable - returning answer
```

---

## User Flow 9: Error Handling (Graceful Failures)

### Scenario 9a: User provides invalid mode

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --mode turbo
```

**Expected Behavior**:
```
⚠️  Unknown mode 'turbo' - falling back to 'auto'
Available modes: fast, auto, comprehensive, expert

[System proceeds with auto mode - query still succeeds]
```

**Success Criteria**:
- ✅ Clear error message (user knows what went wrong)
- ✅ Helpful guidance (shows valid options)
- ✅ Graceful fallback (query doesn't fail)
- ✅ No data loss (user doesn't need to retry)

---

### Scenario 9b: User provides invalid max-tokens

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --max-tokens 100000
```

**Expected Behavior**:
```
⚠️  MaxTokens 100000 exceeds limit 4096 - capping at 4096

[System proceeds with 4096 tokens - query still succeeds]
```

**Success Criteria**:
- ✅ Clear warning (user knows value was clamped)
- ✅ Reasonable cap (respects context window limits)
- ✅ Query succeeds (doesn't fail validation)

---

## User Flow 10: Session Memory (Future Enhancement)

### Scenario: User continues conversation

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --session learning-physics
./fluxibri ask "Can you explain superposition in more detail?" --session learning-physics
```

**Expected Behavior**:
1. First query: System generates 512-token definition
2. Second query:
   - System detects "more detail" keyword → 2x multiplier
   - System sees "superposition" (mentioned in previous answer) → focused response
   - System allocates 1024 tokens for deep dive
   - **Context-aware**: Doesn't re-explain quantum physics basics

3. User sees:
   ```
   [Second answer builds on first, focuses specifically on superposition,
    uses 1024 tokens for deep dive, doesn't repeat basics]
   ```

**Success Criteria**:
- ✅ System **remembers context** (doesn't repeat basics)
- ✅ Follow-up queries are **more efficient** (focused answers)
- ✅ Token allocation is **adaptive** (based on conversation depth)

**Note**: Session memory is OUT OF SCOPE for current implementation, but UX is designed to support it later.

---

## Edge Cases & Corner Cases

### Edge Case 1: Empty Query

**User Action**:
```bash
./fluxibri ask ""
```

**Expected Behavior**:
```
❌ Error: Query text cannot be empty
Usage: fluxibri ask [OPTIONS] <query>
```

---

### Edge Case 2: Very Long Query (>2048 chars)

**User Action**:
```bash
./fluxibri ask "$(cat very-long-document.txt)"
```

**Expected Behavior**:
1. System detects: Query length 10,000 chars → ComplexityComplex
2. System analyzes first 2048 chars for type classification
3. System allocates MaxTokens based on query type (e.g., 1024 for reasoning)
4. System warns: "Query truncated to 2048 chars for analysis"

---

### Edge Case 3: Special Characters / Code Blocks

**User Action**:
```bash
./fluxibri ask "Explain this Python code: \`\`\`def fib(n): return fib(n-1) + fib(n-2) if n > 1 else n\`\`\`"
```

**Expected Behavior**:
1. System detects: QueryTypeCode (code snippet present)
2. MaxTokens: 256 (code explanation)
3. Temperature: 0.0 (deterministic, precise explanation)
4. System prompt: "Provide code explanation directly"

---

## Success Metrics (Observable UX)

**Before Implementation** (Current Bug State):
- ❌ Definition queries truncate at 150 tokens (~112 words)
- ❌ Users frustrated: "Answer cut off mid-sentence"
- ❌ Users must manually use `--max-tokens 2000` flag
- ❌ No keyword intelligence (every query gets same token limit)
- ❌ No mode presets (users can't easily request fast/detailed answers)

**After Implementation** (Target State):
- ✅ Definition queries complete at 512 tokens (~384 words)
- ✅ Keyword intelligence: "explain" → 1024 tokens, "comprehensive" → 2048 tokens
- ✅ Mode presets: `--mode fast` (150), `--mode comprehensive` (1024), `--mode expert` (2048)
- ✅ Explicit overrides: `--max-tokens 3000` works as expected
- ✅ Math queries: 7 tokens (optimal, not wasteful)
- ✅ Streaming completes naturally (no abrupt cutoff)
- ✅ Transparent: `--verbose` shows decision rationale

**Quantitative Metrics**:
- **Completion Rate**: 100% (no truncation mid-sentence)
- **Token Efficiency**: Math 7 tokens (was 150), Definition 512 tokens (was 150)
- **User Satisfaction**: 0 "answer cut off" complaints (was frequent)
- **Power User Adoption**: `--mode` flag usage tracking
- **Override Usage**: `--max-tokens` flag usage tracking

---

## User Flow 8: Interactive Web Research (v1.1+)

### Scenario 8a: High Local Coverage (Web Research Optional)

**User Action**:
```bash
./fluxibri ask "What is a poem?"
# (With WEB_RESEARCH_INTERACTIVE=1 in .env.local)
```

**Expected Behavior**:

**Stage 1 - Local Preview** (displayed in <2 seconds):
```
📚 Local Knowledge Base
=======================

Found 3 documents:
  1. poetry_basics.pdf (confidence: 0.82)
  2. literary_forms.txt (confidence: 0.67)
  3. creative_writing_guide.md (confidence: 0.54)

Coverage: 72% (moderate)
  ⚠️ Good local coverage, but some gaps in modern poetry forms

🤖 Quick Answer (from local docs):
A poem is a piece of writing that uses language in creative ways to express 
ideas, emotions, or experiences. It often employs figurative language like 
metaphors and similes. Poems can follow structured forms (sonnets, haikus) 
or be free verse. Our local documents cover basic definitions and classical 
forms, but lack recent examples of contemporary poetry movements.

🌐 Web research could enhance this answer with:
  • Modern poetry examples (2020-2025)
  • Academic definitions from authoritative sources
  • Cultural variations in poetry traditions

Perform web research? (y/n): 
```

**User chooses: n** (declines web research):
```
✓ Final Answer (local sources only)

A poem is a piece of writing that uses language in creative ways to express 
ideas, emotions, or experiences. [... full 512 tokens from local docs ...]

📚 Sources:
[LOCAL] poetry_basics.pdf: Section 2.1 "What is Poetry?"
[LOCAL] literary_forms.txt: Chapter 4 "Poetic Forms"
[LOCAL] creative_writing_guide.md: "Introduction to Creative Expression"

⏱️  Response time: 5.2s (local only, no network requests)
```

**User chooses: y** (approves web research):
```
� Searching web sources...
✓ SearxNG: 3 results (2.1s)
✓ Brave API: 2 results (1.8s)

Merging local + web sources...

🤖 Enhanced Answer (local + web):
A poem is a piece of writing that uses language in creative ways to express 
ideas, emotions, or experiences. It employs figurative language, rhythm, and 
often follows specific structural forms. [... combined answer using both 
local docs and web sources ...]

Recent developments in poetry include "Instagram poetry" and digital forms 
that blend visual art with text (sources: Poetry Foundation, 2024).

📚 Sources:
[LOCAL] poetry_basics.pdf: Section 2.1 "What is Poetry?"
[LOCAL] literary_forms.txt: Chapter 4 "Poetic Forms"
[LOCAL] creative_writing_guide.md: "Introduction to Creative Expression"
[WEB] Poetry Foundation - "What Makes a Poem" (2024)
[WEB] Stanford Encyclopedia - "Poetry and Language" (2023)

⏱️  Response time: 11.4s (local + web research)
```

**Success Criteria**:
- ✅ User sees local answer first (within 2 seconds)
- ✅ User understands coverage (72% moderate)
- ✅ User can decline web research (privacy control)
- ✅ Sources clearly labeled LOCAL vs WEB
- ✅ Workflow completes in <15 seconds total

---

### Scenario 8b: Low Local Coverage (Web Research Recommended)

**User Action**:
```bash
./fluxibri ask "What happened in AI research this week?"
```

**Expected Behavior**:

**Stage 1 - Local Preview**:
```
📚 Local Knowledge Base
=======================

Found 1 document:
  1. ai_trends_2023.pdf (confidence: 0.38)

Coverage: 18% (minimal)
  ⚠️ Limited local coverage - knowledge base may be outdated

🤖 Quick Answer (from local docs):
Based on our archived research summaries from 2023, AI trends have focused 
on large language models and multimodal systems. However, our local knowledge 
base doesn't have information about this week's developments.

🌐 Web research could enhance this answer with:
  • Recent AI research papers (2025)
  • Latest industry announcements
  • Current conference proceedings
  • Breaking news from AI labs

⚡ Recommendation: Web research is highly recommended for this query

Perform web research? (y/n): y

🔍 Searching web sources...
✓ SearxNG: 6 results (arXiv, HackerNews)
✓ Brave API: 4 results (TechCrunch, VentureBeat)

🤖 Enhanced Answer (local + web):
This week in AI research, several major developments occurred:

1. **OpenAI GPT-5 Preview** (Oct 18): Announced with 10 trillion parameter 
   model and improved reasoning capabilities (source: TechCrunch)

2. **Google DeepMind AlphaFold 3** (Oct 17): Published breakthrough results 
   in protein structure prediction, achieving 95% accuracy on complex folds 
   (source: Nature, arXiv:2025.12345)

3. **Meta Llama 3.3** (Oct 19): Released open-source model with 405B parameters, 
   matching GPT-4 on several benchmarks (source: Meta AI Blog)

[... detailed synthesis of 10 web sources ...]

📚 Sources:
[LOCAL] ai_trends_2023.pdf: Historical context
[WEB] TechCrunch - "OpenAI GPT-5 Preview" (Oct 18, 2025)
[WEB] Nature - "AlphaFold 3 Breakthrough" (Oct 17, 2025)
[WEB] arXiv:2025.12345 - "AlphaFold 3 Technical Report"
[WEB] Meta AI Blog - "Llama 3.3 Release" (Oct 19, 2025)
[... 6 more web sources ...]

⏱️  Response time: 14.2s (minimal local data, extensive web research)
```

**Success Criteria**:
- ✅ User sees coverage warning (18% minimal)
- ✅ Web research opportunities clearly listed
- ✅ User understands recommendation (web needed for current events)
- ✅ Enhanced answer combines all available sources
- ✅ Total latency <15 seconds (preview + web + generation)

---

### Scenario 8c: Timeout Default (Privacy-First)

**User Action**:
```bash
./fluxibri ask "Explain quantum entanglement"
# (User walks away, doesn't respond to prompt)
```

**Expected Behavior**:

**Stage 1 - Local Preview**:
```
📚 Local Knowledge Base
=======================

Found 4 documents:
  1. quantum_physics_intro.pdf (confidence: 0.88)
  2. quantum_mechanics_textbook.pdf (confidence: 0.79)
  [...]

Coverage: 84% (high)

🤖 Quick Answer (from local docs):
Quantum entanglement is a phenomenon where two or more particles become 
correlated in such a way that the state of one particle instantaneously 
affects the state of another, regardless of distance. [...]

🌐 Web research could enhance this answer with:
  • Recent experimental validations (2024-2025)
  • Practical applications in quantum computing

Perform web research? (y/n): 
[10 seconds pass with no user input]

⏱️  No response - using local answer only

✓ Final Answer (local sources only)
[Full answer from local docs, 512 tokens]

📚 Sources:
[LOCAL] quantum_physics_intro.pdf
[LOCAL] quantum_mechanics_textbook.pdf
[... local sources only ...]

⏱️  Response time: 12.3s (timeout after 10s + generation 2.3s)
```

**Success Criteria**:
- ✅ 10-second timeout triggers automatically
- ✅ Defaults to privacy-first (no web research)
- ✅ Answer completes successfully with local sources only
- ✅ Clear message: "No response - using local answer only"
- ✅ User doesn't need to cancel or interact

---

### Scenario 8d: Non-Interactive Mode (Automation/CI)

**User Action**:
```bash
./fluxibri ask "What is Docker?" --auto-web
```

**Expected Behavior**:
```
[No preview, no prompt - direct to combined answer]

✓ Final Answer (local + web)

Docker is a containerization platform that packages applications and their 
dependencies into isolated containers. [... combined answer using both 
local docs and web research automatically ...]

📚 Sources:
[LOCAL] containerization_guide.pdf
[WEB] Docker Documentation - "What is Docker?"
[WEB] Kubernetes Blog - "Containers Explained"

⏱️  Response time: 8.7s (automatic web research, no user interaction)
```

**Success Criteria**:
- ✅ No user prompt (backward compatible with v1.0)
- ✅ Web research runs automatically (no blocking)
- ✅ Works in CI/CD pipelines (non-interactive environment)
- ✅ Same output format as before (no breaking changes)
- ✅ Latency comparable to v1.0 automatic mode

---

### UX Comparison: Automatic vs Interactive

| Aspect | v1.0 Automatic | v1.1 Interactive | v1.1 Auto-Web Flag |
|--------|----------------|------------------|---------------------|
| **User Control** | ❌ None (automatic) | ✅ Explicit consent | ❌ None (backward compat) |
| **Transparency** | ⚠️ Limited (sources in answer) | ✅ High (preview + coverage) | ⚠️ Limited |
| **Privacy** | ❌ Auto web requests | ✅ User approves each request | ❌ Auto web requests |
| **Offline** | ⚠️ May fail if web unavailable | ✅ Works with local-only | ⚠️ May fail |
| **Latency** | 8-12s typical | 10-15s (includes prompt) | 8-12s (no prompt) |
| **Use Case** | Scripts, automation | Interactive CLI, learning | CI/CD, power users |

**Migration Path**:
- **v1.0 users**: No changes required (default is non-interactive)
- **v1.1 users**: Opt-in via `WEB_RESEARCH_INTERACTIVE=1` in `.env.local`
- **v1.2 users**: Interactive becomes default (with `--auto-web` for old behavior)

---

## Future Enhancements (Out of Scope for v1.1)

1. **Interactive Follow-Up Prompts**:
   ```
   Answer: [512 tokens]
   
   💡 This answer was brief. Would you like a more comprehensive explanation?
   [Y/n]:
   ```

2. **Adaptive Token Budgets** (Learning from user feedback):
   - System learns: User always wants longer answers → adjusts base multipliers

3. **Advanced Web Research Controls** (v1.2+):
   - Select specific sources: "Use only academic papers (arXiv, PubMed)"
   - Provider priority: "Prefer SearxNG over Brave"
   - Cache web results: "Save for future queries"

4. **Chain-of-Thought Visibility** (Expert Mode):
   - User sees reasoning steps in real-time
   - Can interrupt/redirect reasoning mid-generation

5. **Session Memory** (Multi-Turn Conversations):
   - System remembers previous answers
   - Avoids repetition, builds on context

---

## Conclusion

This UX specification defines the **user-facing behavior** of Fluxibri's ask command, including the new interactive web research workflow (v1.1+).

**Key UX Principles**:
1. **Works by default** (no config needed for good results)
2. **Transparent** (users can see WHY system chose settings)
3. **Controllable** (power users can override with flags)
4. **Predictable** (same query → same behavior)
5. **Progressive** (simple queries fast, complex queries get more resources)
6. **Privacy-First** (explicit consent for external data, timeout defaults to local-only)

**Interactive Web Research Benefits** (v1.1+):
- ✅ Users understand WHAT information exists locally vs externally
- ✅ Explicit control over network requests (privacy, bandwidth)
- ✅ Clear source attribution (LOCAL vs WEB)
- ✅ Works offline (local-only mode)
- ✅ Backward compatible (opt-in, `--auto-web` flag available)

**Next Step**: Create detailed implementation plan with code examples → Then implement!
