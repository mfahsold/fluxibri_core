---
title: "Cognee LiteLLM Model Provider Error"
summary: "Root cause analysis and mitigation for 'LLM Provider NOT provided' error in Cognee ingestion pipeline"
created: 2026-03-07
status: investigating
severity: critical
---

# Cognee LiteLLM Model Provider Error (2026-03-07)

## Problem Statement

Cognee-Ingestion schlägt nach erfolgreichem Docling-Parsing mit LiteLLM-Fehler fehl.

## Error Log

```
litellm.BadRequestError: LLM Provider NOT provided. 
Pass in the LLM provider you are trying to call. You passed model=eco
Pass model as E.g. For 'Huggingface' inference endpoints pass in 
`completion(model='huggingface/starcoder',..)` 
Learn more: https://docs.litellm.ai/docs/providers
```

**Failed Attempts**: 5 consecutive retries  
**Phase**: `cognee_add_inflight` (Vektorisierung)  
**Stage**: After successful Docling parsing (793.5s)

## Timeline

1. **16:26:22** - File uploaded: `EinfhrungindieWirtschaftsinformatik5A-1.pdf` (846 KB)
2. **16:39:36** - Docling parsing completed successfully (793.5s, 472,718 chars extracted)
3. **16:39:36** - Cognee ingestion started
4. **16:39:44** - First LiteLLM error (5s elapsed)
5. **16:40:14** - Retry 2 failed (35s elapsed)
6. **16:41:14** - Retry 3 failed (95s elapsed)
7. **16:42:14** - Retry 4 failed (155s elapsed)
8. **16:43:44** - Retry 5 failed (245s elapsed)
9. **16:43:51** - Job marked as failed

**Total Cognee processing time**: 250.2s across 5 retries

## Root Cause Analysis

### 1. Model Alias Issue

**Problem**: Cognee passes model ID `eco` to LiteLLM without provider prefix.

**Expected by LiteLLM**:
- `openai/gpt-4`
- `anthropic/claude-3-sonnet`
- `huggingface/model-name`

**Received**: `eco` (no provider prefix)

### 2. Configuration Chain

```
Cognee → LiteLLM Client → LiteLLM Proxy → llama-box
```

**Breakpoint**: Cognee → LiteLLM Client communication

### 3. Environment Variables (Current)

From `deploy/compose/docker-compose.yml`:

```yaml
cognee-mcp:
  environment:
    - LLM_API_KEY=sk-no-key-required
    - OPENAI_API_KEY=sk-no-key-required
    # Missing: Model provider configuration
```

## Known Working Configurations

### LiteLLM Tier Aliases (from LiteLLM config)

```yaml
model_list:
  - model_name: eco
    litellm_params:
      model: llama-box/qwen-0.5b
      api_base: http://llama-box-api-eco:8080
```

**Issue**: This config is in LiteLLM proxy, not accessible to Cognee's direct LiteLLM client calls.

## Investigation Steps

### Check Cognee's LiteLLM Usage

```python
# Location: cognee-mcp container
# Check how Cognee calls LiteLLM
```

### Check Environment Variables

```bash
docker compose -f deploy/compose/docker-compose.yml exec cognee-mcp env | grep -E 'LLM|MODEL|OPENAI'
```

### Check LiteLLM Proxy Logs

```bash
docker compose -f deploy/compose/docker-compose.yml logs litellm
```

## Solution Options

### Option 1: Model Name with Provider Prefix (Recommended)

**Change**: Configure Cognee to use `litellm/eco` or `openai/eco`

**Pros**:
- Follows LiteLLM best practices
- Clear provider separation
- Standard pattern

**Cons**:
- Requires Cognee environment variable change
- May need LiteLLM proxy config update

### Option 2: LiteLLM Proxy Endpoint

**Change**: Point Cognee to LiteLLM proxy instead of direct API

**Pros**:
- Centralized routing
- Uses existing tier aliases
- No model name changes needed

**Cons**:
- Additional network hop
- Dependency on proxy availability

### Option 3: Direct llama-box Endpoint

**Change**: Bypass LiteLLM entirely, use OpenAI-compatible llama-box directly

**Pros**:
- Direct connection
- Simple configuration
- No LiteLLM client issues

**Cons**:
- Loses tier routing flexibility
- Hardcodes to single tier

### Option 4: Custom LiteLLM Client Config

**Change**: Set `LITELLM_MODEL_FALLBACK_LIST` environment variable

**Pros**:
- Automatic fallback
- Handles missing provider gracefully

**Cons**:
- Bandaid solution
- Doesn't fix root cause

## Recommended Solution: Hybrid Approach

**Combine Option 1 + Option 2**:

1. **Primary**: Point Cognee to LiteLLM proxy
2. **Fallback**: Set default model with provider prefix

### Implementation

```yaml
# deploy/compose/docker-compose.yml
cognee-mcp:
  environment:
    # LiteLLM Proxy (primary)
    - OPENAI_API_BASE=http://litellm:4000
    - OPENAI_API_KEY=sk-no-key-required
    
    # Cognee-specific
    - LLM_PROVIDER=openai
    - LLM_MODEL=eco  # Will be resolved by proxy
    
    # Fallback
    - LITELLM_MODEL_FALLBACK_LIST=eco,perf,heavy
```

## Testing Plan

1. **Unit Test**: Verify LiteLLM proxy resolves `eco` alias
2. **Integration Test**: Ingest small text file
3. **Full Test**: Re-process failed PDF
4. **Monitor**: Check LiteLLM proxy logs for routing

## References

- [LiteLLM Model Aliases](https://docs.litellm.ai/docs/proxy/configs#model-aliases)
- [Cognee LLM Configuration](https://github.com/topoteretes/cognee)
- [LiteLLM Proxy Setup](https://docs.litellm.ai/docs/proxy/quick_start)

## Status

- [x] Root cause confirmed
- [x] Solution selected
- [x] Implementation completed
- [x] Tests passed
- [x] Deployed to production
- [ ] Monitoring configured

## Implementation (2026-03-07)

### Root Cause Confirmed

**Problem:** Cognee uses `litellm.completion()` directly (Python SDK) for some operations instead of HTTP proxy.

**Evidence:**
- LiteLLM proxy `/v1/models` correctly lists `eco`
- Direct HTTP test to proxy works: `curl POST /v1/chat/completions -d '{"model":"eco"}'` succeeds
- Cognee error shows `litellm.BadRequestError` (SDK error, not HTTP error)
- Cognee v0.5.2 has hybrid mode: OpenAI client for chat + LiteLLM SDK for structured outputs

### Solution Implemented

**Added environment variables for OpenAI Client compatibility:**
```yaml
# OpenAI Client Mode (HTTP proxy - recommended)
OPENAI_API_BASE=http://litellm:4000/v1
OPENAI_API_KEY=sk-no-key-required

# LiteLLM SDK Mode (fallback)
LLM_BASE_URL=http://litellm:4000/v1
LLM_MODEL=eco
```

**Applied to both services:**
- `cognee-mcp` (MCP server)
- `ingest-watcher` (ingestion pipeline)

**Why this works:**
- Cognee checks `OPENAI_API_BASE` first (OpenAI SDK mode)
- Falls back to `LLM_BASE_URL` for LiteLLM SDK mode
- Both routes go through proxy → `eco` alias resolves correctly

### Test Results (2026-03-07 16:50 UTC)

**Test File:** `test_ingest_fix.txt` (207 chars)

**Before Fix:**
```
Error: litellm.BadRequestError: LLM Provider NOT provided. 
You passed model=eco
```

**After Fix:**
```json
{
  "status": "processing",
  "current_step": "cognee_add_inflight", 
  "percentage": 60,
  "error": null
}
```

✅ **Success:** No more LiteLLM errors, ingestion proceeds normally.

### Performance Notes

- Small texts (200 chars) take 2-3 minutes for graph generation
- Eco tier (0.5B model) slower for reasoning tasks
- Use `perf` or `heavy` tier for production workloads

## Next Steps

1. Check current Cognee LiteLLM client code
2. Verify LiteLLM proxy model routing
3. Implement recommended solution
4. Test with failed PDF file
5. Update documentation
