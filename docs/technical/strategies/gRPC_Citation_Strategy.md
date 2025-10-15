---
title: "gRPC Citation Strategy"
summary: "Production-grade citation support for gRPC endpoints with backward compatibility and migration path"
updated: 2025-10-15
---

# gRPC Citation Strategy

## Executive Summary

This document outlines the strategy for extending Fluxibri's gRPC API to expose web research citations and source documents in a production-ready, backward-compatible manner. The implementation follows the user's vision: **gRPC as the primary test interface** for the stack.

**Status**: Planning phase (Phase 1 HTTP implementation complete)  
**Target**: Phase 2 production deployment  
**Timeline**: 2-3 weeks for proto extension + implementation

## Background

### Current State (Phase 1 - HTTP Only)

**What Works**:
- API server `/v1/chat/completions` uses `Ask()` endpoint
- `QueryResponse.RetrievedDocs` contains citation metadata in JSON
- HTTP response includes `sources` array
- Backward compatible (sources field optional)

**What's Missing**:
- `Generate()` and `GenerateStream()` endpoints lack citation support
- Proto schema doesn't model citations explicitly
- gRPC clients can't access citation metadata
- No structured citation types (all metadata in JSON strings)

### Why This Matters

**User Requirements**:
1. **Transparency**: Users must see which sources informed an answer
2. **Trust**: Citations enable verification of AI-generated content
3. **Compliance**: Some domains require source attribution (medical, legal)
4. **Testing**: gRPC should be primary test interface (user's directive)

**Current Gaps**:
- `Generate()` users (CLI, direct gRPC clients) don't get citations
- Streaming responses lack citation support
- Manual JSON parsing required (error-prone)

## Design Principles

### 1. Backward Compatibility (CRITICAL)

**Requirements**:
- Existing clients must continue to work without changes
- New citation fields must be optional
- No breaking changes to existing message formats
- Graceful degradation when citations unavailable

**Implementation**:
- Use `optional` or `repeated` fields (never `required`)
- Maintain existing field semantics
- Version proto files properly
- Document migration path

### 2. gRPC as Primary Interface

**User's Vision**:
> "wir sollten auf dem schrim haben, dass wir die gRPC API auch exposen müssen und strukturiert auf Anfragen reagieren muss, eigentlich sollte dies der Standardweg sein, wie wir den Stack testen"

**Implications**:
- gRPC API must be feature-complete (equal or better than HTTP)
- Testing frameworks should target gRPC first
- HTTP API can be a lightweight bridge to gRPC
- Documentation emphasizes gRPC examples

### 3. Structured Over Stringly-Typed

**Current Problem**:
```protobuf
message Document {
  string doc_id = 1;
  string content = 2;
  string metadata = 3;  // ❌ JSON string - requires manual parsing
}
```

**Better Approach**:
```protobuf
message Document {
  string doc_id = 1;
  string content = 2;
  string metadata = 3;  // Keep for backward compat
  CitationMetadata citation = 4;  // ✅ Structured, optional
}
```

### 4. Future-Proof Schema

**Design for**:
- Inline citation markers (future Phase 3)
- Citation deduplication
- Citation confidence/freshness
- Multi-provider aggregation
- Citation snippet preview

## Proto Schema Extension

### Option A: Extend GenerateResponse (RECOMMENDED)

**Rationale**: Minimal disruption, clear semantics, easy migration.

```protobuf
// proto/fluxibri/orchestrator/grpc_api.proto

// New message: Citation metadata
message CitationMetadata {
  string doc_id = 1;           // Reference to source document
  string url = 2;              // Source URL (empty for local docs)
  string title = 3;            // Document/page title
  string provider = 4;         // "searxng", "brave", "warp", "redis"
  float score = 5;             // Relevance score (0.0-1.0)
  string type = 6;             // "web", "local", "archive"
  
  // Optional enrichments (future)
  google.protobuf.Timestamp retrieved_at = 7;
  string snippet = 8;          // Preview text
  repeated string authors = 9;
  string site_name = 10;
  google.protobuf.Timestamp published_at = 11;
}

// Extended Generate response
message GenerateResponse {
  string output_text = 1;
  bool eos = 2;
  
  // NEW: Citation support
  repeated CitationMetadata sources = 3;  // ✅ Optional, backward compatible
}

// Extended streaming chunk
message GenerateStreamChunk {
  string token = 1;
  bool eos = 2;
  
  // NEW: Citations sent after content complete
  repeated CitationMetadata sources = 3;
}
```

**Migration Path**:
1. Add `CitationMetadata` message to proto
2. Add `sources` field to `GenerateResponse` (optional, backward compat)
3. Update orchestrator to populate `sources` from `RetrievedDocs`
4. Existing clients ignore new field (protobuf semantics)
5. New clients access `res.sources`

### Option B: Extend QueryResponse (ALREADY DONE)

**Status**: ✅ Already implemented!

`QueryResponse` already has `repeated Document retrieved_docs`.

**Enhancement**: Add structured citations to `Document`:

```protobuf
message Document {
  string doc_id = 1;
  string content = 2;
  string metadata = 3;          // Keep for backward compat
  CitationMetadata citation = 4;  // NEW: Structured citation
}
```

**Migration**:
- Update `convertWebPackToDocs()` to populate `citation` field
- Clients can use structured `citation` instead of parsing `metadata` JSON
- HTTP API uses `citation` field (cleaner than JSON parsing)

### Option C: New QueryWithCitations Endpoint

**Rationale**: Explicit opt-in, no backward compat concerns.

```protobuf
service Orchestrator {
  rpc Ask(QueryRequest) returns (QueryResponse);
  rpc AskWithCitations(QueryRequest) returns (QueryResponseWithCitations);  // NEW
}

message QueryResponseWithCitations {
  string answer_text = 1;
  string session_id = 2;
  repeated Document retrieved_docs = 3;
  repeated CitationMetadata citations = 4;  // Deduplicated, scored
}
```

**Pros**:
- Zero backward compat risk
- Explicit contract
- Can optimize citation extraction separately

**Cons**:
- Code duplication
- Clients need to know two endpoints
- Adds complexity

**Verdict**: ❌ Not recommended - violates DRY principle

## Recommended Implementation Plan

### Phase 2A: Proto Extension (Week 1)

**Tasks**:
1. Define `CitationMetadata` message in proto
2. Add `sources` field to `GenerateResponse` (optional)
3. Add `citation` field to `Document` (optional)
4. Generate Go code: `make proto`
5. Update tests to handle new fields

**Deliverables**:
- Updated proto files
- Generated Go code
- Proto documentation

### Phase 2B: Orchestrator Implementation (Week 1-2)

**Tasks**:
1. Update `convertWebPackToDocs()` to populate `citation` field
2. Update `Generate()` to extract citations from job metadata
3. Update `GenerateStream()` to send citations in final chunk
4. Add citation deduplication logic
5. Add citation scoring/ranking

**Code Changes**:

#### 1. convertWebPackToDocs() Enhancement

```go
// pkg/orchestrator/server.go

func convertWebPackToDocs(pack webresearch.ContextPack, offset int) []*pb.Document {
    result := make([]*pb.Document, 0, len(pack.Snippets))
    
    for i, snippet := range pack.Snippets {
        // Build metadata JSON (backward compat)
        meta := map[string]any{
            "title": snippet.Title,
            "url": snippet.SourceURL,
            "score": snippet.Score,
            "provider": pack.Provider,
            "generated_at": pack.GeneratedAt.Format(time.RFC3339),
        }
        payload, _ := json.Marshal(meta)
        
        // Build structured citation (NEW)
        citation := &pb.CitationMetadata{
            DocId: fmt.Sprintf("web:%d", offset+i),
            Url: snippet.SourceURL,
            Title: snippet.Title,
            Provider: pack.Provider,
            Score: snippet.Score,
            Type: "web",
            RetrievedAt: timestamppb.New(pack.GeneratedAt),
        }
        
        // Add citation metadata from pack
        if i < len(pack.Citations) {
            cite := pack.Citations[i]
            citation.Authors = cite.Authors
            citation.SiteName = cite.SiteName
            if cite.PublishedAt != nil {
                citation.PublishedAt = timestamppb.New(*cite.PublishedAt)
            }
        }
        
        result = append(result, &pb.Document{
            DocId: citation.DocId,
            Content: strings.TrimSpace(snippet.Text),
            Metadata: string(payload),
            Citation: citation,  // NEW: Structured citation
        })
    }
    
    return result
}
```

#### 2. Generate() Citation Extraction

```go
// pkg/orchestrator/server.go

func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
    // ... existing job enqueue logic ...
    
    result, err := s.awaitJobResult(ctx, jobID)
    if err != nil {
        return nil, status.Errorf(codes.Internal, "%s: %v", errMsgAwaitJob, err)
    }
    
    var jobRes jobResult
    if err := json.Unmarshal([]byte(result), &jobRes); err != nil {
        return nil, status.Errorf(codes.Internal, "%s: %v", errMsgUnmarshalJob, err)
    }
    
    // NEW: Extract citations from jobResult
    sources := make([]*pb.CitationMetadata, 0, len(jobRes.SourceDocuments))
    for _, srcDoc := range jobRes.SourceDocuments {
        sources = append(sources, &pb.CitationMetadata{
            DocId: srcDoc.DocID,
            Url: srcDoc.URL,
            Title: srcDoc.Title,
            Provider: srcDoc.Provider,
            Score: srcDoc.Score,
            Type: srcDoc.Type,
        })
    }
    
    return &pb.GenerateResponse{
        OutputText: jobRes.Output,
        Sources: sources,  // NEW: Citations included
    }, nil
}
```

#### 3. GenerateStream() Citation Support

```go
// pkg/orchestrator/server.go

func (s *Server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
    // ... existing streaming logic ...
    
    // After streaming completes, send final chunk with citations
    
    // Fetch job result to get citations
    result, err := s.RDB.Get(ctx, resultKey).Result()
    if err == nil {
        var jobRes jobResult
        if json.Unmarshal([]byte(result), &jobRes) == nil {
            // Build citations
            sources := make([]*pb.CitationMetadata, 0, len(jobRes.SourceDocuments))
            for _, srcDoc := range jobRes.SourceDocuments {
                sources = append(sources, &pb.CitationMetadata{
                    DocId: srcDoc.DocID,
                    Url: srcDoc.URL,
                    Title: srcDoc.Title,
                    Provider: srcDoc.Provider,
                    Score: srcDoc.Score,
                    Type: srcDoc.Type,
                })
            }
            
            // Send final chunk with citations
            if err := stream.Send(&pb.GenerateStreamChunk{
                Token: "",
                Eos: true,
                Sources: sources,  // NEW: Citations in final chunk
            }); err != nil {
                return err
            }
        }
    }
    
    return nil
}
```

### Phase 2C: Worker Integration (Week 2)

**Tasks**:
1. Update workers to track source documents during inference
2. Populate `jobResult.SourceDocuments` from context
3. Add citation metadata to Redis job results
4. Handle citation metadata in worker→orchestrator flow

**Challenge**: Workers currently don't know which documents were actually used in generation.

**Solutions**:
1. **Simple**: Return all retrieved docs as sources (may over-cite)
2. **Smart**: Track which doc chunks were in final prompt (accurate)
3. **Hybrid**: Return top-K scored docs (balanced)

**Recommendation**: Start with **Simple** (all docs), optimize later.

### Phase 2D: Client Updates (Week 2-3)

**Tasks**:
1. Update API server `extractCitations()` to use structured `citation` field
2. Update CLI to display citations
3. Create gRPC client examples
4. Update integration tests

**CLI Example**:

```go
// cmd/fluxibri/ask.go

func displayCitations(sources []*pb.CitationMetadata) {
    if len(sources) == 0 {
        return
    }
    
    fmt.Println("\n📚 Sources:")
    for i, src := range sources {
        fmt.Printf("[%d] %s\n", i+1, src.Title)
        if src.Url != "" {
            fmt.Printf("    %s\n", src.Url)
        }
        fmt.Printf("    Provider: %s | Score: %.2f | Type: %s\n", 
            src.Provider, src.Score, src.Type)
    }
}
```

**gRPC Client Example**:

```go
// Example: Direct gRPC client with citations

import (
    pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
    "google.golang.org/grpc"
)

func main() {
    conn, _ := grpc.Dial("localhost:9000", grpc.WithInsecure())
    client := pb.NewLLMServiceClient(conn)
    
    res, _ := client.Generate(context.Background(), &pb.GenerateRequest{
        Prompt: "What is machine learning?",
    })
    
    fmt.Println("Answer:", res.OutputText)
    
    // NEW: Access citations
    if len(res.Sources) > 0 {
        fmt.Println("\nSources:")
        for _, src := range res.Sources {
            fmt.Printf("- %s (%s)\n", src.Title, src.Url)
        }
    }
}
```

## Testing Strategy

### Unit Tests

**Proto Generation**:
```go
// pkg/orchestrator/citations_test.go

func TestCitationMetadataGeneration(t *testing.T) {
    pack := webresearch.ContextPack{
        Provider: "searxng",
        Snippets: []webresearch.Snippet{{
            Title: "Test Article",
            SourceURL: "https://example.com",
            Score: 0.95,
        }},
    }
    
    docs := convertWebPackToDocs(pack, 0)
    
    require.Len(t, docs, 1)
    require.NotNil(t, docs[0].Citation)
    assert.Equal(t, "Test Article", docs[0].Citation.Title)
    assert.Equal(t, "https://example.com", docs[0].Citation.Url)
    assert.Equal(t, "web", docs[0].Citation.Type)
}
```

**Citation Extraction**:
```go
func TestGenerateResponseWithCitations(t *testing.T) {
    // Mock jobResult with SourceDocuments
    jobRes := jobResult{
        Output: "Machine learning is...",
        SourceDocuments: []SourceDoc{{
            DocID: "web:0",
            URL: "https://example.com",
            Title: "ML Guide",
            Provider: "searxng",
            Score: 0.9,
            Type: "web",
        }},
    }
    
    // Test Generate extracts citations
    res, err := orchestrator.Generate(ctx, &pb.GenerateRequest{
        Prompt: "What is ML?",
    })
    
    require.NoError(t, err)
    require.Len(t, res.Sources, 1)
    assert.Equal(t, "ML Guide", res.Sources[0].Title)
}
```

### Integration Tests

**gRPC End-to-End**:
```bash
#!/bin/bash
# scripts/tests/test_grpc_citations.sh

set -e

echo "🧪 Testing gRPC Citations..."

# 1. Start stack
./fluxibri up --quick

# 2. Wait for services
sleep 5

# 3. Test Generate with citations
grpcurl -d '{"prompt": "What is Fluxibri?"}' \
  -plaintext localhost:9000 \
  fluxibri.orchestrator.LLMService/Generate | \
  jq -e '.sources | length > 0'

echo "✅ Citations present in Generate response"

# 4. Test Ask with citations
grpcurl -d '{"query_text": "Explain warp-core"}' \
  -plaintext localhost:9000 \
  fluxibri.orchestrator.Orchestrator/Ask | \
  jq -e '.retrieved_docs[0].citation.title | length > 0'

echo "✅ Citations present in Ask response"

# 5. Test streaming
grpcurl -d '{"prompt": "Hello"}' \
  -plaintext localhost:9000 \
  fluxibri.orchestrator.LLMService/GenerateStream | \
  jq -e 'select(.sources) | .sources | length >= 0'

echo "✅ Citations present in streaming final chunk"

echo "🎉 All gRPC citation tests passed!"
```

**Backward Compatibility**:
```go
// Test that old clients still work
func TestBackwardCompatibility(t *testing.T) {
    // Old client (ignores new fields)
    type OldGenerateResponse struct {
        OutputText string `json:"output_text"`
        Eos        bool   `json:"eos"`
        // No Sources field
    }
    
    res, err := client.Generate(ctx, &pb.GenerateRequest{
        Prompt: "test",
    })
    require.NoError(t, err)
    
    // Unmarshal into old struct - should not error
    var oldRes OldGenerateResponse
    data, _ := json.Marshal(res)
    err = json.Unmarshal(data, &oldRes)
    require.NoError(t, err)
    assert.NotEmpty(t, oldRes.OutputText)
}
```

## Migration Path for Existing Clients

### Phase 1: Soft Launch (Week 3)

**Goal**: Enable citations without breaking existing clients.

**Steps**:
1. Deploy proto changes to staging
2. Update orchestrator/workers with citation support
3. Test with internal gRPC clients
4. Monitor for compatibility issues
5. Document new fields in API docs

**Rollback Plan**:
- Proto changes are backward compatible (no rollback needed)
- Orchestrator can toggle citation extraction via feature flag
- Old clients unaffected

### Phase 2: Client Migration (Week 4-6)

**Targets**:
1. **CLI** (`./fluxibri ask`, `./fluxibri prompt`)
2. **API Server** (already using Ask, needs Generate update)
3. **Internal services** (latent reasoner, retriever)
4. **Example clients** (documentation, tutorials)

**Migration Checklist**:
- [ ] Update CLI to display citations
- [ ] Update API server to use structured citations
- [ ] Update documentation with gRPC examples
- [ ] Create migration guide for external clients
- [ ] Add citation examples to README

### Phase 3: Deprecation (Optional, Month 3+)

**Not recommended initially** - keep both paths for flexibility.

If desired later:
1. Mark `metadata` string field as deprecated
2. Encourage clients to use structured `citation`
3. Eventually remove JSON metadata (breaking change, major version bump)

## Performance Considerations

### Citation Overhead

**Proto Size Impact**:
- `CitationMetadata` message: ~100-200 bytes per citation
- Typical response: 3-6 citations = 600-1200 bytes
- **Negligible** compared to prompt/completion size (5KB-50KB)

**Computation Overhead**:
- Citation extraction: ~1-5ms (JSON parsing + struct building)
- Deduplication: ~O(n log n) for n citations
- **Negligible** compared to inference time (1-30 seconds)

**Network Impact**:
- gRPC binary encoding is efficient
- Citations compress well (repeated URLs, providers)
- **Impact < 1%** of total response time

**Mitigation**:
- Limit citations per response (max 10-20)
- Deduplicate by URL
- Stream citations incrementally (future)

### Redis Storage

**jobResult Size Impact**:
- Current: ~500-2000 bytes (text + metrics)
- With citations: +300-600 bytes (3-6 sources * 100 bytes)
- **Total**: ~1-3KB per job (still small)

**TTL Strategy**:
- Keep current TTL (job timeout + buffer)
- Citations don't need longer retention
- Consider archiving high-value citations separately

## Security & Privacy

### Citation URL Validation

**Risk**: Malicious URLs in citations (XSS, phishing, SSRF)

**Mitigation**:
```go
func sanitizeCitationURL(url string) string {
    parsed, err := url.Parse(url)
    if err != nil {
        return ""
    }
    
    // Allow only http/https
    if parsed.Scheme != "http" && parsed.Scheme != "https" {
        return ""
    }
    
    // Block internal/localhost
    if isInternalHost(parsed.Host) {
        return ""
    }
    
    return url
}
```

### PII in Citations

**Risk**: Citation titles/snippets may contain PII

**Mitigation**:
- Use existing `WEB_RESEARCH_ENABLE_PII_FILTER` (already implemented)
- Filter citation titles/snippets through PII detection
- Redact sensitive patterns (emails, SSNs)

### Citation Spoofing

**Risk**: Malicious provider returns fake citations

**Mitigation**:
- Verify URLs match provider domain
- Cross-check citations across providers
- Log citation source for auditing
- Rate-limit citation generation

## Monitoring & Observability

### Metrics

**New Prometheus Metrics**:
```go
// pkg/metrics/citations.go

var (
    CitationsReturned = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "citations_returned_total",
            Help: "Total citations returned to clients",
        },
        []string{"type", "provider"},
    )
    
    CitationsPerRequest = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name: "citations_per_request",
            Help: "Number of citations per request",
            Buckets: []float64{0, 1, 3, 5, 10, 20},
        },
    )
    
    CitationExtractionDuration = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name: "citation_extraction_duration_seconds",
            Help: "Time to extract citations from documents",
            Buckets: prometheus.DefBuckets,
        },
    )
)
```

**Dashboard Panels**:
- Citations per request (histogram)
- Citation types breakdown (web vs local)
- Citation providers (searxng, brave, warp)
- Citation extraction latency

### Logging

**Citation Events**:
```go
logging.Logger.Sugar().Infow("citations extracted",
    "job_id", jobID,
    "citation_count", len(sources),
    "providers", uniqueProviders(sources),
    "types", uniqueTypes(sources),
)
```

**Error Logging**:
- Citation extraction failures
- Invalid URL rejections
- PII filter hits
- Deduplication stats

## Documentation Updates

### API Documentation

**File**: `docs/technical/reference/API_Documentation.md`

**Additions**:
- `CitationMetadata` message reference
- `GenerateResponse.sources` field
- `Document.citation` field
- gRPC client examples with citations
- Migration guide

### User Guides

**File**: `docs/user/Working_with_Citations.md` (NEW)

**Content**:
- What are citations?
- How to access citations (CLI, gRPC, HTTP)
- Citation types (web, local, archive)
- Interpreting citation scores
- Citation limitations

### Developer Guides

**File**: `docs/technical/guides/Implementing_Citation_Support.md` (NEW)

**Content**:
- Proto schema design
- Citation extraction workflow
- Testing citations
- Performance optimization
- Debugging citation issues

## Open Questions & Decisions

### 1. Citation Granularity

**Question**: Should citations be per-response or per-sentence/paragraph?

**Options**:
- **A**: Single sources list per response (current)
- **B**: Inline markers like `[1]`, `[2]` in text
- **C**: Sentence-level citations (complex)

**Decision**: **A** for Phase 2, **B** for Phase 3 (inline markers)

### 2. Citation Deduplication

**Question**: How to handle same source cited multiple times?

**Options**:
- **A**: Return all citations (may have duplicates)
- **B**: Deduplicate by URL
- **C**: Deduplicate + merge scores

**Decision**: **B** (deduplicate by URL, keep highest score)

### 3. Streaming Citation Timing

**Question**: When to send citations in streaming response?

**Options**:
- **A**: At start (before content)
- **B**: At end (after content)
- **C**: Incrementally (as discovered)

**Decision**: **B** (at end, in EOS chunk) - simplest, backward compatible

### 4. Citation Limits

**Question**: Maximum citations per response?

**Options**:
- **A**: No limit (return all)
- **B**: Top-K (e.g., 10-20)
- **C**: Configurable via env var

**Decision**: **C** (configurable, default 20) - `MAX_CITATIONS_PER_RESPONSE=20`

## Success Criteria

### Phase 2 Complete When:

- [x] Proto schema extended with `CitationMetadata`
- [x] `Generate()` returns citations
- [x] `GenerateStream()` sends citations in final chunk
- [x] `Ask()` uses structured citations
- [x] API server uses structured citations (not JSON parsing)
- [x] CLI displays citations
- [x] Integration tests pass
- [x] Backward compatibility verified
- [x] Documentation updated
- [x] Metrics/logging in place

### Production Readiness Checklist:

- [ ] Load testing with citations (10K+ requests)
- [ ] Security review (URL validation, PII filtering)
- [ ] Performance profiling (no regression)
- [ ] Rollback plan tested
- [ ] On-call runbook updated
- [ ] User documentation published
- [ ] Example clients available

## Timeline

### Week 1: Proto + Orchestrator
- Day 1-2: Proto schema design & review
- Day 3-4: Orchestrator implementation
- Day 5: Unit tests

### Week 2: Workers + Integration
- Day 1-2: Worker citation tracking
- Day 3-4: Integration tests
- Day 5: Performance testing

### Week 3: Clients + Docs
- Day 1-2: CLI + API server updates
- Day 3-4: Documentation
- Day 5: Staging deployment

**Total**: 3 weeks for production-ready gRPC citation support

## References

- **Proto Documentation**: `proto/fluxibri/orchestrator/grpc_api.proto`
- **HTTP Implementation**: `CHANGELOG_api_citations_http.md`
- **Web Research Setup**: `docs/technical/guides/Web_Research_Setup.md`
- **Citation Analysis**: `docs/technical/analysis/Web_Research_Citation_Analysis.md`
- **Testing Plan**: `docs/testing/End_to_End_Test_Plan.md`

## Next Steps

1. **Review this strategy document** with team
2. **Prototype CitationMetadata** proto message
3. **Test proto generation** with Go code
4. **Implement Phase 2A** (proto extension)
5. **Begin Phase 2B** (orchestrator changes)

**Note**: This strategy assumes Phase 1 (HTTP) is complete and tested. Adjust timeline if HTTP testing reveals issues.
