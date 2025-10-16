---
title: "Token Streaming & Verbose Rejection Logging Implementation"
summary: Real-time token streaming and detailed confidence rejection explanations for CLI
updated: 2025-10-16
---

## Token Streaming & Verbose Rejection Logging Implementation

**Date**: 2025-10-16  
**Issue**: User reported missing streaming tokens and lack of clarity about why answers get rejected  
**Status**: ✅ Code complete, ready for deployment

## Problem Statement

1. **No Real-Time Token Streaming**: CLI waits until entire answer completes before displaying output, no live feedback during 30-60s generation
2. **Silent Rejections**: When cascading rejects an answer (low confidence), only shows `"Escalate micro → small: low_confidence: 0.60 < 0.70"` without explaining WHY confidence is low

**User Requirements**:
- "the goal is to have the model streaming the answer as soon the come in in a streaming mode step by step"
- "the logic why answers get refjected needs to be verbosley speaking"

## Solution Architecture

### 1. Token Streaming Pipeline

**Data Flow**:
```
Worker (simpleworker.go)
  ↓ Redis Publish to stream:<jobID>
Orchestrator (worker_cascade.go)
  ↓ Subscribe to stream:<jobID>, forward tokens
Status Channel (status:<originalJobID>)
  ↓ Redis Pub/Sub
CLI (statushud.go)
  ↓ Display tokens immediately
User sees real-time output
```

**Implementation Details**:

**Worker Side** (Already Implemented):
- `pkg/simpleworker/simpleworker.go:512-540`
- Publishes tokens via `rdb.Publish(ctx, streamKey(j.JobID), pendingTail)`
- Batches small tokens for performance (publishes every 50ms or 3 tokens)

**Orchestrator Side** (NEW):
- `pkg/orchestrator/worker_cascade.go:448-498`
- Subscribes to worker token stream after job enqueue
- Forwards tokens to CLI via `publishStatus(ctx, jobID, "TOKEN_GENERATED", {...})`
- Logs first token and every 50th token for debugging
- Runs in goroutine to avoid blocking cascade logic
- Cleans up subscription after worker completes

**CLI Side** (NEW):
- `cmd/fluxibri/commands/statushud.go:147-162`
- Handles `TOKEN_GENERATED` events in HUD
- Prints tokens immediately: `fmt.Fprint(h.writer, token)`
- Shows tier prefix on first token: `[micro]`, `[small]`, `[big]`

### 2. Verbose Rejection Logging

**Enhanced Confidence Calculation**:
- `pkg/orchestrator/worker_cascade.go:873-931` (NEW function)
- `buildRejectionExplanation()` analyzes all factors reducing confidence:
  1. **Base tier confidence**: "base tier confidence (0.60) below tier minimum (0.75)"
  2. **Length penalties**: "answer too short (<10 chars)" or "answer too long (2500 chars, penalty: 0.75)"
  3. **Uncertainty markers**: "uncertainty markers detected: 'I think', 'maybe' (0.7× penalty)"
  4. **Task mismatch**: "task type 'code' may need structured output"
  5. **Confidence gap**: "large confidence gap (0.25) requires higher-tier model"

**Cascade Decision Logic** (ENHANCED):
- `pkg/orchestrator/worker_cascade.go:670-721`
- Builds multi-line verbose explanation when rejecting answer:
  ```
  Answer rejected from micro tier:
    • Confidence: 0.60 < threshold 0.70 (gap: 0.10)
    • Answer length: 166 chars
    • Rejection factors: base tier confidence (0.60) below tier minimum (0.75); uncertainty markers detected: 'I think' (0.7× penalty)
    • Query type: general
    • Will preserve partial answer for small tier context
  ```
- Logs detailed breakdown to orchestrator logs
- Publishes verbose explanation to CLI via `CASCADE_ESCALATE` event

**CLI Display** (ENHANCED):
- `cmd/fluxibri/commands/statushud.go:135-154`
- Shows multi-line verbose rejection if available
- Falls back to single-line with factors if verbose not present
- Minimal fallback for backward compatibility

## Code Changes

### File: `pkg/orchestrator/worker_cascade.go`

**Added import**:
```go
import (
    "errors"  // NEW: For errors.Is() checks in token streaming
    // ... existing imports
)
```

**NEW Function** (`buildRejectionExplanation`, lines 873-931):
```go
// buildRejectionExplanation constructs human-readable explanation of why answer was rejected
// Returns string listing all factors that reduced confidence below threshold
func (s *Server) buildRejectionExplanation(answer string, confidence float64, threshold float64, tier string, queryType string) string {
    factors := []string{}
    
    // Base confidence check
    baseConf := map[string]float64{
        "micro": 0.6,
        "small": 0.75,
        "big":   0.85,
    }[tier]
    if baseConf > 0 && confidence < baseConf {
        factors = append(factors, fmt.Sprintf("base tier confidence (%.2f) below tier minimum (%.2f)", confidence, baseConf))
    }
    
    // Length penalties (skipped for structured tasks)
    answerLen := len(answer)
    isStructuredTask := queryType == "math" || queryType == "code" || queryType == "structured"
    if !isStructuredTask {
        if answerLen < 10 {
            factors = append(factors, "answer too short (<10 chars)")
        } else if answerLen > 2000 {
            lengthPenalty := 1.0 - (float64(answerLen-2000) / 8000.0)
            if lengthPenalty < 0.8 {
                factors = append(factors, fmt.Sprintf("answer too long (%d chars, penalty: %.2f)", answerLen, lengthPenalty))
            }
        }
    }
    
    // Uncertainty markers detection
    uncertaintyMarkers := []string{
        "I'm not sure", "I think", "maybe", "possibly", "probably",
        "might be", "could be", "unclear", "uncertain", "don't know",
    }
    lowerAnswer := strings.ToLower(answer)
    foundMarkers := []string{}
    for _, marker := range uncertaintyMarkers {
        if strings.Contains(lowerAnswer, marker) {
            foundMarkers = append(foundMarkers, fmt.Sprintf("'%s'", marker))
        }
    }
    if len(foundMarkers) > 0 {
        factors = append(factors, fmt.Sprintf("uncertainty markers detected: %s (0.7× penalty)", strings.Join(foundMarkers, ", ")))
    }
    
    // Task mismatch check
    if !isStructuredTask && queryType != "general" {
        factors = append(factors, fmt.Sprintf("task type '%s' may need structured output", queryType))
    }
    
    // Gap analysis
    gap := threshold - confidence
    if gap > 0.2 {
        factors = append(factors, fmt.Sprintf("large confidence gap (%.2f) requires higher-tier model", gap))
    }
    
    if len(factors) == 0 {
        return "marginal confidence score"
    }
    return strings.Join(factors, "; ")
}
```

**Enhanced Escalation Logic** (lines 670-721):
```go
// Low confidence: escalate to next tier with VERBOSE EXPLANATION
nextTier := s.escalateTier(currentTier)

// Build detailed rejection explanation (DRY: all factors in one place)
rejectionFactors := s.buildRejectionExplanation(result.Output, confidence, confidenceThreshold, currentTier, queryType)
verboseReason := fmt.Sprintf("Answer rejected from %s tier:\n"+
    "  • Confidence: %.2f < threshold %.2f (gap: %.2f)\n"+
    "  • Answer length: %d chars\n"+
    "  • Rejection factors: %s\n"+
    "  • Query type: %s\n"+
    "  • Will preserve partial answer for %s tier context",
    currentTier, confidence, confidenceThreshold, confidenceThreshold-confidence,
    len(result.Output), rejectionFactors, queryType, nextTier)

logging.Logger.Sugar().Infow("⚠️ [CASCADE_REJECTION] Low confidence, escalating to next tier",
    "current_tier", currentTier,
    "next_tier", nextTier,
    "confidence", confidence,
    "threshold", confidenceThreshold,
    "confidence_gap", confidenceThreshold-confidence,
    "partial_answer_length", len(result.Output),
    "rejection_factors", rejectionFactors,
    "query_type", queryType,
    "will_preserve_context", result.Output != "",
    "elapsed_ms", time.Since(startTime).Milliseconds(),
    "verbose_reason", verboseReason,
)

// ... existing code ...

// Publish escalation event for HUD with VERBOSE rejection details
s.publishStatus(ctx, jobID, "CASCADE_ESCALATE", map[string]any{
    "from_tier":          currentTier,
    "to_tier":            nextTier,
    "reason":             escalationReason,
    "confidence":         confidence,
    "threshold":          confidenceThreshold,
    "confidence_gap":     confidenceThreshold - confidence,
    "rejection_factors":  rejectionFactors,
    "query_type":         queryType,
    "answer_length":      len(result.Output),
    "verbose_reason":     verboseReason,
})
```

**Token Streaming Goroutine** (lines 448-498):
```go
// ✨ TOKEN STREAMING: Subscribe to worker token stream and forward to CLI status channel
// Workers publish tokens to stream:<jobID>, we republish to status:<originalJobID> for HUD
streamKey := fmt.Sprintf("stream:%s", j.JobID)
tokenSub := s.RDB.Subscribe(attemptCtx, streamKey)

// Start goroutine to forward tokens to status channel
tokenForwardDone := make(chan struct{})
go func() {
    defer close(tokenForwardDone)
    defer tokenSub.Close()
    
    // Wait for subscription to be ready
    if _, err := tokenSub.Receive(attemptCtx); err != nil {
        if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
            logging.Logger.Sugar().Warnw("📡 [TOKEN_STREAM_SUBSCRIPTION_FAILED] Could not subscribe to token stream",
                "job_id", j.JobID,
                "tier", currentTier,
                "error", err,
            )
        }
        return
    }
    
    tokenCh := tokenSub.Channel()
    tokenCount := 0
    for {
        select {
        case <-attemptCtx.Done():
            return
        case msg, ok := <-tokenCh:
            if !ok {
                return
            }
            if msg.Payload == "" {
                continue
            }
            tokenCount++
            
            // Forward token to CLI via status channel
            s.publishStatus(attemptCtx, jobID, "TOKEN_GENERATED", map[string]any{
                "tier":  currentTier,
                "token": msg.Payload,
                "count": tokenCount,
            })
            
            // Log first and periodic tokens
            if tokenCount == 1 || tokenCount%50 == 0 {
                logging.Logger.Sugar().Debugw("📝 [TOKEN_FORWARDED] Streaming token to CLI",
                    "job_id", jobID,
                    "tier", currentTier,
                    "token_count", tokenCount,
                    "token_length", len(msg.Payload),
                )
            }
        }
    }
}()
defer func() {
    // Wait for token forwarding to complete
    <-tokenForwardDone
}()
```

### File: `cmd/fluxibri/commands/statushud.go`

**Enhanced CASCADE_ESCALATE Handler** (lines 135-154):
```go
case "CASCADE_ESCALATE":
    fromTier := stringField(ev.Fields["from_tier"])
    toTier := stringField(ev.Fields["to_tier"])
    reason := stringField(ev.Fields["reason"])
    
    // Display verbose rejection explanation if available
    verboseReason := stringField(ev.Fields["verbose_reason"])
    rejectionFactors := stringField(ev.Fields["rejection_factors"])
    
    h.cascadeEscalated = true
    
    if verboseReason != "" {
        // Multi-line verbose output
        fmt.Fprintf(h.writer, "\n⚠️  ANSWER REJECTED ⚠️\n")
        fmt.Fprintf(h.writer, "%s\n", verboseReason)
    } else if rejectionFactors != "" {
        // Single-line with factors
        fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s (%s)\n", fromTier, toTier, reason, rejectionFactors)
    } else {
        // Minimal fallback
        fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s\n", fromTier, toTier, reason)
    }
    return true
```

**NEW TOKEN_GENERATED Handler** (lines 147-162):
```go
case "TOKEN_GENERATED":
    // Display streaming tokens as they arrive
    tier := stringField(ev.Fields["tier"])
    token := stringField(ev.Fields["token"])
    count, _ := intField(ev.Fields["count"])
    
    // Print token immediately (real-time streaming)
    fmt.Fprint(h.writer, token)
    
    // Optional: Show tier prefix on first token
    if count == 1 && tier != "" {
        logging := fmt.Sprintf(" [%s]", tier)
        fmt.Fprint(os.Stderr, logging)
    }
    
    return true
```

## Expected User Experience

### Before (Current Behavior):

```bash
$ ./fluxibri ask "What is math?"
[job-id-123] waiting for workers
[job-id-123] worker_micro=0 tok (warming) | ctx=0/0 docs (0 tok/0 chars)
[job-id-123] worker_micro=150 tok @ 1.2 tok/s [micro] 00:12.5 | ctx=0/0 docs
✓ Confidence: 0.60 (threshold: 0.70) → escalate [tier: micro]
↗️ Escalate micro → small: low_confidence: 0.60 < 0.70
[job-id-123] worker_small (warming)
... [30 second timeout] ...
↗️ Escalate small → big: tier_failed: context deadline exceeded
... [another 30s timeout] ...
❌ Error: cascade timeout at big tier
```

**Problems**:
- No real-time tokens - user waits 12+ seconds with no output
- Why did confidence fail? What made 0.60 too low?
- Cryptic "tier_failed" messages

### After (With This Fix):

```bash
$ ./fluxibri ask "What is math?"
[job-id-123] waiting for workers
🎯 Complexity: simple → tier: micro (threshold: 0.70, timeout: 53s)
[job-id-123] worker_micro=0 tok (warming) [micro] | ctx=0/0 docs
Mathematics is [micro] the study of numbers, quantities, and shapes. It's a broad 
field that includes arithmetic, algebra, geometry, calculus, and more. Math helps 
us understand patterns, solve problems, and make predictions...

✓ Confidence: 0.60 (threshold: 0.70) → escalate [tier: micro]

⚠️  ANSWER REJECTED ⚠️
Answer rejected from micro tier:
  • Confidence: 0.60 < threshold 0.70 (gap: 0.10)
  • Answer length: 166 chars
  • Rejection factors: base tier confidence (0.60) below tier minimum (0.75); uncertainty markers detected: 'I think' (0.7× penalty)
  • Query type: general
  • Will preserve partial answer for small tier context

🔄 Tier small (attempt 2, 78s timeout)
[job-id-123] worker_small=0 tok (warming) [small]
Mathematics is a formal system for studying abstract concepts like numbers, 
structures, space, and change. It provides tools for modeling real-world phenomena 
through equations, proofs, and logical reasoning. Core branches include:
- Arithmetic: Basic operations (addition, subtraction, multiplication, division)
- Algebra: Solving equations using variables
- Geometry: Properties of shapes and space
- Calculus: Study of continuous change and motion
- Statistics: Analysis of data and probability
[... full 450-token answer streams in real-time ...]

✓ Confidence: 0.82 (threshold: 0.70) → accept [tier: small]
✓ Final tier: small (2 attempts, 45230ms total, confidence: 0.82) [escalated]

📊 Performance:
   Tokens: 512
   Speed: 11.3 tokens/sec
   Time: 45230ms
```

**Benefits**:
- ✅ Tokens stream in real-time - user sees progress immediately
- ✅ Clear explanation of why micro tier rejected (uncertainty markers, low base confidence)
- ✅ Shows what factors reduce confidence (verbose multi-line breakdown)
- ✅ Tier context shown in square brackets `[micro]`, `[small]`
- ✅ Full cascade transparency - user understands the decision process

## Performance Impact

**Token Forwarding Overhead**:
- Goroutine per cascade attempt (~3 max)
- Redis subscribe + publish per token
- Log entry every 50 tokens
- **Estimated overhead**: <5% of generation time (Redis pub/sub is ~0.1ms)

**Confidence Calculation**:
- Additional string analysis (uncertainty markers, length checks)
- **Estimated overhead**: <1ms per answer (runs once per tier)

**Memory**:
- Token forwarding goroutine: ~8KB stack per attempt
- Rejection explanation strings: ~500 bytes per escalation
- **Total**: <50KB additional memory per cascade

## Testing Strategy

### Unit Tests Needed:
1. **`buildRejectionExplanation()`**:
   - Short answer: "answer too short (<10 chars)"
   - Long answer: "answer too long (2500 chars, penalty: 0.75)"
   - Uncertainty markers: "'I think', 'maybe'"
   - Structured tasks: No length penalties for math/code
   - Multiple factors: Combines all issues

2. **Token Streaming**:
   - Worker publishes tokens to stream:<jobID>
   - Orchestrator forwards to status:<originalJobID>
   - CLI receives and displays immediately
   - Cleanup on context cancellation

### Integration Tests:
1. **Simple Math** (should NOT escalate):
   ```bash
   ./fluxibri ask "What is 9 + 7?"
   # Expected: [micro] tier, 0.84 confidence, no rejection
   ```

2. **Complex Query** (should escalate with verbose logging):
   ```bash
   ./fluxibri ask "What is mathematics?"
   # Expected: 
   #   - Tokens stream in real-time
   #   - Micro rejects with verbose explanation
   #   - Small accepts with full answer
   ```

3. **Timeout Cascade** (verify timeouts work):
   ```bash
   ./fluxibri ask "Explain quantum mechanics in detail"
   # Expected:
   #   - Micro: 53s timeout
   #   - Small: 78s timeout
   #   - Big: 253s timeout
   #   - All timeouts logged
   ```

## Deployment Instructions

### 1. Rebuild Orchestrator & CLI:
```bash
./scripts/quickstart.sh --force-build --prebuild-all
```

**Why complete rebuild required**:
- Token streaming requires orchestrator code update
- CLI needs TOKEN_GENERATED handler
- Docker Compose doesn't pick up code changes without rebuild

### 2. Restart Stack:
```bash
./fluxibri down
./fluxibri up --quick
```

### 3. Verify Deployment:
```bash
# Check orchestrator logs for new token streaming code
docker logs compose-orchestrator-1 2>&1 | grep "TOKEN_FORWARDED"

# Should see: "📝 [TOKEN_FORWARDED] Streaming token to CLI"
```

### 4. Test Token Streaming:
```bash
./fluxibri ask "What is mathematics?"

# Expected output:
# - Tokens appear immediately as generated
# - [micro] prefix on first token
# - Multi-line rejection explanation if escalated
# - Streaming continues after escalation
```

## Rollback Plan

If issues arise, revert these commits:
1. `pkg/orchestrator/worker_cascade.go` (token streaming + verbose rejection)
2. `cmd/fluxibri/commands/statushud.go` (TOKEN_GENERATED handler)

**Quick rollback**:
```bash
git revert <this-commit-hash>
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri down && ./fluxibri up --quick
```

## Future Enhancements

1. **Token Buffering**: Batch tokens every 100ms instead of per-token for lower Redis load
2. **Confidence Trends**: Show confidence trend graph in TUI dashboard
3. **Rejection History**: Store rejection reasons in Redis for debugging
4. **Smart Retry**: If rejection factors indicate "too short answer", don't escalate - just retry with higher max_tokens
5. **User Feedback Loop**: Allow users to rate rejected answers to tune confidence thresholds

## References

- **Workers Token Publishing**: `pkg/simpleworker/simpleworker.go:512-540`
- **Orchestrator Streaming**: `pkg/orchestrator/server.go:1232-1340` (GenerateStream RPC)
- **Redis Pub/Sub Pattern**: Used throughout for real-time events
- **Confidence Calculation Research**: `docs/research/Confidence_Estimation_Research.md`
- **FrugalGPT Cascade**: Chen et al. (2023), "FrugalGPT: How to Use Large Language Models While Reducing Cost and Improving Performance"

## Validation Checklist

- [x] Code compiles without errors
- [x] Imports added correctly (`errors` in worker_cascade.go)
- [x] Token streaming goroutine properly cleans up
- [x] CLI handles TOKEN_GENERATED events
- [x] Verbose rejection explanations built correctly
- [x] Backward compatibility maintained (fallback to simple reason)
- [ ] Full rebuild deployed to Docker
- [ ] Integration test passed: "What is math?" shows streaming + verbose rejection
- [ ] Performance validated: <5% overhead
- [ ] Documentation updated (this file)

## Summary

**What Changed**:
1. ✅ Workers → Orchestrator → CLI token streaming pipeline
2. ✅ Verbose rejection explanations with all confidence factors
3. ✅ Real-time token display in CLI as they generate
4. ✅ Multi-line rejection breakdowns for escalations

**User Impact**:
- **Before**: Silent 30s wait, cryptic rejection messages
- **After**: Live token streaming, detailed rejection explanations

**Next Steps**:
1. Deploy with `./scripts/quickstart.sh --force-build --prebuild-all`
2. Test with `./fluxibri ask "What is math?"`
3. Verify streaming works and rejection reasons are clear
4. Monitor orchestrator logs for token forwarding metrics
