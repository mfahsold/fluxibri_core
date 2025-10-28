# Web Research Citation & Source URL Analysis

**Date**: 2025-10-15 **Analyst**: AI Agent (GitHub Copilot) **Scope**:
Web Research Module, API Server, Citation Handling

------------------------------------------------------------------------

# # Executive Summary

# ## Findings

🔴 **CRITICAL ISSUE IDENTIFIED**: Web research citations and source URLs
are **NOT exposed in the API response**.

**Current State**: - ✅ Web research module **collects** citations and
source URLs - ✅ Citations are **stored** in Document metadata (JSON) -
❌ Citations are **NOT logged** in API responses - ❌ Source URLs are
**NOT returned** to end users - ❌ API only returns `output_text` field
(plain text answer)

**Impact**: - **Transparency**: Users cannot verify web research
sources - **Trust**: No way to fact-check AI-generated content from
web - **Attribution**: Violates best practices for citing web sources -
**Debugging**: Impossible to trace which web sources influenced the
answer

------------------------------------------------------------------------

# # Current Implementation Analysis

# ## 1. Web Research Data Flow

# ### Stage 1: Search & Extraction ✅ WORKING

**Location**: `pkg/web/searxng/client.go`,
`pkg/web/extract/readability.go`

``` go
// SearchResult captures metadata
type SearchResult struct {
    Title       string  `json:"title"`
    URL         string  `json:"url"`      // ✅ URL captured
    Content     string  `json:"content"`
    Category    string  `json:"category"`
    Engine      string  `json:"engine"`
    Score       float64 `json:"score"`
    PublishedAt string  `json:"publishedDate"`
}
```

**Status**: ✅ URLs and metadata are captured correctly

------------------------------------------------------------------------

# ### Stage 2: Context Pack Assembly ✅ WORKING

**Location**: `pkg/webresearch/types.go`

``` go
// Snippet represents a focused chunk of text
type Snippet struct {
    Text       string
    SourceURL  string  // ✅ Source URL preserved
    Title      string
    Score      float32
    StartIndex int
}

// Citation captures attribution metadata
type Citation struct {
    URL         string      // ✅ Citation URL
    Title       string
    Authors     []string
    PublishedAt *time.Time
    SiteName    string
}

// ContextPack combines snippets with citations
type ContextPack struct {
    Query       string
    GeneratedAt time.Time
    Snippets    []Snippet    // ✅ Contains source URLs
    Citations   []Citation   // ✅ Contains full citation metadata
    Provider    string
    Notes       map[string]string
}
```

**Status**: ✅ All citation data is preserved in ContextPack

------------------------------------------------------------------------

# ### Stage 3: Document Conversion ✅ WORKING

**Location**: `pkg/orchestrator/server.go:1502-1534`

``` go
func convertWebPackToDocs(pack webresearch.ContextPack, offset int) []*pb.Document {
    // ...
    for i, snippet := range pack.Snippets {
        meta := map[string]any{
            "title":        snippet.Title,
            "url":          snippet.SourceURL,     // ✅ URL in metadata
            "score":        snippet.Score,
            "provider":     pack.Provider,
            "generated_at": pack.GeneratedAt.Format(time.RFC3339),
        }

        // Add citation metadata
        if i < len(pack.Citations) {
            cite := pack.Citations[i]
            if cite.URL != "" {
                meta["citation_url"] = cite.URL     // ✅ Citation URL
            }
            if cite.Title != "" {
                meta["citation_title"] = cite.Title
            }
            if len(cite.Authors) > 0 {
                meta["authors"] = cite.Authors
            }
            if cite.SiteName != "" {
                meta["site_name"] = cite.SiteName
            }
            if cite.PublishedAt != nil {
                meta["published_at"] = cite.PublishedAt.Format(time.RFC3339)
            }
        }

        // Serialize to JSON
        payload, err := json.Marshal(meta)

        // Store in Document
        result = append(result, &pb.Document{
            DocId:    fmt.Sprintf("web:%d", offset+i),
            Content:  strings.TrimSpace(snippet.Text),
            Metadata: string(payload),  // ✅ All metadata stored as JSON string
        })
    }
    return result
}
```

**Status**: ✅ Citations are stored in Document.Metadata as JSON

**Example Metadata**:

``` json
{
  "title": "Machine Learning Basics - Wikipedia",
  "url": "https://en.wikipedia.org/wiki/Machine_learning",
  "score": 0.87,
  "provider": "searxng",
  "generated_at": "2025-10-15T22:30:15Z",
  "citation_url": "https://en.wikipedia.org/wiki/Machine_learning",
  "citation_title": "Machine Learning Basics",
  "authors": ["Wikipedia Contributors"],
  "site_name": "Wikipedia",
  "published_at": "2025-10-10T10:00:00Z"
}
```

------------------------------------------------------------------------

# ### Stage 4: Job Result Assembly ❌ **PROBLEM HERE**

**Location**: `pkg/orchestrator/server.go:86-93`

``` go
// jobResult is the payload returned by a worker.
type jobResult struct {
    Output           string  `json:"output"`           // ✅ Text answer
    PromptTokens     int     `json:"prompt_tokens"`
    CompletionTokens int     `json:"completion_tokens"`
    TotalTokens      int     `json:"total_tokens"`
    TokensPerSecond  float64 `json:"tokens_per_second"`
    GenerationMS     float64 `json:"generation_ms"`
    // ❌ NO FIELD FOR CITATIONS OR SOURCE DOCUMENTS
}
```

**Problem**: Document metadata is **discarded** after worker generates
answer

------------------------------------------------------------------------

# ### Stage 5: gRPC Response ❌ **PROBLEM HERE**

**Location**: `proto/fluxibri/orchestrator/grpc_api.proto:78-81`

``` protobuf
message GenerateResponse {
  string output_text = 1;  // ✅ Text answer
  bool eos = 2;            // ✅ End-of-stream flag
  // ❌ NO FIELD FOR retrieved_docs
  // ❌ NO FIELD FOR citations
  // ❌ NO FIELD FOR sources
}
```

**Problem**: Proto definition doesn't include citation fields

**Comparison with `QueryResponse`** (different endpoint):

``` protobuf
message QueryResponse {
  string answer_text = 1;               // ✅ Answer
  repeated Document retrieved_docs = 2; // ✅ HAS documents field!
  string session_id = 3;
}
```

**Note**: The `Ask()` RPC **does** return documents, but
`/v1/chat/completions` uses `Generate()` which doesn't.

------------------------------------------------------------------------

# ### Stage 6: API Server Response ❌ **PROBLEM HERE**

**Location**: `cmd/api_server/main.go:362-373`

``` go
res, err := client.Generate(c, gReq)
if err != nil {
    ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
    return
}

reply := map[string]any{
    "choices": []map[string]any{{
        "message":       map[string]string{
            "role":    "assistant",
            "content": res.GetOutputText()  // ✅ Only text content
        },
        "finish_reason": "stop",
        "index":         0,
        // ❌ NO 'sources' field
        // ❌ NO 'citations' field
        // ❌ NO 'retrieved_docs' field
    }},
}
```

**Problem**: API response only includes text, no metadata

------------------------------------------------------------------------

# ## 2. Logging Analysis

# ### Orchestrator Logging ⚠️ PARTIAL

**Location**: `pkg/orchestrator/server.go:1466-1475`

``` go
pack, err := s.webResearch.Research(ctx, webresearch.QueryRequest{
    Query: query,
    TopK: topK,
    Tier: s.webResearchTier
})

logQuery := truncateQueryForLog(query)
if err != nil {
    logging.Logger.Sugar().Warnw("webresearch augmentation failed",
        "query", logQuery,
        "error", err)  // ⚠️ Logs errors but not success details
    return docs, nil
}

if len(pack.Snippets) == 0 {
    logging.Logger.Sugar().Infow("webresearch returned no snippets",
        "query", logQuery,
        "provider", strings.TrimSpace(pack.Provider))  // ⚠️ Logs provider but not URLs
    return docs, nil
}
```

**Issues**: - ✅ Logs query and provider - ❌ Does **NOT** log source
URLs - ❌ Does **NOT** log citation titles - ❌ Does **NOT** log which
snippets were used - ❌ Debug-level logging only shows URL in
`buildSearchURL()`

# ### API Server Logging ❌ NONE

**Location**: `cmd/api_server/main.go`

``` go
// NO logging of web research sources or citations
```

**Issue**: API server doesn't log when web research was used

------------------------------------------------------------------------

# # Critical Problems Identified

# ## 1. ❌ No Source Attribution in API Response

**Problem**: Users receive AI-generated text with no way to verify
sources

**Example Current Response**:

``` json
{
  "choices": [{
    "message": {
      "role": "assistant",
      "content": "Machine learning is a type of AI that learns from data..."
    },
    "finish_reason": "stop"
  }]
}
```

**What's Missing**: - No indication that web research was used - No URLs
to source documents - No way to fact-check the answer

------------------------------------------------------------------------

# ## 2. ❌ Metadata Lost in Translation

**Problem**: Rich metadata is collected but discarded

**Data Flow**:

    Web Search → ContextPack (URLs, citations, authors)
              → Document.Metadata (JSON with all data)
              → Prompt to LLM
              → jobResult (text only) ❌ METADATA LOST HERE
              → GenerateResponse (text only)
              → API Response (text only)

**Root Cause**: 1. `jobResult` struct doesn't have a field for source
documents 2. `GenerateResponse` proto doesn't have a field for citations
3. API response doesn't include citation data

------------------------------------------------------------------------

# ## 3. ❌ Insufficient Logging

**Problem**: No audit trail of web sources used

**Current Logging**:

    INFO  webresearch returned no snippets  query="machine learning"  provider="searxng"

**What's Missing**:

    INFO  webresearch returned 5 snippets  query="machine learning"  provider="searxng"
          sources=[
            "https://en.wikipedia.org/wiki/Machine_learning",
            "https://scikit-learn.org/stable/",
            "https://www.tensorflow.org/tutorials"
          ]
          titles=["Machine Learning - Wikipedia", "Scikit-learn", "TensorFlow Tutorials"]

------------------------------------------------------------------------

# ## 4. ❌ Proto Schema Mismatch

**Problem**: Different RPC methods have inconsistent response schemas

**Inconsistency**: - `Ask()` RPC returns `QueryResponse` with
`repeated Document retrieved_docs` ✅ - `Generate()` RPC returns
`GenerateResponse` with NO document field ❌

**Impact**: `/v1/chat/completions` (uses `Generate()`) cannot return
sources

------------------------------------------------------------------------

# # Proposed Solutions

# ## Solution 1: Extend Proto Schema (Recommended)

# ### Step 1: Update `GenerateResponse` Proto

**File**: `proto/fluxibri/orchestrator/grpc_api.proto`

``` protobuf
message GenerateResponse {
  string output_text = 1;
  bool eos = 2;

  // NEW: Add source documents and citations
  repeated Document retrieved_docs = 3;
  CitationMetadata citations = 4;
}

message CitationMetadata {
  repeated string source_urls = 1;
  repeated string titles = 2;
  string provider = 3;  // "searxng", "brave", "warp"
  int32 web_research_count = 4;
  int32 local_context_count = 5;
}
```

**Rationale**: Matches the pattern used in `QueryResponse`

------------------------------------------------------------------------

# ### Step 2: Update `jobResult` Struct

**File**: `pkg/orchestrator/server.go`

``` go
type jobResult struct {
    Output           string       `json:"output"`
    PromptTokens     int          `json:"prompt_tokens"`
    CompletionTokens int          `json:"completion_tokens"`
    TotalTokens      int          `json:"total_tokens"`
    TokensPerSecond  float64      `json:"tokens_per_second"`
    GenerationMS     float64      `json:"generation_ms"`

    // NEW: Add source documents
    SourceDocuments  []SourceDoc  `json:"source_documents,omitempty"`
}

type SourceDoc struct {
    DocID    string `json:"doc_id"`
    Title    string `json:"title"`
    URL      string `json:"url"`
    Provider string `json:"provider"`
    Score    float32 `json:"score,omitempty"`
}
```

------------------------------------------------------------------------

# ### Step 3: Populate Sources in Orchestrator

**File**: `pkg/orchestrator/server.go` (Generate function)

``` go
func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
    // ... existing code ...

    // Retrieve documents (web + local)
    docs, _, webPack, err := s.retrieveDocumentsWithLatent(...)

    // Generate answer
    result, err := s.awaitJobResult(ctx, jobID)
    var jobRes jobResult
    if err := json.Unmarshal([]byte(result), &jobRes); err != nil {
        return nil, err
    }

    // NEW: Extract citations from documents
    citations := extractCitationsFromDocs(docs, webPack)

    return &pb.GenerateResponse{
        OutputText:    jobRes.Output,
        RetrievedDocs: docs,  // NEW
        Citations:     citations,  // NEW
    }, nil
}

func extractCitationsFromDocs(docs []*pb.Document, webPack *webresearch.ContextPack) *pb.CitationMetadata {
    var urls []string
    var titles []string
    webCount := 0
    localCount := 0
    provider := ""

    for _, doc := range docs {
        if strings.HasPrefix(doc.DocId, "web:") {
            webCount++
            var meta map[string]any
            if err := json.Unmarshal([]byte(doc.Metadata), &meta); err == nil {
                if url, ok := meta["url"].(string); ok {
                    urls = append(urls, url)
                }
                if title, ok := meta["title"].(string); ok {
                    titles = append(titles, title)
                }
                if prov, ok := meta["provider"].(string); ok && provider == "" {
                    provider = prov
                }
            }
        } else {
            localCount++
        }
    }

    return &pb.CitationMetadata{
        SourceUrls:          urls,
        Titles:              titles,
        Provider:            provider,
        WebResearchCount:    int32(webCount),
        LocalContextCount:   int32(localCount),
    }
}
```

------------------------------------------------------------------------

# ### Step 4: Update API Server Response

**File**: `cmd/api_server/main.go`

``` go
res, err := client.Generate(c, gReq)
if err != nil {
    ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
    return
}

// NEW: Build sources array
var sources []map[string]any
if cit := res.GetCitations(); cit != nil {
    for i, url := range cit.GetSourceUrls() {
        source := map[string]any{
            "type": "web",
            "url":  url,
        }
        if i < len(cit.GetTitles()) {
            source["title"] = cit.GetTitles()[i]
        }
        sources = append(sources, source)
    }
}

reply := map[string]any{
    "choices": []map[string]any{{
        "message": map[string]string{
            "role":    "assistant",
            "content": res.GetOutputText(),
        },
        "finish_reason": "stop",
        "index":         0,
        "sources":       sources,  // NEW
    }},
    "citations": map[string]any{  // NEW: Summary metadata
        "provider":            res.GetCitations().GetProvider(),
        "web_research_count":  res.GetCitations().GetWebResearchCount(),
        "local_context_count": res.GetCitations().GetLocalContextCount(),
    },
}
```

**Example Enhanced Response**:

``` json
{
  "choices": [{
    "message": {
      "role": "assistant",
      "content": "Machine learning is a type of AI that learns from data..."
    },
    "finish_reason": "stop",
    "index": 0,
    "sources": [
      {
        "type": "web",
        "url": "https://en.wikipedia.org/wiki/Machine_learning",
        "title": "Machine Learning - Wikipedia"
      },
      {
        "type": "web",
        "url": "https://scikit-learn.org/stable/",
        "title": "Scikit-learn Documentation"
      }
    ]
  }],
  "citations": {
    "provider": "searxng",
    "web_research_count": 2,
    "local_context_count": 3
  }
}
```

------------------------------------------------------------------------

# ## Solution 2: Enhanced Logging

# ### Orchestrator Logging

**File**: `pkg/orchestrator/server.go:augmentWithWebResearch()`

``` go
func (s *Server) augmentWithWebResearch(...) ([]*pb.Document, *webresearch.ContextPack) {
    // ... existing code ...

    pack, err := s.webResearch.Research(ctx, webresearch.QueryRequest{...})
    if err != nil {
        logging.Logger.Sugar().Warnw("webresearch augmentation failed",
            "query", logQuery,
            "error", err)
        return docs, nil
    }

    if len(pack.Snippets) == 0 {
        logging.Logger.Sugar().Infow("webresearch returned no snippets",
            "query", logQuery,
            "provider", pack.Provider)
        return docs, nil
    }

    // NEW: Log sources used
    sourceURLs := make([]string, 0, len(pack.Snippets))
    sourceTitles := make([]string, 0, len(pack.Snippets))
    for _, snippet := range pack.Snippets {
        sourceURLs = append(sourceURLs, snippet.SourceURL)
        sourceTitles = append(sourceTitles, snippet.Title)
    }

    logging.Logger.Sugar().Infow("webresearch augmentation successful",
        "query", logQuery,
        "provider", pack.Provider,
        "snippet_count", len(pack.Snippets),
        "source_urls", sourceURLs,
        "source_titles", sourceTitles,
        "generated_at", pack.GeneratedAt.Format(time.RFC3339),
    )

    // ... rest of function ...
}
```

**Example Log Output**:

    INFO  webresearch augmentation successful
          query="machine learning basics"
          provider="searxng"
          snippet_count=5
          source_urls=["https://en.wikipedia.org/wiki/Machine_learning", "https://scikit-learn.org/stable/", ...]
          source_titles=["Machine Learning - Wikipedia", "Scikit-learn Documentation", ...]
          generated_at="2025-10-15T22:30:15Z"

------------------------------------------------------------------------

# ### API Server Logging

**File**: `cmd/api_server/main.go`

``` go
res, err := client.Generate(c, gReq)
if err != nil {
    ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
    return
}

// NEW: Log web research usage
if cit := res.GetCitations(); cit != nil && cit.GetWebResearchCount() > 0 {
    logging.Logger.Sugar().Infow("API response includes web research",
        "provider", cit.GetProvider(),
        "web_sources", cit.GetWebResearchCount(),
        "local_sources", cit.GetLocalContextCount(),
        "source_urls", cit.GetSourceUrls(),
    )
}

// ... build response ...
```

------------------------------------------------------------------------

# # Implementation Priority

# ## Phase 1: Critical (Immediate)

1.  **Add logging for web research sources** (2 hours)
    - Update `augmentWithWebResearch()` to log URLs and titles
    - Update API server to log when web research is used
    - **Impact**: Visibility and debugging
2.  **Document current limitations** (1 hour)
    - Add warning to docs about missing citations in API
    - Update API documentation
    - **Impact**: User awareness

# ## Phase 2: High Priority (Next Sprint)

3.  **Extend Proto schema** (4 hours)
    - Add `CitationMetadata` message
    - Add fields to `GenerateResponse`
    - Regenerate proto bindings
    - **Impact**: Enables citation support
4.  **Update Orchestrator** (6 hours)
    - Add `extractCitationsFromDocs()` helper
    - Populate citations in `Generate()` response
    - Write unit tests
    - **Impact**: Citations available via gRPC
5.  **Update API Server** (4 hours)
    - Add `sources` field to response
    - Add `citations` metadata
    - Update OpenAPI spec
    - **Impact**: End-user transparency

# ## Phase 3: Enhancement (Future)

6.  **Add citation formatting options** (8 hours)
    - Support different citation styles (APA, MLA, Chicago)
    - Add inline citation markers in text
    - **Impact**: Academic/professional use cases
7.  **Citation UI/UX improvements** (TBD)
    - Frontend rendering of sources
    - Clickable citations
    - **Impact**: User experience

------------------------------------------------------------------------

# # Testing Requirements

# ## Unit Tests

``` go
// Test citation extraction
func TestExtractCitationsFromDocs(t *testing.T) {
    docs := []*pb.Document{
        {
            DocId: "web:0",
            Metadata: `{"url":"https://example.com","title":"Example"}`,
        },
        {
            DocId: "local:0",
            Content: "Local content",
        },
    }

    cit := extractCitationsFromDocs(docs, nil)

    assert.Equal(t, 1, len(cit.SourceUrls))
    assert.Equal(t, "https://example.com", cit.SourceUrls[0])
    assert.Equal(t, int32(1), cit.WebResearchCount)
    assert.Equal(t, int32(1), cit.LocalContextCount)
}
```

# ## Integration Tests

``` bash
# Test API response includes sources
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "What is machine learning?"}],
    "max_tokens": 200
  }' | jq '.choices[0].sources'

# Expected:
# [
# {"type": "web", "url": "https://...", "title": "..."},
# ...
# ]
```

------------------------------------------------------------------------

# # Risk Analysis

# ## Risks

  ----------------------------------------------------------------------------------
  Risk                      Severity                  Mitigation
  ------------------------- ------------------------- ------------------------------
  **Proto schema change     HIGH                      Version the API, support both
  breaks existing clients**                           old and new response formats

  **Performance impact of   MEDIUM                    Benchmark, make citations
  serializing citations**                             optional via request flag

  **Large number of sources MEDIUM                    Limit to top 5 sources,
  bloats response**                                   provide pagination for full
                                                      list

  **Citation metadata       LOW                       Validate URLs, gracefully
  incomplete/inaccurate**                             handle missing fields
  ----------------------------------------------------------------------------------

# ## Backward Compatibility

**Strategy**: Add new fields without removing old ones

``` protobuf
message GenerateResponse {
  string output_text = 1;  // Existing field - keep
  bool eos = 2;            // Existing field - keep

  // NEW fields (optional, backward compatible)
  repeated Document retrieved_docs = 3;
  CitationMetadata citations = 4;
}
```

**Client Handling**: - Old clients: Ignore new fields (proto3
behavior) - New clients: Read citations if available - API versioning:
`/v1` vs `/v2` endpoints

------------------------------------------------------------------------

# # References

# ## Related Documentation

-   `docs/technical/guides/Web_Research_Integration.md` - Integration
    guide
-   `docs/troubleshooting/Web_Research_429_Errors.md` - Troubleshooting
-   `proto/fluxibri/orchestrator/grpc_api.proto` - gRPC API schema

# ## Related Code

-   `pkg/webresearch/types.go` - Core types and interfaces
-   `pkg/orchestrator/server.go` - Orchestration logic
-   `cmd/api_server/main.go` - API server implementation
-   `pkg/web/searxng/client.go` - SearxNG client

# ## Best Practices

-   OpenAI API: Citations in `references` field
-   Anthropic Claude: Source attribution in metadata
-   Google Bard: Inline citation markers

------------------------------------------------------------------------

# # Next Steps

1.  **Review this analysis** with team
2.  **Prioritize implementation** (recommend Phase 1 immediately)
3.  **Create tickets** for each phase
4.  **Assign ownership** to developers
5.  **Set timeline** for completion

------------------------------------------------------------------------

# # Appendix: Current vs Proposed Response

# ## Current Response (No Citations)

``` json
{
  "choices": [{
    "message": {
      "role": "assistant",
      "content": "Machine learning is a type of artificial intelligence that enables systems to learn and improve from experience without being explicitly programmed. It involves algorithms that can identify patterns in data and make predictions or decisions based on those patterns."
    },
    "finish_reason": "stop",
    "index": 0
  }]
}
```

**Problems**: - ❌ No indication that web research was used - ❌ No
source URLs - ❌ Cannot verify claims - ❌ No transparency

------------------------------------------------------------------------

# ## Proposed Response (With Citations)

``` json
{
  "choices": [{
    "message": {
      "role": "assistant",
      "content": "Machine learning is a type of artificial intelligence that enables systems to learn and improve from experience without being explicitly programmed [1]. It involves algorithms that can identify patterns in data and make predictions or decisions based on those patterns [2]."
    },
    "finish_reason": "stop",
    "index": 0,
    "sources": [
      {
        "id": 1,
        "type": "web",
        "url": "https://en.wikipedia.org/wiki/Machine_learning",
        "title": "Machine Learning - Wikipedia",
        "site_name": "Wikipedia",
        "published_at": "2025-10-10T10:00:00Z"
      },
      {
        "id": 2,
        "type": "web",
        "url": "https://scikit-learn.org/stable/",
        "title": "Introduction to Machine Learning - Scikit-learn",
        "site_name": "Scikit-learn Documentation"
      },
      {
        "id": 3,
        "type": "local",
        "doc_id": "fluxibri_docs_ml_intro.md",
        "title": "Machine Learning Introduction"
      }
    ]
  }],
  "usage": {
    "prompt_tokens": 150,
    "completion_tokens": 89,
    "total_tokens": 239
  },
  "citations": {
    "provider": "searxng",
    "web_research_count": 2,
    "local_context_count": 1,
    "generated_at": "2025-10-15T22:30:15Z"
  }
}
```

**Benefits**: - ✅ Clear source attribution - ✅ Inline citation markers
\[1\], \[2\] - ✅ Full URLs for verification - ✅ Metadata (titles,
publish dates) - ✅ Distinction between web and local sources - ✅
Provider transparency

------------------------------------------------------------------------

**Status**: 🔴 **ACTION REQUIRED** - Critical feature gap identified
**Recommendation**: Implement Phase 1 (logging) immediately, Phase 2
(Proto/API changes) in next sprint
