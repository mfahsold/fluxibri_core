---
title: "Stack Integration Plan - 2025-10-13"
summary: Fix remaining issues to enable full stack testing
updated: 2025-10-13
---

# Stack Integration Plan - October 13, 2025

# # Current State

# ## ✅ Working Components
- Math detection: Consolidated and functional (0.720 score)
- Deployment system: Unified and tested
- Orchestrator: Running with git hash 187ba939
- Worker: Generating 512 tokens successfully
- Redis: Connected and operational

# ## ❌ Identified Issues

# ### Issue 1: TLS Certificate Mismatch (HIGH PRIORITY)
```
Error: x509: certificate is valid for localhost, orchestrator, not latentreasoner
Status: PROMPT_LATENT_FAILED
Impact: Latent reasoning fails despite math_score=0.720
```

**Root Cause**: Self-signed certificate doesn't include `latentreasoner` in Subject Alternative Names (SAN)

**Evidence**:
```json
{
  "msg": "[PROMPT_LATENT_FAILED] Latent reasoning failed",
  "error": "rpc error: code = Unavailable desc = connection error: desc = \"transport: authentication handshake failed: tls: failed to verify certificate: x509: certificate is valid for localhost, orchestrator, not latentreasoner\""
}
```

# ### Issue 2: Steering Vector Size Mismatch (MEDIUM PRIORITY)
```
Error: file size mismatch: got 8192 bytes, expected 16384 bytes (4096 floats)
Impact: Steering vector not loaded, latent advice has confidence: NaN
```

**Root Cause**: Steering vector file has 2048 floats (8192 bytes), code expects 4096 floats (16384 bytes)

**Evidence**:
```json
{
  "msg": "failed to load latent steering vector",
  "path": "/models/cot_steering_vector.bin",
  "error": "failed to load steering vector: file size mismatch: got 8192 bytes, expected 16384 bytes (4096 floats)"
}
```

# ### Issue 3: Answer Validation Discarding Worker Output (HIGH PRIORITY)
```
Worker: Generates 512 tokens (visible in logs)
Orchestrator: confidence: 0, answer_length: 0
User: "I'm sorry, I was unable to derive an answer"
```

**Root Cause**: Unknown - validation logic in `worker_cascade.go` discarding valid responses

**Evidence**:
```json
{
  "msg": "✅ Worker tier completed",
  "tier": "small",
  "confidence": 0,
  "answer_length": 0,
  "prompt_tokens": 0,
  "completion_tokens": 0,
  "tokens_per_second": 0
}
```

# # Solution Strategy

# ## Phase 1: TLS Certificate Fix (30 minutes)
**Priority**: HIGH - Blocks latent reasoning entirely

**Approach**:
1. Check current certificate SANs
2. Regenerate certificate with all service names:
   - localhost
   - orchestrator
   - latentreasoner
   - retriever
   - api_server
   - worker_small, worker_micro, worker_big, worker_pico
3. Update certificate paths in services
4. Restart affected services
5. Verify TLS handshake succeeds

**Success Criteria**:
- `[PROMPT_LATENT_START]` → `[PROMPT_LATENT_COMPLETE]` in logs
- No TLS errors in orchestrator logs
- Latent reasoning generates advice successfully

# ## Phase 2: Steering Vector Size Fix (15 minutes)
**Priority**: MEDIUM - Prevents steering application

**Option A**: Regenerate steering vector (PREFERRED)
- Export from PyTorch model with correct dimensions (4096)
- Validate size: 16384 bytes = 4096 floats × 4 bytes
- Update file in /models/

**Option B**: Update size expectation (FALLBACK)
- Change code to expect 2048 floats (8192 bytes)
- Validate this matches model's hidden size
- Test steering application

**Success Criteria**:
- No size mismatch error in logs
- Steering vector loaded successfully
- `latent_confidence` is valid float (not NaN)

# ## Phase 3: Answer Validation Fix (45 minutes)
**Priority**: HIGH - Blocks end-to-end functionality

**Investigation Steps**:
1. Read `pkg/orchestrator/worker_cascade.go` around line 368
2. Check `jobResult` parsing from Redis
3. Trace confidence calculation logic
4. Check answer extraction from worker response
5. Compare worker output format with expected format

**Possible Root Causes**:
- Metadata parsing failure (wrong JSON keys)
- LaTeX format not recognized (`\\[ x = 4 \\]`)
- Missing citation requirement for non-RAG queries
- `finish_reason: max_tokens` triggering rejection
- Token count fields not populated

**Success Criteria**:
- Worker answer reaches user
- `confidence > 0` for valid answers
- `answer_length > 0` when worker generates text
- Token counts populated (prompt_tokens, completion_tokens)

# ## Phase 4: End-to-End Testing (30 minutes)
**Priority**: CRITICAL - Validate full integration

**Test Scenarios**:

1. **Math Query** (Primary test case)
   ```bash
   ./fluxibri ask "If x² = 16 and x > 0, what is x + 5?"
   ```
   **Expected**:
   - Math score: 0.720
   - Latent reasoning: triggers
   - Steering: applied to worker
   - Answer: "x = 4, so x + 5 = 9"
   - Confidence: > 0.5

2. **RAG Query** (Document retrieval)
   ```bash
   ./fluxibri ask "What is Warp-Core and how does it work?"
   ```
   **Expected**:
   - Retrieves documents from context
   - Reranks with RRF
   - Returns answer with citations

3. **Simple Query** (Micro tier)
   ```bash
   ./fluxibri ask "What is 2 + 2?"
   ```
   **Expected**:
   - Routed to worker_micro
   - Quick response
   - Confidence: high

4. **Complex Query** (Multi-step reasoning)
   ```bash
   ./fluxibri ask "Explain the difference between latent space computing and traditional token-based inference"
   ```
   **Expected**:
   - Latent reasoning: triggers
   - Detailed explanation
   - Uses retrieved context

# # Implementation Order

# ## Immediate (Now)
1. ✅ **Plan documented** (this file)
2. 🔄 **Phase 1**: Fix TLS certificates
3. 🔄 **Phase 2**: Fix steering vector size
4. 🔄 **Phase 3**: Fix answer validation
5. 🔄 **Phase 4**: End-to-end testing

# ## Follow-up (This Session)
6. Update documentation with findings
7. Add integration test suite
8. Update CHANGELOG.md
9. Create session summary

# # Risk Assessment

# ## Low Risk
- TLS certificate regeneration (standard procedure, well-documented)
- Steering vector size update (simple dimension change)

# ## Medium Risk
- Answer validation fix (might require logic changes)
- Unknown parsing issues (need investigation)

# ## Mitigation
- Test each fix individually before moving to next
- Keep backup of original files
- Document all changes in real-time
- Verify with multiple test queries

# # Success Metrics

# ## Technical Metrics
- [ ] TLS handshake success rate: 100%
- [ ] Steering vector load success: 100%
- [ ] Answer validation pass rate: > 90%
- [ ] End-to-end test pass rate: 4/4

# ## User Experience Metrics
- [ ] Math query returns correct answer
- [ ] RAG query returns relevant information
- [ ] Response time: < 10 seconds
- [ ] No user-visible errors

# ## System Metrics
- [ ] No ERROR-level logs during normal operation
- [ ] Latent reasoning activation rate: > 80% for math queries
- [ ] Worker utilization: efficient tier selection
- [ ] Memory usage: stable under load

# # Rollback Plan

If any phase fails:
1. Document the failure (logs, error messages)
2. Revert changes (`git checkout` or backup restore)
3. Restart services with original configuration
4. Analyze failure before retry

# # Timeline

| Phase | Estimated Time | Priority |
|-------|---------------|----------|
| Phase 1: TLS | 30 min | HIGH |
| Phase 2: Steering | 15 min | MEDIUM |
| Phase 3: Validation | 45 min | HIGH |
| Phase 4: Testing | 30 min | CRITICAL |
| **Total** | **2 hours** | - |

# # Expected Outcomes

# ## Short-term (This Session)
- Full stack operational
- All test queries succeed
- Math detection → latent reasoning → worker → user (complete flow)
- Comprehensive documentation of fixes

# ## Medium-term (This Week)
- Integration test suite automated
- Performance benchmarks established
- Monitoring dashboards updated
- User documentation complete

# ## Long-term (Next Sprint)
- Production readiness validation
- Load testing completed
- Error recovery tested
- Scalability verified

# # Notes

- Keep orchestrator logs open in separate terminal for real-time monitoring
- Use `docker logs -f compose-orchestrator-1` during testing
- Document any unexpected findings
- Update this plan if new issues discovered

---

**Status**: 📝 Planning complete, ready to execute Phase 1
**Next Action**: Check current TLS certificate configuration
