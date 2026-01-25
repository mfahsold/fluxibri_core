---
title: "CLI Citations Feature"
updated: 2026-01-09
---

# CLI Citations Feature

# # Overview

Fluxibri automatically displays web research citations and source URLs
after each answer. **No flag required** - citations appear whenever
sources are used. The system includes:

-   ✅ **Inline citation markers** `[1]`, `[2]` in the answer text
-   ✅ **Publication dates** and **author names** when available
-   ✅ **Automatic display** (no `--show-sources` flag needed)
-   ✅ **Formatted output** with emojis for readability

# # Quick Examples

# ## Basic Query (Automatic Citations)

``` bash
$ ./fluxibri ask "What is quantum entanglement?"

$ ./fluxibri ask "What is quantum entanglement?"

Quantum entanglement is a phenomenon where particles become correlated [1][2].
When measured, entangled particles show coordinated states even when separated [3].

📚 Sources:

🌐 Web Research:
   [1] Quantum Entanglement Explained
       ✍️  Dr. Jane Smith • 2024-03-15
       🔗 https://example.com/quantum-entanglement
       📡 Provider: searxng (score: 0.92)

   [2] Understanding Quantum States
       📅 2024-02-10
       🔗 https://physics.org/quantum-states
       📡 Provider: brave (score: 0.85)
```

# ## With Progress Display

``` bash
$ ./fluxibri ask "Explain cascade refrigeration"
# Shows HUD progress bar, then answer with citations
```

# ## Quiet Mode (No Progress)

``` bash
$ ./fluxibri ask "What is AI?" --no-progress
# Answer and citations only, no progress bar
```

# # Features

# ## 1. Inline Citation Markers

# ## 1. Inline Citation Markers

The LLM is instructed to include `[doc-id]` markers in its answer. The
CLI automatically:

1.  Extracts citations from retrieved documents
2.  Maps document IDs to citation numbers
3.  Replaces `[doc-id]` with `[1]`, `[2]`, etc.

**Example**:

    Answer: Cascade systems use multiple stages [doc-abc123] to achieve lower temperatures.
    Processed: Cascade systems use multiple stages [1] to achieve lower temperatures.

**How it works**: - LLM output: `"...phenomenon [doc-xyz789]..."` - CLI
processing: Maps `doc-xyz789` → citation #2 - Display:
`"...phenomenon [2]..."`

**Benefits**: - ✅ Know which sources support each claim - ✅ Verify
information accuracy - ✅ Explore specific sources of interest

# ## 2. Publication Dates and Authors

Citations now include metadata when available:

**Format variations**:

    ✍️  Author Name • 2024-03-15        # Both author and date
    📅 2024-02-10                        # Date only
    ✍️  Dr. Jane Smith                  # Author only

**Extracted fields**: - `publishedDate`, `published_date`, `date` →
Publication date - `author`, `authors` → Author name(s)

# ## 3. Automatic Display (No Flag Needed)

Citations appear automatically when: - ✅ Query triggers retrieval - ✅
Documents have metadata with URLs - ✅ Sources were used in the answer

**Previous behavior** (deprecated):

``` bash
# OLD: Required --show-sources flag
./fluxibri ask "query" --show-sources
```

**Current behavior** (automatic):

``` bash
# NEW: Citations always shown
./fluxibri ask "query"
```

# # Citation Types

# ## Web Research Sources 🌐

-   **URL**: Direct link to the source
-   **Title**: Article or page title
-   **Provider**: Search provider (duckduckgo, searxng, brave, etc.)
-   **Score**: Relevance score (0.0-1.0+)

# ## Local Context Sources 📖

-   **Title**: Document title from metadata
-   **Path**: File path in the workspace
-   **Score**: Relevance to query (when available)

# # Metadata Extraction

Citations are extracted from `Document.Metadata` JSON:

``` json
{
  "url": "https://example.com/article",
  "title": "Article Title",
  "provider": "searxng",
  "score": 0.87,
  "publishedDate": "2024-03-15",
  "author": "Dr. Jane Smith"
}
```

**Field mappings** (with fallbacks): - **URL**: `url` → `citation_url` -
**Title**: `title` → `citation_title` - **Provider**: `provider` -
**Score**: `score` - **Date**: `publishedDate` → `published_date` →
`date` - **Author**: `author` → `authors`

# # Inline Citation Processing

# ## Algorithm

1.  **Prompt Template** (already configured):

        "...include inline citations like [doc-id] referencing the documents you rely on."

    (Located in: `pkg/orchestrator/server.go:2496`)

2.  **LLM Output**: Contains markers like `[doc-abc123]`

3.  **Citation Extraction**:

    ``` go
    citations := extractCitationsFromDocs(resp.GetRetrievedDocs())
    ```

4.  **Doc ID Mapping**:

    ``` go
    docIDMap := buildDocIDToCitationMap(docs, citations)
    // Maps: "doc-abc123" → 1, "doc-xyz789" → 2, etc.
    ```

5.  **Marker Replacement**:

    ``` go
    answer = processInlineCitations(answer, docIDMap)
    // Regex: \[([a-zA-Z0-9_\-\.]+)\] → [N]
    ```

# ## Example Flow

**LLM Output**:

    Quantum entanglement occurs when particles interact [doc-quantum-2024].
    The phenomenon was first described [doc-einstein-1935].

**Processing**:

``` go
docIDMap = {
    "doc-quantum-2024": 1,
    "doc-einstein-1935": 2
}
```

**Final Display**:

    Quantum entanglement occurs when particles interact [1].
    The phenomenon was first described [2].

# ## Graceful Handling

-   If `[unknown-doc-id]` not in map → Leave as-is (might be intentional
    bracket text)
-   If no markers found → Citations still displayed at end
-   If LLM doesn't follow citation instructions → Answer displays
    normally

# # Behavior

# ## When Citations Appear

Citations are displayed when: - ✅ Query triggered document retrieval -
✅ Retrieved documents have metadata - ✅ **Always shown** (no flag
needed)

# ## When Citations Don't Appear

No citations shown when: - ❌ Query is simple/factual (e.g., "what is
2+2?") - ❌ No retrieval needed (model answers from knowledge) - ❌
Retrieved documents lack metadata

# # Implementation Details

# ## Citation Deduplication

The same URL from multiple documents is shown **only once**:

``` go
seen := make(map[string]bool)
for _, doc := range docs {
    if seen[citation.URL] { continue }
    seen[citation.URL] = true
    citations = append(citations, citation)
}
```

# ## Web vs Local Categorization

Sources are categorized based on metadata:

-   **Web**: Has `provider` field (searxng, brave, duckduckgo, etc.)
-   **Local**: No provider (local documents from workspace)

# ## Display Order

1.  **Web Research**: Shown first (most queries use web research)
2.  **Local Context**: Shown second (workspace documentation)

Each category is numbered independently: `[1]`, `[2]`, `[3]`, etc.

# # Troubleshooting

# ## No Sources Shown

**Problem**: No sources displayed after answer

**Causes**: 1. Query didn't trigger retrieval (simple factual question)
2. Retrieved documents lack metadata 3. Web research disabled
(`WEB_RESEARCH_ENABLED=0`)

**Solutions**: - Try a more complex query that needs research - Check
web research is enabled in `.env` - Verify search providers are
configured (SearxNG, Brave)

# ## No Inline Markers

**Problem**: Citations shown at end, but no `[1]`, `[2]` in answer text

**Causes**: 1. LLM didn't follow citation instructions in prompt 2.
Model too small (doesn't understand citation format) 3. Query too simple
(no sources needed in reasoning)

**Solutions**: - Try larger model (better instruction following) - Use
more complex query requiring multiple sources - Check prompt template
includes citation instructions - Verify
`pkg/orchestrator/server.go:2496` has citation guidance

# ## Missing Author/Date

**Problem**: Source shown but missing author or publication date

**Cause**: Search provider doesn't extract this metadata

**Solution**: - Check `cmd/search_endpoint/main.go` -
`searxResult.PublishedDate` field - Verify search API returns
date/author information - Some sources (blogs, news) have dates;
academic papers may not

# ## Incorrect Citation Numbers

**Problem**: Inline markers `[1]`, `[2]` don't match source list

**Cause**: Document ID mapping failed

**Debug**:

``` bash
# Check doc IDs in metadata
./fluxibri ask "query" --docs
# Should show doc_id for each retrieved document
```

**Solution**: Verify `buildDocIDToCitationMap()` logic in `ask.go`

# # Related Features

# ## API Server Citations

The API server (`cmd/api_server/main.go`) has similar citation
extraction:

``` go
func extractCitations(docs []*pb.Document) []Citation {
    // Parses metadata, deduplicates, formats for JSON response
}
```

API response includes `sources` array:

``` json
{
  "answer": "...",
  "sources": [
    {
      "url": "https://example.com",
      "title": "Article Title",
      "provider": "searxng",
      "score": 0.87,
      "publishedDate": "2024-03-15",
      "author": "Dr. Jane Smith"
    }
  ]
}
```

# ## Web Research Module

Web research configured in `.env`:

``` bash
# Enable web research
WEB_RESEARCH_ENABLED=1

# Search providers (fallback chain)
WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng

# SearxNG endpoint
SEARXNG_ENDPOINT=https://searx.be/search

# Brave API key (optional)
BRAVE_API_KEY=your_api_key_here
```

# # Implementation Summary

**CLI Implementation**: `cmd/fluxibri/commands/ask.go` - Lines 599-613:
`Citation` struct with metadata fields - Lines 615-697:
`extractCitationsFromDocs()` - metadata parsing - Lines 776-851:
`buildDocIDToCitationMap()` - doc ID to number mapping - Lines 853-871:
`processInlineCitations()` - regex marker replacement - Lines 699-774:
`displayCitations()` - formatted output

**API Implementation**: `cmd/api_server/main.go` - Lines 880-942:
`extractCitations()` with metadata extraction

**Prompt Template**: `pkg/orchestrator/server.go:2496` - Instructs LLM:
"include inline citations like \[doc-id\]"

**Search Metadata**: `cmd/search_endpoint/main.go:21` -
`searxResult.PublishedDate` field captured from search providers

# # Migration Notes

**Breaking Change**: Removed `--show-sources` flag

**Old behavior**:

``` bash
# Citations only with flag
./fluxibri ask "query" --show-sources
```

**New behavior**:

``` bash
# Citations always shown
./fluxibri ask "query"
```

**Impact**: Users relying on `--show-sources` flag can remove it (still
works but deprecated).

# # Future Enhancements

**Enhanced Citation Styles** (potential): - APA format: "(Smith,
2024)" - MLA format: "(Smith 15)" - Chicago format: "¹" - IEEE format:
"\[1\]"

**Additional Metadata** (when available from sources): - DOI (Digital
Object Identifier) - ISBN (for books) - Journal/Publisher information -
Access dates - Abstract/Summary previews

**Smart Citation Placement**: - Place markers at sentence ends
automatically - Group related citations: `[1][2][3]` → `[1-3]` - Detect
claim boundaries for more accurate placement

# # References

-   **CLI Implementation**: `cmd/fluxibri/commands/ask.go:599-871`
-   **API Server**: `cmd/api_server/main.go:880-942`
-   **Prompt Template**: `pkg/orchestrator/server.go:2496`
-   **Search Endpoint**: `cmd/search_endpoint/main.go:21`
-   **Commits**:
    - Initial feature: 21ca65f0f (2025-10-17)
    - Enhancements: af43a6188 (2025-10-18)
-   **Related**: `docs/2_how-to/guides/Writing_Style_Guide.md`
    (citation format)
