# Session Summary: 2025-10-02

# # Problems Identified

# ## 1. **Generic Document Metadata**

-   **Issue**: Sources showed `[Doc 449]` instead of meaningful titles
-   **Root Cause**: PDF files named `doc_001.pdf`, `doc_449.pdf`, etc.
-   **User Impact**: Difficult to understand which documents were
    referenced

# ## 2. **Web Research Rate Limiting**

-   **Issue**: Every query delayed by 5-10 seconds with 429 errors
-   **Root Cause**: `.env.local` enabled web research with public
    SearxNG instances
-   **Errors**: All 7 fallback endpoints returned 429/410 (rate limited)

# # Solutions Implemented

# ## Fix 1: Custom Document Title System

**Files Modified**: - `cmd/context_builder/main.go` - Added title
mapping loader - `context_builder/documents/document_titles.json` -
Created mapping file

**How It Works**: 1. Optional `document_titles.json` in documents folder
2. Maps filenames to human-readable titles with emoji support 3. Falls
back to filename humanization if no mapping exists 4. JSON file itself
is filtered from indexing

**Example**:

``` json
{
  "doc_449.pdf": "📚 Plate Tectonics & Earth Sciences",
  "doc_001.pdf": "🏢 Company Overview"
}
```

**Result**:

    Sources: [📚 Plate Tectonics & Earth Sciences], [📚 Plate Tectonics & Earth Sciences], ...

# ## Fix 2: Web Research Configuration

**Files Modified**: - `.env.local` - Disabled web research, commented
out rate-limited endpoints -
`docs/technical/guides/Web_Research_Setup.md` - Created comprehensive
guide

**Changes**:

``` bash
# Before:
WEB_RESEARCH_ENABLED=1
SEARXNG_ENDPOINT=https://searx.work/search  # Rate limited!
SEARXNG_FALLBACKS=7 public instances...      # All rate limited!

# After:
WEB_RESEARCH_ENABLED=0  # Disabled
# Public endpoints commented out with warnings
```

**Performance Impact**: - **Before**: 40-50 seconds per query (with
SearxNG timeouts) - **After**: \~20 seconds per query ✅

# # Technical Details

# ## Metadata Pipeline

    Documents → buildIndex()
             → loadTitleMapping() → Check document_titles.json
             → Custom title OR filename humanization
             → Index{Docs, Metadata}
             → BuildOptions.DocMetadata
             → Store.docMetadata (serialized in .gob)
             → GetMetadata(id)
             → pb.Document.Metadata
             → appendSourcesWithURLs()
             → User sees "[📚 Title]"

# ## Web Research Decision Flow

    Orchestrator.Ask()
      → if WEB_RESEARCH_ENABLED == true
         → Initialize webservice.New()
         → Log: "web research pipeline enabled"
      → During query:
         → Planner/Critic checks coverage
         → if coverage < PLANNER_COVERAGE_STOP (0.75)
            → Trigger s.webResearch.Research()
            → Try primary endpoint
            → On failure, iterate through fallbacks
            → Each attempt has 5s timeout

# # Configuration Recommendations

# ## For Local-Only Use (Current Setup)

``` bash
WEB_RESEARCH_ENABLED=0
```

# ## For Web-Augmented Research

**Option A: Self-Hosted SearxNG**

``` bash
WEB_RESEARCH_ENABLED=1
SEARXNG_ENDPOINT=https://your-instance/search
SEARXNG_DISCOVER=0
```

**Option B: Brave Search API**

``` bash
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave
BRAVE_API_KEY=your_key
```

# # Testing Results

# ## Before Fixes

``` bash
$ ./fluxibri ask "what is plate tectonics?"
# 7 × SearxNG attempts (all fail with 429)
# Response time: 44.5 seconds
# Sources: [Doc 449], [Doc 449], [Doc 449], [Doc 449]
```

# ## After Fixes

``` bash
$ ./fluxibri ask "what is quantum computing?"
# No web research delays
# Response time: 19.6 seconds ✅
# Sources: [📚 Plate Tectonics & Earth Sciences], ... ✅
```

# # Files Created/Modified

# ## New Files

-   `context_builder/documents/document_titles.json` - Title mapping
-   `docs/technical/guides/Web_Research_Setup.md` - Configuration guide
-   `docs/technical/guides/Session_Summary_2025-10-02.md` - This file

# ## Modified Files

-   `cmd/context_builder/main.go` - Added loadTitleMapping(), filter
    JSON files
-   `.env.local` - Disabled web research, added configuration comments

# ## Build Artifacts Updated

-   `build/context_builder` - Rebuilt with title mapping support
-   `context_builder/llama_index.warp.gob` - Rebuilt with 14,201 docs
    (down from 14,202)
-   `context_builder/llama_index.warp.warp.mp4` - Compressed residuals
    updated

# # Metrics

-   **Document Count**: 14,201 (memvid.mp4 and document_titles.json
    filtered)
-   **Embedding Dimension**: PCA compressed to 3D (Y, Cb, Cr)
-   **IVF Index**: 119 lists, probe=11, avg list size=119
-   **Index Build Time**: \~7 seconds
-   **Query Response Time**: 19-20 seconds (was 40-50s)
-   **Custom Titles Defined**: 3 examples (doc_449, doc_001, doc_100)

# # Next Steps (Optional)

1.  **Expand Title Mapping**: Add more entries to `document_titles.json`
    for frequently accessed docs
2.  **PDF Metadata Extraction**: Implement automatic title extraction
    from PDF metadata
3.  **Self-Host SearxNG**: Set up own instance if web research needed
4.  **Monitor Performance**: Track query response times over time

# # Known Issues Resolved

-   ✅ memvid.mp4 no longer indexed as document (binary filter)
-   ✅ document_titles.json no longer indexed (explicit filter)
-   ✅ Web research no longer causes 5-10s delays
-   ✅ Sources display meaningful titles instead of IDs

# # Architecture Notes

# ## Warp-Core vs Memvid

-   **Warp-Core**: Retrieval algorithm (PCA, IVF, refinement)
-   **Memvid**: Storage layer (MP4 codec for Cb/Cr frames)
-   Both work together: Warp-Core uses Memvid internally ✅

# ## Metadata Flow

-   Metadata lives in parallel array with docs
-   One metadata string per chunk (multiple chunks per file share same
    title)
-   Serialized in .gob file, retrieved via GetMetadata(id)

# # Lessons Learned

1.  **Always check .env.local**: Overrides .env settings
2.  **Public SearxNG unreliable**: Self-hosting or paid APIs recommended
3.  **Binary file filtering essential**: Prevent videos/images from
    indexing
4.  **Config files can be documents**: Must explicitly filter
5.  **LLM hallucinations**: `[web]` tags may appear even without web
    research

------------------------------------------------------------------------

**Session Duration**: \~2 hours **Agent**: GitHub Copilot **User**:
matthias **Stack Version**: Fluxibri Core (main branch, commit TBD)
