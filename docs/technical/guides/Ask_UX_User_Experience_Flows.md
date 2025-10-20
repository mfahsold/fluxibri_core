---
title: "Ask Command UX - User Experience Flows"
summary: User-facing behavior specifications for intelligent query handling
updated: 2025-10-20
---

# Ask Command UX - User Experience Flows

**Focus**: End-user experience, not implementation details
**Audience**: Product owners, UX reviewers, testers
**Purpose**: Define WHAT users experience, not HOW it's implemented

---

## Core UX Principles

1. **Intelligent by Default**: Users don't need to configure anything for good results
2. **Transparent**: Users can see WHY the system made choices (via --verbose)
3. **Controllable**: Power users can override defaults with flags
4. **Predictable**: Same query returns consistent behavior
5. **Progressive Enhancement**: Simple queries are fast, complex queries get more resources

---

## User Flow 1: Simple Query (No Flags)

### Scenario: New user asks a definition question

**User Action**:
```bash
./fluxibri ask "What is quantum physics?"
```

**Expected Behavior**:
1. System analyzes query:
   - Detects: QueryTypeDefinition (concept explanation)
   - Complexity: Medium (multi-sentence explanation needed)
   - Worker tier: "small" (balanced model)
   - MaxTokens: **512** (not 150!) - enough for 2-4 paragraphs
   - Temperature: 0.4 (balanced clarity/creativity)

2. System routes to appropriate worker:
   - Starts with "small" tier worker
   - Confidence threshold: 0.75
   - If confidence < 0.75 → escalates to "big" tier

3. User sees:
   ```
   Quantum physics is the branch of physics that deals with the behavior 
   of matter and energy at the atomic and subatomic scale. Unlike classical 
   physics, which describes the macroscopic world, quantum physics reveals 
   that particles can exist in superposition (multiple states simultaneously) 
   and exhibit wave-particle duality.
   
   Key principles include Heisenberg's uncertainty principle, wave function 
   collapse, and quantum entanglement. These phenomena have led to 
   revolutionary technologies like semiconductors, lasers, and quantum 
   computing.
   
   [Streaming completes naturally - NO TRUNCATION]
   ```

**Success Criteria**:
- ✅ Answer is **complete** (not cut off at 150 tokens)
- ✅ Answer is **appropriate length** (2-4 paragraphs, ~384 words)
- ✅ Answer is **coherent** (not truncated mid-sentence)
- ✅ Response time < 30 seconds (medium complexity tier)
- ✅ User didn't need to configure anything

**Current Bug** (Before Fix):
- ❌ Answer truncates at 150 tokens: "...deals with the behavior of matter and energy at the macroscop" [END]
- ❌ User frustrated: "Why did it stop?"
- ❌ User must manually retry with `--max-tokens 2000` flag

---

## User Flow 2: Keyword Intelligence (Automatic Scaling)

### Scenario 2a: User asks for BRIEF answer

**User Action**:
```bash
./fluxibri ask "Briefly explain quantum physics"
```

**Expected Behavior**:
1. System detects keyword "briefly":
   - Base MaxTokens: 512 (QueryTypeDefinition)
   - Keyword multiplier: 0.5x (brevity requested)
   - **Final MaxTokens: 256** (concise answer)
   - Temperature: 0.4

2. User sees:
   ```
   Quantum physics studies atomic/subatomic behavior where particles 
   exhibit wave-particle duality and superposition. Key concepts: 
   uncertainty principle, entanglement, wave function collapse. 
   Applications: semiconductors, lasers, quantum computing.
   ```

**Success Criteria**:
- ✅ Answer is **concise** (~192 words, not 384)
- ✅ Answer is **complete** (covers key points)
- ✅ Faster response time (<15 seconds, less generation needed)

---

### Scenario 2b: User asks for EXPLANATION

**User Action**:
```bash
./fluxibri ask "Explain quantum physics"
```

**Expected Behavior**:
1. System detects keyword "explain":
   - Base MaxTokens: 512 (QueryTypeDefinition)
   - Keyword multiplier: 2x (explanation depth requested)
   - **Final MaxTokens: 1024** (detailed explanation)
   - Temperature: 0.4

2. User sees:
   ```
   Quantum physics is the fundamental theory describing nature at the 
   smallest scales. Let me break this down:
   
   **Wave-Particle Duality**: Particles like electrons behave as both 
   waves and particles depending on how we observe them. The famous 
   double-slit experiment demonstrates this paradox...
   
   **Superposition**: Particles can exist in multiple states simultaneously 
   until measured. Schrödinger's cat thought experiment illustrates...
   
   **Entanglement**: Particles can be correlated such that measuring one 
   instantly affects the other, regardless of distance...
   
   **Uncertainty Principle**: Heisenberg showed we cannot simultaneously 
   know a particle's exact position and momentum...
   
   **Applications**: These principles enable modern technologies including 
   semiconductors (computers), lasers, MRI machines, and emerging quantum 
   computers that promise revolutionary computational power...
   
   [~768 words, comprehensive but not exhaustive]
   ```

**Success Criteria**:
- ✅ Answer is **detailed** (5-7 paragraphs)
- ✅ Answer includes **examples** (double-slit, Schrödinger's cat)
- ✅ Answer covers **applications** (real-world relevance)
- ✅ Still completes (doesn't truncate at 512 tokens)

---

### Scenario 2c: User asks for COMPREHENSIVE answer

**User Action**:
```bash
./fluxibri ask "Comprehensive explanation of quantum physics"
```

**Expected Behavior**:
1. System detects keyword "comprehensive":
   - Base MaxTokens: 512 (QueryTypeDefinition)
   - Keyword multiplier: 4x (maximum depth requested)
   - **Final MaxTokens: 2048** (extensive explanation)
   - Temperature: 0.5 (slightly more creative for long-form)

2. User sees:
   ```
   [1536-word comprehensive explanation covering:]
   
   1. Historical Development (Planck, Einstein, Bohr, Heisenberg)
   2. Core Principles (wave-particle duality, superposition, entanglement)
   3. Mathematical Framework (wave functions, Schrödinger equation)
   4. Experimental Evidence (double-slit, quantum eraser, Bell tests)
   5. Interpretations (Copenhagen, Many-Worlds, Pilot Wave)
   6. Applications (semiconductors, lasers, MRI, atomic clocks)
   7. Quantum Computing (qubits, gates, algorithms)
   8. Open Questions (measurement problem, quantum gravity)
   
   [Full comprehensive answer, NOT truncated]
   ```

**Success Criteria**:
- ✅ Answer is **comprehensive** (8+ sections, ~1536 words)
- ✅ Answer includes **historical context**
- ✅ Answer covers **interpretations** (philosophical depth)
- ✅ Answer discusses **current research** (quantum computing)
- ✅ No truncation (uses full 2048 token budget)

---

## User Flow 3: Mode Presets (Power User Control)

### Scenario 3a: Fast Mode (Speed Over Detail)

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --mode fast
```

**Expected Behavior**:
1. System applies "fast" preset:
   - MaxTokens: 150 (brief answer)
   - Temperature: 0.2 (low randomness, faster generation)
   - Worker tier: "micro" (fastest model)
   - Confidence threshold: 0.7 (lower bar, fewer escalations)

2. User sees:
   ```
   Quantum physics is the study of atomic and subatomic particles. 
   It reveals phenomena like superposition, wave-particle duality, 
   and entanglement. Applications include semiconductors and quantum 
   computing.
   ```

**Success Criteria**:
- ✅ Answer is **concise** (1-2 sentences, ~112 words)
- ✅ Response time **< 10 seconds** (fast tier)
- ✅ Answer is **accurate** (not dumbed down, just brief)
- ✅ User explicitly chose speed over detail (no surprise)

**Use Cases**:
- Quick lookups during conversation
- Mobile/low-bandwidth scenarios
- Rapid prototyping/brainstorming

---

### Scenario 3b: Comprehensive Mode (Detail Over Speed)

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --mode comprehensive
```

**Expected Behavior**:
1. System applies "comprehensive" preset:
   - MaxTokens: 1024 (detailed answer)
   - Temperature: 0.5 (balanced exploration)
   - Worker tier: "small" or "big" (quality models)
   - Confidence threshold: 0.85 (high bar, more escalations)

2. User sees:
   ```
   [Detailed 5-7 paragraph explanation as in Flow 2b]
   [~768 words, comprehensive coverage]
   ```

**Success Criteria**:
- ✅ Answer is **detailed** (5-7 paragraphs)
- ✅ Answer includes **examples** and **applications**
- ✅ Response time < 45 seconds (willing to wait for quality)
- ✅ User explicitly chose detail over speed

**Use Cases**:
- Research/learning scenarios
- Documentation writing
- In-depth explanations needed

---

### Scenario 3c: Expert Mode (Maximum Resources)

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --mode expert
```

**Expected Behavior**:
1. System applies "expert" preset:
   - MaxTokens: 2048 (comprehensive analysis)
   - Temperature: 0.6 (exploration encouraged)
   - Worker tier: "big" (most powerful model)
   - Chain-of-Thought: Enabled (step-by-step reasoning)
   - Web Research: Enabled (future feature)
   - Confidence threshold: 0.9 (very high bar)

2. User sees:
   ```
   [Chain-of-Thought reasoning visible:]
   
   <thinking>
   This is a broad physics question requiring historical context, 
   mathematical foundations, experimental evidence, and modern 
   applications. I should structure this comprehensively...
   </thinking>
   
   [Comprehensive 1536-word explanation as in Flow 2c]
   [Includes citations from web research if enabled]
   [Full expert-level depth]
   ```

**Success Criteria**:
- ✅ Answer is **expert-level** (8+ sections, technical depth)
- ✅ Chain-of-Thought reasoning visible (transparency)
- ✅ Web research integrated (future feature)
- ✅ Response time < 90 seconds (willing to wait for max quality)
- ✅ User explicitly chose maximum resources

**Use Cases**:
- Academic research
- Technical writing
- Decision-making scenarios
- Learning complex topics

---

## User Flow 4: Explicit Token Override

### Scenario: User knows EXACTLY how long they want the answer

**User Action**:
```bash
./fluxibri ask "What is quantum physics?" --max-tokens 3000
```

**Expected Behavior**:
1. System OVERRIDES all automatic detection:
   - Query type analysis: **Still runs** (for temperature/sampling)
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

## Future Enhancements (Out of Scope for Current Implementation)

1. **Interactive Follow-Up Prompts**:
   ```
   Answer: [512 tokens]
   
   💡 This answer was brief. Would you like a more comprehensive explanation?
   [Y/n]:
   ```

2. **Adaptive Token Budgets** (Learning from user feedback):
   - System learns: User always wants longer answers → adjusts base multipliers

3. **Web Research Integration** (Expert Mode):
   - System fetches recent arXiv papers, Wikipedia articles
   - Includes citations in answer

4. **Chain-of-Thought Visibility** (Expert Mode):
   - User sees reasoning steps in real-time
   - Can interrupt/redirect reasoning mid-generation

5. **Session Memory** (Multi-Turn Conversations):
   - System remembers previous answers
   - Avoids repetition, builds on context

---

## Conclusion

This UX specification defines the **user-facing behavior** of the unified QueryMetadata system. Implementation details are in `Ask_UX_Implementation_Delta_Analysis.md`.

**Key UX Principles**:
1. **Works by default** (no config needed for good results)
2. **Transparent** (users can see WHY system chose settings)
3. **Controllable** (power users can override with flags)
4. **Predictable** (same query → same behavior)
5. **Progressive** (simple queries fast, complex queries get more resources)

**Next Step**: Create detailed implementation plan with code examples → Then implement!
