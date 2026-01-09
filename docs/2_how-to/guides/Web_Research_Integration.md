---
title: "Web Research Integration Guide"
updated: 2026-01-09
---

# Web Research Integration Guide

Fluxibri includes integrated web research capabilities via SearxNG and
intelligent content extraction. This guide covers setup, configuration,
and usage patterns.

# # Overview

The web research system consists of three main components:

-   **SearxNG Client** (`pkg/web/searxng`): Privacy-respecting
    metasearch integration
-   **Content Extractor** (`pkg/web/extract`): HTML parsing with
    readability algorithms
-   **Web Research Service** (`pkg/webresearch`): Orchestration layer
    with caching and metadata

# # Architecture

# ## Web Research Pipeline

``` mermaid
graph LR
    Query[📝 User Query] --> Analyzer{🔍 Query<br/>Analyzer}
    Analyzer -->|needs web data| Trigger[✅ Trigger<br/>Web Research]
    Analyzer -->|local only| Skip[⏭️ Skip]

    Trigger --> SearxNG[🌐 SearxNG<br/>Client]
    SearxNG --> Results[📋 Search<br/>Results]
    Results --> Fetch[📥 Fetch<br/>HTML]
    Fetch --> Extract[🔧 Content<br/>Extractor]

    Extract --> Security[🛡️ Security<br/>Filters]
    Security --> Clean[✨ Clean &<br/>Normalize]
    Clean --> Cache[(💾 Web<br/>Archive)]
    Cache --> Docs[📚 Document<br/>List]
    Docs --> Merge[🔀 Merge with<br/>Local Results]

    style SearxNG fill:#9f9,stroke:#333,stroke-width:2px
    style Extract fill:#f96,stroke:#333,stroke-width:2px
    style Security fill:#f66,stroke:#333,stroke-width:2px
    style Cache fill:#99f,stroke:#333,stroke-width:2px
```

# ## Content Extraction Flow

``` mermaid
flowchart TD
    HTML[📄 Raw HTML] --> Parse[🔍 Parse<br/>HTML Tree]
    Parse --> Title[📌 Extract Title]
    Parse --> Text[📝 Extract Text]
    Parse --> Links[🔗 Extract Links]
    Parse --> Images[🖼️ Extract Images]
    Parse --> Meta[📋 Extract Metadata]

    Text --> StripScripts[❌ Strip Scripts]
    StripScripts --> StripStyles[❌ Strip Styles]
    StripStyles --> Sanitize[🧹 Sanitize]
    Sanitize --> Normalize[📏 Normalize]

    Links --> ValidateURL[✔️ Validate URLs]
    Images --> ValidateURL

    Title --> Combine[🔧 Combine]
    Normalize --> Combine
    ValidateURL --> Combine
    Meta --> Combine

    Combine --> Validate{✅ Validate<br/>Quality}
    Validate -->|pass| Output[✨ Extracted<br/>Content]
    Validate -->|fail| Error[❌ Validation<br/>Error]

    style StripScripts fill:#f99,stroke:#333
    style StripStyles fill:#f99,stroke:#333
    style Sanitize fill:#ff9,stroke:#333
    style Validate fill:#9f9,stroke:#333
```

# # Configuration

# ## Environment Variables

``` bash
# SearxNG Configuration
SEARXNG_BASE_URL=https://searx.work  # Public SearxNG instance
SEARXNG_API_KEY=                      # Optional API key
SEARXNG_TIMEOUT=10s                   # Request timeout
SEARXNG_RATE_LIMIT=100ms              # Rate limiting
SEARXNG_MAX_RESULTS=20                # Max results per query

# Content Extraction
MAX_CONTENT_LENGTH=50000              # Max content size (bytes)
EXTRACTION_TIMEOUT=5s                 # Extraction timeout
STRIP_SCRIPTS=true                    # Remove JavaScript
STRIP_STYLES=true                     # Remove CSS

# Web Research Tier
WEB_RESEARCH_TIER=small               # Worker tier: micro, small, big
WEB_ARCHIVE_ENABLED=true              # Enable result caching

# Dev Up Startup Demo (local endpoint)
WEB_RESEARCH_LOCAL=1                  # start local Go search endpoint for the startup demo (default)
SEARCH_ENDPOINT_PORT=8077             # port for local endpoint (http://127.0.0.1:8077/search)
SEARXNG_ENDPOINT=                     # if empty, Dev Up will override to the local endpoint for the demo
SEARXNG_FALLBACKS=                    # optional CSV list of public instances to try if local endpoint disabled
SEARXNG_DISCOVER=1                    # append a few public instances from searx.space as additional fallbacks
WEB_RESEARCH_DEBUG=0                  # set 1 to print attempted endpoints during startup
```

# ## SearxNG Instance Setup

You can use public instances or self-host:

``` bash
# Docker Compose example
docker run -d \
  --name searxng \
  -p 8080:8080 \
  -v "${PWD}/searxng:/etc/searxng" \
  searxng/searxng:latest
```

Set `SEARXNG_BASE_URL=http://localhost:8080` to use your local instance.

# # Usage Patterns

# ## Basic Web Search

``` go
import (
    "github.com/mfahsold/fluxibri_core/pkg/web/searxng"
)

// Create client
config := searxng.DefaultClientConfig()
config.BaseURL = "https://searx.work"
client := searxng.NewClient(config)

// Search with options
results, err := client.Search(ctx, "quantum computing", searxng.SearchOptions{
    Language:   "en",
    Category:   "science",
    TimeRange:  "month",
    SafeSearch: 1,
})
```

# ## Content Extraction

``` go
import (
    "github.com/mfahsold/fluxibri_core/pkg/web/extract"
)

// Create extractor
config := extract.DefaultReadabilityConfig()
extractor := extract.NewContentExtractor(config)

// Extract from HTML
content, err := extractor.Extract(ctx, htmlContent, baseURL)

// Access extracted data
fmt.Println("Title:", content.Title)
fmt.Println("Text:", content.Text)
fmt.Println("Word Count:", content.WordCount)
fmt.Println("Links:", content.Links)
```

# ## Orchestrator Integration

The orchestrator automatically triggers web research based on query
analysis:

``` go
// Web research is triggered when:
// 1. Query contains web indicators ("latest", "current", "news")
// 2. No sufficient context in local retrieval
// 3. WEB_RESEARCH_TIER is configured

resp, err := orchestratorClient.Ask(ctx, &pb.QueryRequest{
    Prompt: "What are the latest developments in quantum computing?",
    // Web research will be triggered automatically
})
```

# # Security Features

# ## Content Extraction Security

The content extractor includes multiple security layers:

1.  **Script Filtering**: Removes JavaScript, VBScript, data URLs
2.  **Injection Protection**: Filters eval(), setTimeout(), event
    handlers
3.  **URL Validation**: Whitelist-based scheme validation (http, https,
    ftp)
4.  **Content Limits**: Configurable maximum content length
5.  **HTML Sanitization**: Removes control characters, normalizes
    whitespace

# ## Rate Limiting

Automatic rate limiting prevents abuse:

``` go
config := searxng.DefaultClientConfig()
config.RateLimit = 100 * time.Millisecond  // Min delay between requests
config.RetryAttempts = 3                   // Retry on failure
config.RetryDelay = time.Second            // Delay between retries
```

# # Caching & Performance

# ## Web Archive

Results are cached to reduce latency and external requests:

``` bash
# Enable caching
WEB_ARCHIVE_ENABLED=true
WEB_ARCHIVE_TTL=3600  # Cache TTL in seconds
```

The archive stores: - Search results with metadata - Extracted content -
URL-to-document mappings

# ## Performance Tips

1.  **Use appropriate timeouts**: Balance between reliability and
    latency
2.  **Configure max results**: Lower values = faster responses
3.  **Enable caching**: Reduces redundant fetches
4.  **Choose worker tier**: Match computational needs to tier

# # Monitoring

# ## Metrics

Web research exposes Prometheus metrics:

    fluxibri_web_search_total          # Total search requests
    fluxibri_web_search_duration       # Search latency
    fluxibri_web_extraction_total      # Extraction attempts
    fluxibri_web_extraction_errors     # Extraction failures
    fluxibri_web_cache_hits            # Cache hit rate

# ## Health Checks

``` bash
# Check SearxNG connectivity
curl "${SEARXNG_BASE_URL}/search?q=test&format=json"

# Check orchestrator web research
fluxibri self-check --web-research
```

# # Troubleshooting

# ## Common Issues

**Problem**: `connection refused` errors

``` bash
# Solution: Verify SearxNG is reachable
curl $SEARXNG_BASE_URL/search?q=test&format=json

# Check firewall rules
sudo ufw status
```

**Problem**: Empty search results

``` bash
# Solution: Check SearxNG instance configuration
# Ensure engines are enabled in searxng/settings.yml
```

**Problem**: Content extraction timeouts

``` bash
# Solution: Increase timeout
EXTRACTION_TIMEOUT=10s
MAX_CONTENT_LENGTH=100000
```

**Problem**: Rate limiting errors

``` bash
# Solution: Adjust rate limit settings
SEARXNG_RATE_LIMIT=200ms  # Increase delay
SEARXNG_TIMEOUT=15s       # Allow more time
```

# ## Debug Logging

Enable detailed logging:

``` bash
FLUXIBRI_LOG_LEVEL=debug
WEB_RESEARCH_DEBUG=true
```

> **Full Configuration**: See [Environment Variables
> Reference](../../3_reference/Environment_Variables_Complete.md) for complete
> FLUXIBRI_LOG_LEVEL options and other logging settings.

# # Advanced Topics

# ## Custom Search Engines

Configure SearxNG to use specific engines:

``` yaml
# searxng/settings.yml
search:
  engines:
    - name: google
      disabled: false
    - name: duckduckgo
      disabled: false
    - name: arxiv
      disabled: false  # Enable for academic papers
```

# ## Content Extraction Customization

``` go
config := extract.ReadabilityConfig{
    MaxContentLength: 100000,
    Timeout:          10 * time.Second,
    StripScripts:     true,
    StripStyles:      true,
    StripImages:      false,  // Keep images
    StripLinks:       false,  // Keep citations
    AllowedSchemes:   []string{"http", "https"},
    MinTextRatio:     0.1,
}
```

# ## Multi-Language Support

``` go
// Search in specific language
results, err := client.Search(ctx, query, searxng.SearchOptions{
    Language: "de",  // German results
    Country:  "DE",  // From Germany
})
```

# # Integration with Retrieval

Web research results are merged with local retrieval:

    Local Documents (Warp-Core/Redis)
             +
    Web Research Results (SearxNG)
             ↓
        Reranking (RRF/ONNX)
             ↓
       Top-K Documents
             ↓
        LLM Prompt

Configure merging behavior:

``` bash
# Retrieval weights
LOCAL_RETRIEVAL_WEIGHT=0.7
WEB_RESEARCH_WEIGHT=0.3

# Reranking provider
RERANK_PROVIDER=rrf  # Use Reciprocal Rank Fusion
```

# # References

-   [SearxNG Documentation](https://docs.searxng.org/)
-   [Reranking Guide](Reranking_Integration.md)
-   [Latent Reasoning Guide](Latent_Reasoning_Integration.md)
-   [API Documentation](../reference/API_Documentation.md)

# # Next Steps

-   Set up a local SearxNG instance for development
-   Experiment with different search categories and time ranges
-   Integrate with custom content extraction pipelines
-   Monitor performance and tune rate limits
