---
title: "API Citations HTTP Implementation"
summary: "HTTP API now returns web research citations in /v1/chat/completions responses"
updated: 2025-10-15
---

# API Citations HTTP Implementation (2025-10-15)

## Problem Statement

The web research module (`pkg/webresearch`) successfully collected source URLs, titles, and citation metadata, but this information was **not exposed in API responses**. Users had no way to verify which sources informed an answer, creating transparency and trust issues.

**Root Cause**: 
- API server used `Generate()` endpoint which lacks context retrieval
- `GenerateResponse` proto has no citation fields
- Citations existed in orchestrator but were discarded before HTTP response

## Solution Overview

**Phase 1**: Quick HTTP implementation for immediate testability (this fix)
**Phase 2**: gRPC proto extension for production (planned)

### Implementation Strategy

Instead of extending `GenerateResponse` proto (which requires schema migration), we:

1. **Switched endpoint**: `/v1/chat/completions` now uses `Ask()` instead of `Generate()`
2. **Leveraged existing data**: `Ask()` already returns `QueryResponse.RetrievedDocs` with citation metadata
3. **Extracted citations**: Created `extractCitations()` to parse Document metadata JSON
4. **Extended HTTP response**: Added `sources` array to response (backward compatible)

## Technical Changes

### File: `cmd/api_server/main.go`

#### 1. Created Orchestrator Client

```go
// Before: Only LLMServiceClient (for Generate)
client := pb.NewLLMServiceClient(conn)

// After: Added OrchestratorClient (for Ask)
client := pb.NewLLMServiceClient(conn)
orchClient := pb.NewOrchestratorClient(conn) // For Ask endpoint with citations
```

**Purpose**: Separate client for Ask endpoint to access RetrievedDocs.

#### 2. Switched /v1/chat/completions to Ask()

```go
// Before: Used Generate (no context)
gReq := &pb.GenerateRequest{
    Prompt:      prompt,
    MaxTokens:   int32(req.MaxTokens),
    Temperature: req.Temperature,
    Role:        role,
}
res, err := client.Generate(c, gReq)

// After: Use Ask (includes RetrievedDocs with citations)
askReq := &pb.QueryRequest{
    QueryText: prompt,
    TopK:      10, // reasonable default for context retrieval
}
res, err := orchClient.Ask(c, askReq)
```

**Impact**: 
- Enables full orchestrator pipeline (preprocessing, retrieval, latent reasoning, web research)
- **Note**: Ask() does MORE than Generate() - includes context retrieval, planner/critic, latent reasoning
- Streaming still uses Generate() (no citation support yet - future work)

#### 3. Created extractCitations() Function

```go
func extractCitations(docs []*pb.Document) []map[string]any {
    // Parse Document.Metadata JSON
    // Extract: url, title, provider, score
    // Return: Array of source objects
}
```

**Metadata Structure** (from `pkg/orchestrator/server.go:convertWebPackToDocs()`):
```json
{
  "title": "Machine Learning - Wikipedia",
  "url": "https://en.wikipedia.org/wiki/Machine_learning",
  "score": 0.92,
  "provider": "searxng",
  "generated_at": "2025-10-15T22:30:15Z"
}
```

**Extracted Source Object**:
```json
{
  "doc_id": "web:0",
  "type": "web",
  "url": "https://en.wikipedia.org/wiki/Machine_learning",
  "title": "Machine Learning - Wikipedia",
  "provider": "searxng",
  "score": 0.92
}
```

#### 4. Extended HTTP Response

```go
// Before
reply := map[string]any{
    "choices": []map[string]any{{
        "message": map[string]string{"role": "assistant", "content": res.GetOutputText()},
        "finish_reason": "stop",
        "index": 0,
    }},
}

// After
sources := extractCitations(res.GetRetrievedDocs())
reply := map[string]any{
    "choices": []map[string]any{{
        "message": map[string]string{"role": "assistant", "content": res.GetAnswerText()},
        "finish_reason": "stop",
        "index": 0,
    }},
}
if len(sources) > 0 {
    reply["sources"] = sources
}
```

**Backward Compatibility**: `sources` field only added when citations present.

## Response Examples

### Before (No Citations)

```json
{
  "choices": [{
    "message": {"role": "assistant", "content": "Machine learning is..."},
    "finish_reason": "stop",
    "index": 0
  }]
}
```

### After (With Web Research Citations)

```json
{
  "choices": [{
    "message": {"role": "assistant", "content": "Machine learning is..."},
    "finish_reason": "stop",
    "index": 0
  }],
  "sources": [
    {
      "doc_id": "web:0",
      "type": "web",
      "url": "https://en.wikipedia.org/wiki/Machine_learning",
      "title": "Machine Learning - Wikipedia",
      "provider": "searxng",
      "score": 0.92
    },
    {
      "doc_id": "web:1",
      "type": "web",
      "url": "https://arxiv.org/abs/1234.5678",
      "title": "Deep Learning Paper",
      "provider": "searxng",
      "score": 0.85
    }
  ]
}
```

## Testing Strategy

### 1. Basic Query (No Web Research)

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

**Expected**: Response WITHOUT `sources` field (backward compatible).

### 2. Web Research Query

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "What is machine learning?"}]
  }'
```

**Expected** (if `WEB_RESEARCH_ENABLED=1`):
- Response WITH `sources` array
- Sources contain URLs, titles from web search
- Provider field matches configured web research provider

### 3. Local Context Only

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Explain the warp-core index"}]
  }'
```

**Expected**:
- Response WITH `sources` array
- Sources have `type: "context"` (local documents, no provider)
- doc_id format varies based on retriever

## Known Limitations (Future Work)

### 1. Streaming Not Supported

**Current**: Streaming (`"stream": true`) still uses `Generate()` - **no citations**

**Reason**: `GenerateStream` proto lacks citation fields

**Future**: Extend streaming proto or implement SSE citation events

### 2. No Citation Deduplication

**Issue**: Multiple documents from same URL create duplicate sources

**Future**: Deduplicate by URL, merge scores

### 3. No Inline Citation Markers

**Current**: Sources listed at top level, not linked to specific text spans

**Future**: Add citation markers like `[1]`, `[2]` in response text

### 4. Generate() Endpoint Unchanged

**Impact**: Direct calls to `client.Generate()` (e.g., from CLI `fluxibri prompt`) don't get citations

**Future**: Extend `GenerateResponse` proto or deprecate Generate in favor of Ask

## Migration Impact

### Breaking Changes

**None** - Backward compatible:
- Existing clients ignore `sources` field
- Response structure unchanged (added optional field)

### Behavioral Changes

**Important**: `/v1/chat/completions` now uses full orchestrator pipeline:
- **Before**: Direct inference (Generate)
- **After**: Preprocessing → Retrieval → Latent Reasoning → Web Research → Inference (Ask)

**Performance Impact**:
- Additional latency from retrieval (~100-500ms)
- Web research adds 2-5s when triggered
- **Trade-off**: Better answers with source attribution vs raw speed

**Opt-out**: Not currently supported - consider adding `?skip_retrieval=1` query param if needed

## Observability

### Logs to Monitor

1. **Orchestrator logs** (web research triggered):
   ```
   INFO webresearch augmentation successful
        query="machine learning"
        provider="searxng"
        snippet_count=5
        source_urls=["https://...", ...]
        source_titles=["Title 1", ...]
   ```

2. **API server logs** (citations extracted):
   ```
   INFO /v1/chat/completions sources_extracted=3 type=web
   ```

### Metrics

**Existing**:
- `planner_critic_revisions` - Increments when web research triggered

**Future** (recommended):
- `api_citations_returned_total{type}` - Counter by citation type (web/local)
- `api_citations_per_request` - Histogram of citation count

## References

- **Analysis**: `docs/technical/analysis/Web_Research_Citation_Analysis.md`
- **Web Research Setup**: `docs/technical/guides/Web_Research_Setup.md`
- **Orchestrator Implementation**: `pkg/orchestrator/server.go:1447-1580` (augmentWithWebResearch, convertWebPackToDocs)
- **Proto Definitions**: `proto/fluxibri/orchestrator/grpc_api.proto`

## Next Steps (Roadmap)

### Phase 2: gRPC Citation Extension (Production)

- [ ] Extend `GenerateResponse` proto with `repeated CitationMetadata sources`
- [ ] Add `CitationMetadata` message (url, title, provider, score, doc_id)
- [ ] Implement citation extraction in orchestrator `Generate()` method
- [ ] Update streaming proto for citation events
- [ ] Migrate API server to use extended Generate (keep Ask as alternative)

### Phase 3: Citation Enhancements

- [ ] Inline citation markers (`[1]`, `[2]`) in response text
- [ ] Citation deduplication by URL
- [ ] Citation confidence scoring
- [ ] Citation type detection (Wikipedia, arXiv, news, docs)
- [ ] Citation snippet preview
- [ ] Citation freshness indicator (timestamp)

## Validation Checklist

- [x] Code compiles without errors
- [x] `extractCitations()` handles empty docs array
- [x] `extractCitations()` handles missing metadata
- [x] `extractCitations()` handles malformed JSON gracefully
- [x] Response backward compatible (sources optional)
- [ ] Test with web research query (requires WEB_RESEARCH_ENABLED=1)
- [ ] Test without web research (local context only)
- [ ] Test with no context (sources array absent)
- [ ] Verify streaming still works (no citations expected)
- [ ] Update docs/technical/reference/API_Documentation.md with sources field

## Author Notes

**Implementation Date**: 2025-10-15  
**Reason**: User requested web research citation visibility for transparency  
**Approach**: Quick HTTP fix using Ask() to unblock testing; gRPC extension planned for production

**Trade-offs**:
- ✅ **Fast**: Leverages existing Ask() endpoint, no proto changes
- ✅ **Safe**: Backward compatible, optional field
- ⚠️ **Behavioral**: Ask() does more than Generate() (retrieval, reasoning)
- ⚠️ **Streaming**: Not supported yet (requires proto extension)

**Recommendation**: Use this for testing, plan gRPC extension for production deployment.
