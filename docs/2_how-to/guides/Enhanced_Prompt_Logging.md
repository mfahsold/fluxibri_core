---
title: "Enhanced Prompt Logging System"
updated: 2026-01-09
---

# Enhanced Prompt Logging System

# # Overview

The Fluxibri orchestrator now includes comprehensive prompt status
logging to track queries from initial receipt through final response.
Each stage is tagged with a unique `[PROMPT_*]` identifier for easy
grepping and monitoring.

# # Logging Stages

# ## 1. **\[PROMPT_START\]** - Query Received

Initial receipt of user query.

**Fields**: - `session_id`: Unique session identifier - `query_length`:
Length of the original query in characters - `query_preview`: First 100
characters of the query

**Example**:

``` json
{
  "msg": "[PROMPT_START] Query received",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "query_length": 81,
  "query_preview": "If I have 15 apples and give away 7, then buy 23 more, how many apples do I have?"
}
```

# ## 2. **\[PROMPT_PREPROCESSED\]** - Query Prepared

After preprocessing (planning, task detection, CoT injection).

**Fields**: - `session_id`: Session identifier - `original_length`:
Original query length - `prepared_length`: Length after preprocessing -
`has_plan`: Whether a query plan was generated - `plan_summary`: Details
of the query plan (if generated)

**Example**:

``` json
{
  "msg": "[PROMPT_PREPROCESSED] Query prepared",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "original_length": 81,
  "prepared_length": 81,
  "has_plan": true,
  "plan_summary": "&{CanonicalQuestion:... Coverage:1 Confidence:1}"
}
```

# ## 3. **\[PROMPT_RETRIEVAL_SUCCESS\]** / **\[PROMPT_RETRIEVAL_FAILED\]** - Document Retrieval

After retrieving context documents from Warp-Core.

**Success Fields**: - `session_id`: Session identifier - `doc_count`:
Number of documents retrieved

**Failure Fields**: - `session_id`: Session identifier - `query`: The
query that failed - `error`: Error message

**Example (Success)**:

``` json
{
  "msg": "[PROMPT_RETRIEVAL_SUCCESS] Documents retrieved",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "doc_count": 8
}
```

# ## 4. **\[PROMPT_RERANKING\]** / **\[PROMPT_RERANKED\]** - Document Reranking

When reranking is enabled (RERANK_ENABLE=1).

**Start Fields**: - `session_id`: Session identifier - `provider`:
Reranking provider (rrf, overlap, onnx, llama-server) - `doc_count`:
Documents before reranking

**Complete Fields**: - `session_id`: Session identifier -
`final_doc_count`: Documents after reranking

**Example**:

``` json
{
  "msg": "[PROMPT_RERANKING] Reranking documents",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "provider": "rrf",
  "doc_count": 8
}
```

# ## 5. **\[PROMPT_COMPLEXITY\]** - Complexity Evaluation

After evaluating query complexity and latent reasoning decision.

**Fields**: - `session_id`: Session identifier - `complexity`: simple \|
medium \| hard - `use_latent`: Whether latent reasoning will be
attempted - `latent_reason`: Reason for latent decision

**Example**:

``` json
{
  "msg": "[PROMPT_COMPLEXITY] Complexity evaluated",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "complexity": "medium",
  "use_latent": true,
  "latent_reason": "reasoning-preprocessing"
}
```

# ## 6. **\[PROMPT_LATENT_START\]** - Latent Reasoning Started

When latent reasoning is initiated.

**Fields**: - `session_id`: Session identifier - `query_preview`: First
100 characters of query

**Example**:

``` json
{
  "msg": "[PROMPT_LATENT_START] Starting latent reasoning",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "query_preview": "If I have 15 apples and give away 7, then buy 23 more, how many apples do I have?"
}
```

# ## 7. **\[PROMPT_LATENT_SUCCESS\]** / **\[PROMPT_LATENT_FAILED\]** - Latent Reasoning Result

**Success Fields**: - `session_id`: Session identifier - `has_answer`:
Whether latent reasoner produced an answer - `confidence`: Confidence
score (0.0-1.0)

**Failure Fields**: - `session_id`: Session identifier - `query`: The
query that failed - `error`: Error message

**Example (Failed - service unavailable)**:

``` json
{
  "level": "warn",
  "msg": "[PROMPT_LATENT_FAILED] Latent reasoning failed",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "query": "If I have 15 apples and give away 7, then buy 23 more, how many apples do I have?",
  "error": "rpc error: code = Unavailable desc = connection error: desc = \"error reading server preface: EOF\""
}
```

# ## 8. **\[PROMPT_STEERING\]** - Steering Advice Generated

When activation steering advice is available (if local reasoner
enabled).

**Fields**: - `session_id`: Session identifier - `layer_start`: First
layer for steering - `layer_end`: Last layer for steering - `gain`:
Steering strength - `vector_size`: Size of steering vector

**Example**:

``` json
{
  "msg": "[PROMPT_STEERING] Steering advice generated",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "layer_start": 10,
  "layer_end": 22,
  "gain": 0.15,
  "vector_size": 4096
}
```

# ## 9. **\[PROMPT_LATENT_ACCEPTED\]** - Latent Answer Accepted

When latent reasoning answer meets acceptance threshold.

**Fields**: - `session_id`: Session identifier - `confidence`:
Confidence score that met threshold - `threshold`: Acceptance
threshold - `answer_length`: Length of latent answer

**Example**:

``` json
{
  "msg": "[PROMPT_LATENT_ACCEPTED] Latent answer accepted",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "confidence": 0.92,
  "threshold": 0.85,
  "answer_length": 450
}
```

# ## 10. **\[PROMPT_CASCADE_START\]** - Worker Cascade Started

When worker cascade is initiated (latent answer not accepted or
unavailable).

**Fields**: - `session_id`: Session identifier - `complexity`: Query
complexity level - `doc_count`: Number of context documents -
`has_latent_advice`: Whether steering advice is available

**Example**:

``` json
{
  "msg": "[PROMPT_CASCADE_START] Starting worker cascade",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "complexity": "medium",
  "doc_count": 8,
  "has_latent_advice": false
}
```

# ## 11. **\[PROMPT_CASCADE_COMPLETE\]** / **\[PROMPT_CASCADE_FAILED\]** - Cascade Result

**Success Fields**: - `session_id`: Session identifier - `job_id`:
Worker job identifier - `worker_tier`: Worker tier that completed
(micro/small/big) - `confidence`: Confidence score - `escalated`:
Whether job was escalated to higher tier

**Failure Fields**: - `session_id`: Session identifier - `job_id`:
Worker job identifier - `error`: Error message

**Example (Success)**:

``` json
{
  "msg": "[PROMPT_CASCADE_COMPLETE] Cascade execution complete",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "job_id": "5de06630-3e31-446d-b54e-a424fc3cd936",
  "worker_tier": "small",
  "confidence": 0.87,
  "escalated": false
}
```

# ## 12. **\[PROMPT_COMPLETE\]** - Final Answer Generated

Query processing complete.

**Fields**: - `session_id`: Session identifier - `complexity`: Query
complexity - `use_latent`: Whether latent reasoning was attempted -
`latent_reason`: Reason for latent decision - `final_tier`: Tier that
produced answer (latent\|micro\|small\|big) - `final_confidence`: Final
confidence score - `answer_length`: Length of final answer

**Example**:

``` json
{
  "msg": "[PROMPT_COMPLETE] Query answered",
  "session_id": "5644e7e3-8591-4282-adf6-ba42dde16e2a",
  "complexity": "medium",
  "use_latent": true,
  "latent_reason": "reasoning-preprocessing",
  "final_tier": "small",
  "final_confidence": 0.87,
  "answer_length": 320
}
```

# # Usage Examples

# ## Grep for Specific Session

``` bash
docker logs compose-orchestrator-1 2>&1 | grep "session_id.*5644e7e3-8591"
```

# ## Track All Prompts

``` bash
docker logs compose-orchestrator-1 2>&1 | grep "\[PROMPT_"
```

# ## Monitor Failures

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "\[PROMPT_.*FAILED"
```

# ## Track Latent Reasoning

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "\[PROMPT_LATENT"
```

# ## Monitor Cascade Escalations

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "escalated.*true"
```

# ## Real-time Monitoring

``` bash
docker logs -f compose-orchestrator-1 2>&1 | grep --line-buffered "\[PROMPT_"
```

# # Performance Monitoring

# ## Track Query Latency

The logging includes timing information at various stages:

1.  **Retrieval duration**: `warp retrieval completed` → `duration_ms`
2.  **Tier latency**: `Worker tier completed` → `tier_latency_ms`
3.  **Total elapsed**: `total_elapsed_ms` in cascade logs
4.  **Request duration**: Final interceptor log shows total time

# ## Example Analysis

``` bash
# Get all prompt start and complete events
docker logs compose-orchestrator-1 2>&1 | \
  grep -E "\[PROMPT_(START|COMPLETE)" | \
  jq -r '[.timestamp, .session_id, .msg] | @tsv'
```

# # Integration with Metrics

The enhanced logging complements the existing Prometheus metrics: -
`prompt_complexity_total`: Complexity distribution -
`latent_reasoning_decisions_total`: Latent usage stats -
`cascade_escalations_total`: Worker tier escalations -
`prompt_processing_duration_seconds`: End-to-end latency

# # Troubleshooting

# ## Common Issues

**Issue**: No latent reasoning logs appear **Cause**:
`LATENT_REASONER_ENABLED=0` or latent reasoner service unavailable
**Solution**: Check `.env` and verify latent reasoner container is
running

**Issue**: All queries go to cascade (no latent acceptance) **Cause**:
Latent confidence below threshold **Debug**: Check
`[PROMPT_LATENT_SUCCESS]` confidence vs threshold

**Issue**: High cascade escalation rate **Cause**: Confidence thresholds
too high or worker_micro underperforming **Solution**: Review confidence
values in `[PROMPT_CASCADE_COMPLETE]` logs

# # Configuration

# ## Environment Variables

``` bash
# Latent reasoning system
LATENT_REASONER_ENABLED=1

# Latent acceptance threshold
LATENT_ACCEPTANCE_THRESHOLD=0.85

# Reranking
RERANK_ENABLE=1
RERANK_PROVIDER=rrf

# Complexity thresholds (internal)
COMPLEXITY_MATH_THRESHOLD=0.3
COMPLEXITY_REASONING_THRESHOLD=0.3
```

# # Future Enhancements

Planned improvements to logging system: - \[ \] Structured metrics
extraction from logs - \[ \] Automatic anomaly detection (high failure
rates) - \[ \] Performance regression alerts - \[ \] Session replay
capability - \[ \] Distributed tracing integration (OpenTelemetry)

------------------------------------------------------------------------

**Last Updated**: 2025-10-13 **Related Documentation**: -
`docs/2_how-to/guides/Latent_Steering_Implementation_Summary.md` -
`docs/2_how-to/guides/Testing_Enhanced_Cascade.md` -
`docs/4_explanation/architecture/Query_Processing_Pipeline.md`
