---
title: "CLI Citations Feature"
summary: "How to display web research sources and citations in the CLI"
updated: 2025-10-17
---

# CLI Citations Feature

## Overview

The `--show-sources` flag displays web research citations and source URLs after the answer. This makes it easy to verify information and explore the sources that informed the response.

## Usage

```bash
# Basic usage
./fluxibri ask "explain quantum physics" --show-sources

# With no progress bar for cleaner output
./fluxibri ask "what is fluxibri?" --show-sources --no-progress

# Combined with other flags
./fluxibri ask "explain cascade system" --show-sources --docs 5 --verbose
```

## Citation Format

When sources are available, they appear after the answer:

```
📚 Sources:

🌐 Web Research:
   [1] Explain cascade refrigeration system
       🔗 https://www.ques10.com/p/36058/explain-cascade-refrigeration-system-1/
       📡 Provider: duckduckgo (score: 3.49)
   
   [2] Web Source Title
       🔗 https://example.com/article
       📡 Provider: searxng (score: 0.85)

📖 Local Context:
   [1] Fluxibri Architecture Overview
       📄 docs/technical/architecture/Overview.md
```

## Citation Types

### Web Research Sources 🌐
- **URL**: Direct link to the source
- **Title**: Article or page title
- **Provider**: Search provider (duckduckgo, searxng, brave, etc.)
- **Score**: Relevance score (0.0-1.0+)

### Local Context Sources 📖
- **Title**: Document title from metadata
- **Path**: File path in the workspace
- **Score**: Relevance to query (when available)

## Metadata Extraction

Citations are extracted from `Document.Metadata` JSON:

```json
{
  "url": "https://example.com/article",
  "title": "Article Title",
  "provider": "searxng",
  "score": 0.87
}
```

**Alternative field names** (for compatibility):
- `citation_url` (fallback for `url`)
- `citation_title` (fallback for `title`)

## Behavior

### When Citations Appear

Citations are displayed when:
- ✅ `--show-sources` flag is set
- ✅ Query triggered document retrieval
- ✅ Retrieved documents have metadata with URLs

### When Citations Don't Appear

No citations shown when:
- ❌ Query is simple/factual (e.g., "what is 2+2?")
- ❌ No retrieval needed (model answers from knowledge)
- ❌ Retrieved documents lack URL metadata

## Implementation Details

### Citation Deduplication

The same URL from multiple documents is shown **only once**:

```go
seen := make(map[string]bool)
for _, doc := range docs {
    if seen[citation.URL] { continue }
    seen[citation.URL] = true
    citations = append(citations, citation)
}
```

### Web vs Local Categorization

Sources are categorized based on metadata:

- **Web**: Has `provider` field (searxng, brave, duckduckgo, etc.)
- **Local**: No provider (local documents from workspace)

### Display Order

1. **Web Research**: Shown first (most queries use web research)
2. **Local Context**: Shown second (workspace documentation)

Each category is numbered independently: `[1]`, `[2]`, `[3]`, etc.

## Troubleshooting

### No Sources Shown

**Problem**: `--show-sources` flag set but no sources displayed

**Causes**:
1. Query didn't trigger retrieval (simple factual question)
2. Retrieved documents lack URL metadata
3. Web research disabled (`WEB_RESEARCH_ENABLED=0`)

**Solutions**:
- Try a more complex query that needs research
- Check web research is enabled in `.env`
- Verify search providers are configured (SearxNG, Brave)

### Missing URL/Title

**Problem**: Source shown but missing URL or title

**Cause**: Document metadata incomplete

**Solution**: Check metadata extraction in web research module:
- Verify search provider returns complete metadata
- Check `cmd/search_endpoint/main.go` metadata mapping
- Ensure `url` and `title` fields present in document metadata

### Duplicate Sources

**Problem**: Same source shown multiple times

**Cause**: Documents have different URLs that resolve to same page (http vs https, www vs non-www)

**Solution**: Citation extraction already deduplicates by exact URL. Different URL variants are treated as separate sources.

## Related Features

### API Server Citations

The API server (`cmd/api_server/main.go`) has similar citation extraction:

```go
func extractCitations(docs []*pb.Document) []Citation {
    // Parses metadata, deduplicates, formats for JSON response
}
```

API response includes `sources` array:

```json
{
  "answer": "...",
  "sources": [
    {
      "url": "https://example.com",
      "title": "Article Title",
      "provider": "searxng",
      "score": 0.87
    }
  ]
}
```

### Web Research Module

Web research configured in `.env`:

```bash
# Enable web research
WEB_RESEARCH_ENABLED=1

# Search providers (fallback chain)
WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng

# SearxNG endpoint
SEARXNG_ENDPOINT=https://searx.be/search

# Brave API key (optional)
BRAVE_API_KEY=your_api_key_here
```

## Future Enhancements

**Inline Citation Markers** (planned):
```
The cascade system uses multiple stages [1][2] to achieve
lower temperatures than single-stage systems [3].

📚 Sources:
   [1] https://example.com/cascade-basics
   [2] https://example.com/multi-stage
   [3] https://example.com/temperature-limits
```

**Citation Styles** (planned):
- APA format
- MLA format
- Chicago format
- IEEE format

**Additional Metadata** (when available):
- Author names
- Publication dates
- Document types (article, paper, blog, etc.)
- Preview snippets

## References

- **Implementation**: `cmd/fluxibri/commands/ask.go:597-737`
- **API Server**: `cmd/api_server/main.go:882-932`
- **Web Research**: `cmd/search_endpoint/`
- **Commit**: 21ca65f0f (2025-10-17)
