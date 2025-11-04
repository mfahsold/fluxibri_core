# Intelligent Web Search Package

## Overview

The `intelligent` package provides advanced web search capabilities with automatic query classification, parallel execution, and intelligent result ranking for Fluxibri.

## Key Features

- **🧠 Query Classification**: Automatically detects query type (technical, academic, news, etc.)
- **⚡ Parallel Search**: Concurrent execution across multiple search providers
- **🔗 Smart Deduplication**: Removes duplicate URLs across sources
- **📊 Multi-Factor Ranking**: Scores results by relevance, source quality, and freshness
- **🎯 Engine Optimization**: Selects best engines based on query type

## Quick Start

### Basic Usage

```go
import "github.com/mfahsold/fluxibri_core/pkg/webresearch/intelligent"

// Create adapter with SearxNG endpoint
adapter := intelligent.NewSearchAdapter(
    "http://searxng:8080/search",
    "", // optional API key
    []string{}, // optional fallback endpoints
)

// Perform intelligent search
results, err := adapter.Search(ctx, "kubernetes networking error", webresearch.SearchOpts{})
if err != nil {
    log.Fatal(err)
}

// Results are automatically classified, searched, and ranked
for _, result := range results {
    fmt.Printf("%s: %s\n", result.Title, result.URL)
}
```

### Advanced Usage

```go
// Create parallel searcher with multiple providers
providers := map[string]webresearch.SearchProvider{
    "searxng_primary": primarySearxNG,
    "searxng_fallback": fallbackSearxNG,
}

searcher := intelligent.NewParallelSearcher(providers)
searcher.SetTimeout(30 * time.Second)

// Perform search
results, err := searcher.Search(ctx, query, opts)
```

## Components

### QueryClassifier

Analyzes queries to determine their type and intent.

```go
classifier := intelligent.NewQueryClassifier()

// Classify query
queryType := classifier.Classify("golang context cancellation example")
// Returns: QueryTypeCode

// Get optimal engines for this type
weights := classifier.GetEngineWeights(queryType)
// Returns: {"github": 2.0, "gitlab": 1.5, "stackoverflow": 1.3}

// Get optimal result count
count := classifier.GetOptimalResultCount(queryType)
// Returns: 10
```

**Supported Query Types**:
- `QueryTypeGeneral`: Regular web searches
- `QueryTypeTechnical`: Error messages, configuration, technical docs
- `QueryTypeCode`: Programming examples, algorithms
- `QueryTypePackage`: Software packages, dependencies
- `QueryTypeAcademic`: Research papers, scholarly articles
- `QueryTypeNews`: Recent events, announcements
- `QueryTypeLocal`: Maps, locations, directions
- `QueryTypeSocial`: Social media content

### ParallelSearcher

Orchestrates concurrent searches across multiple providers.

```go
searcher := intelligent.NewParallelSearcher(providers)

// Search with automatic classification and parallel execution
results, err := searcher.Search(ctx, query, opts)

// Configure timeout
searcher.SetTimeout(45 * time.Second)
```

**Features**:
- Concurrent execution across all providers
- Individual timeout management
- Graceful failure handling
- Result aggregation and deduplication
- Multi-factor scoring and ranking

### SearchAdapter

Simple interface for integration.

```go
adapter := intelligent.NewSearchAdapter(endpoint, apiKey, fallbacks)

// Standard search interface
results, err := adapter.Search(ctx, query, opts)

// Implements webresearch.SearchProvider interface
name := adapter.Name() // Returns "intelligent_searxng"
```

## Classification Examples

### Technical Query

```go
query := "kubernetes pod connection refused error"
// Classified as: QueryTypeTechnical
// Engines: Stack Overflow (1.5), GitHub (1.3), Google (1.0)
// Categories: ["general", "it"]
// Result count: 10
```

### Code Query

```go
query := "golang context cancellation example implementation"
// Classified as: QueryTypeCode
// Engines: GitHub (2.0), GitLab (1.5), Stack Overflow (1.3)
// Categories: ["it"]
// Result count: 10
```

### Academic Query

```go
query := "transformer attention mechanism research paper 2024"
// Classified as: QueryTypeAcademic
// Engines: Google Scholar (1.8), arXiv (1.6), PubMed (1.5)
// Categories: ["science"]
// Result count: 15
```

### Package Query

```go
query := "npm install react router version"
// Classified as: QueryTypePackage
// Engines: NPM (2.0), PyPI (2.0), DockerHub (1.5)
// Categories: ["it", "packages"]
// Result count: 8
```

## Result Scoring

Results are scored using multiple factors:

```
Final Score = (Source Count × 0.2) +
              (Engine Weight × 0.4) +
              (Content Quality × 0.3) +
              (Freshness × 0.1)
```

### Source Count (20%)
Number of engines that found this result. More sources = higher score.

### Engine Weight (40%)
Average weight of engines based on query type. Technical queries prioritize technical engines.

### Content Quality (30%)
Evaluated based on:
- Title length and quality
- Snippet completeness
- URL cleanliness
- Domain authority

### Freshness (10%)
Publication recency:
- <1 day: 1.0
- <7 days: 0.8
- <30 days: 0.5
- >30 days: 0.2

## Testing

Run tests:

```bash
go test ./pkg/webresearch/intelligent/...
```

Run benchmarks:

```bash
go test -bench=. ./pkg/webresearch/intelligent/...
```

Expected results:
```
BenchmarkQueryClassifier_Classify-8           50000      25000 ns/op
BenchmarkQueryClassifier_GetEngineWeights-8   1000000    1200 ns/op
```

## Configuration

### Tuning Classification

Edit patterns in `query_classifier.go`:

```go
technicalPatterns: []*regexp.Regexp{
    regexp.MustCompile(`(?i)\b(error|exception|bug)\b`),
    regexp.MustCompile(`(?i)\byour_custom_pattern\b`),
}
```

### Adjusting Engine Weights

Modify `GetEngineWeights()`:

```go
case QueryTypeTechnical:
    return map[string]float64{
        "stackoverflow": 2.0,  // Increase weight
        "github":        1.8,
        "google":        0.5,  // Decrease weight
    }
```

### Customizing Result Count

Adjust `GetOptimalResultCount()`:

```go
case QueryTypeTechnical:
    return 15  // More results for technical queries
```

## Integration

### With SearxNG

```go
searxngClient := &searxng.Client{
    Endpoint: "http://searxng:8080/search",
    APIKey:   "",
    HTTP:     &http.Client{Timeout: 10 * time.Second},
}

adapter := intelligent.NewSearchAdapter(
    searxngClient.Endpoint,
    searxngClient.APIKey,
    []string{}, // fallbacks
)
```

### With Open WebUI

Configure in `docker-compose.yml`:

```yaml
environment:
  ENABLE_RAG_WEB_SEARCH: "true"
  RAG_WEB_SEARCH_ENGINE: "searxng"
  RAG_WEB_SEARCH_RESULT_COUNT: "10"
  SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>&format=json"
```

### With Custom Provider

Implement `webresearch.SearchProvider`:

```go
type CustomProvider struct{}

func (p *CustomProvider) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
    // Your implementation
}

func (p *CustomProvider) Name() string {
    return "custom_provider"
}

// Use in parallel searcher
providers := map[string]webresearch.SearchProvider{
    "searxng": searxngClient,
    "custom":  &CustomProvider{},
}
searcher := intelligent.NewParallelSearcher(providers)
```

## Performance

### Typical Latencies (Raspberry Pi 5)

| Query Type | Providers | Latency | Results |
|-----------|-----------|---------|---------|
| General | 1 | 1-2s | 5-8 |
| Technical | 1 | 2-3s | 10-12 |
| Academic | 1 | 4-6s | 12-15 |
| Parallel (3) | 3 | 2-3s | 20+ → 10 |

### Memory Usage

- Query Classifier: ~1MB
- Parallel Searcher: ~5MB per active search
- Result Processing: ~100KB per 100 results

### Optimization Tips

1. **Enable Parallel Execution**: Use multiple providers
2. **Tune Timeouts**: Balance speed vs completeness
3. **Adjust Result Counts**: More results = better quality after dedup
4. **Cache Results**: Implement Redis caching for repeated queries

## Monitoring

### Structured Logging

All operations emit structured logs:

```
🧠 [INTELLIGENT_SEARCH] Query classified: type=technical
✅ [INTELLIGENT_SEARCH] Search succeeded: results=12
📊 [INTELLIGENT_SEARCH] Results ranked: top_score=8.4
🎯 [INTELLIGENT_SEARCH] Search completed: duration=2.3s
```

### Metrics (Prometheus)

```
webresearch_search_total{query_type="technical",provider="searxng"}
webresearch_search_duration_seconds{query_type="technical"}
webresearch_results_count{query_type="technical"}
webresearch_deduplication_ratio{query_type="technical"}
```

## Troubleshooting

### No Results

**Check**: Provider connectivity
```go
resp, err := http.Get("http://searxng:8080/search?q=test&format=json")
```

**Check**: JSON format enabled in SearxNG settings.yml

### Poor Classification

**Solution**: Add custom patterns
```go
technicalPatterns: append(technicalPatterns,
    regexp.MustCompile(`(?i)\byour_pattern\b`),
)
```

### Slow Performance

**Solution 1**: Reduce timeout
```go
searcher.SetTimeout(15 * time.Second)
```

**Solution 2**: Enable parallel execution
```go
// Use multiple providers
providers := map[string]webresearch.SearchProvider{
    "primary": primaryClient,
    "secondary": secondaryClient,
}
```

**Solution 3**: Reduce result count
```go
opts := webresearch.SearchOpts{Count: 5}
```

## Best Practices

1. **Use Parallel Search**: Multiple providers = better results
2. **Set Appropriate Timeouts**: 30s for comprehensive, 10s for speed
3. **Monitor Performance**: Track latencies and adjust
4. **Tune Classification**: Add domain-specific patterns
5. **Enable Hybrid Search**: Combine with vector search for best quality

## Future Enhancements

- [ ] ML-based query classification
- [ ] Dynamic weight adjustment from feedback
- [ ] Semantic deduplication
- [ ] Result caching (Redis)
- [ ] Query expansion with synonyms
- [ ] Multi-language support

## Documentation

- [Integration Guide](../../../docs/how-to/Intelligent_Search_Integration_Guide.md)
- [Quick Start](../../../docs/how-to/deploy/SearxNG_Quick_Start.md)
- [System Prompts](../../../deploy/configs/system_prompts_rag.md)

## License

SPDX-License-Identifier: AGPL-3.0-or-later

## Authors

The Fluxibri Authors (2025)
