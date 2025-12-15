# Intelligent Search Integration Guide

## Overview

This guide documents the intelligent web search integration for Fluxibri, featuring:

- **SearxNG** as the meta-search engine
- **Intelligent Query Classification** for optimal engine selection
- **Parallel Search Execution** across multiple sources
- **Result Deduplication and Ranking** for quality
- **Open WebUI Integration** with optimized RAG configuration

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                          Open WebUI                              │
│  (User Interface + RAG Orchestration)                            │
└────────────────────────────┬────────────────────────────────────┘
                             │
                             ▼
┌─────────────────────────────────────────────────────────────────┐
│                   Fluxibri Orchestrator                          │
│  (Query Processing + Result Aggregation)                         │
└────────────────────────────┬────────────────────────────────────┘
                             │
                             ▼
┌─────────────────────────────────────────────────────────────────┐
│              Intelligent Search Worker                           │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │ Query Classifier                                         │   │
│  │ - Analyzes query type (technical, academic, news, etc.) │   │
│  │ - Selects optimal engines and categories                │   │
│  │ - Determines result count and ranking weights           │   │
│  └──────────────────────────────────────────────────────────┘   │
│                             │                                    │
│                             ▼                                    │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │ Parallel Searcher                                        │   │
│  │ - Executes searches concurrently across engines         │   │
│  │ - Respects per-engine timeouts and rate limits          │   │
│  │ - Aggregates results as they arrive                     │   │
│  └──────────────────────────────────────────────────────────┘   │
│                             │                                    │
│                             ▼                                    │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │ Result Processor                                         │   │
│  │ - Deduplicates URLs across sources                      │   │
│  │ - Calculates relevance scores                           │   │
│  │ - Ranks by combined metrics                             │   │
│  └──────────────────────────────────────────────────────────┘   │
└────────────────────────────┬────────────────────────────────────┘
                             │
                             ▼
┌─────────────────────────────────────────────────────────────────┐
│                          SearxNG                                 │
│  ┌──────────────┬──────────────┬──────────────┬──────────────┐  │
│  │   Google     │  Stack Over  │   GitHub     │   Scholar    │  │
│  │   Bing       │  Wikipedia   │   arXiv      │   Reddit     │  │
│  │   DuckDuckGo │  And more... │   PyPI/NPM   │   News       │  │
│  └──────────────┴──────────────┴──────────────┴──────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

## Components

### 1. Query Classifier

**Location**: `pkg/webresearch/intelligent/query_classifier.go`

Analyzes search queries using pattern matching to classify them into types:

| Query Type | Patterns                     | Optimal Engines                | Result Count |
| ---------- | ---------------------------- | ------------------------------ | ------------ |
| General    | Default                      | Google, Bing, DuckDuckGo       | 5            |
| Technical  | error, API, docker, k8s      | Stack Overflow, GitHub, Docs   | 10           |
| Code       | function, algorithm, example | GitHub, GitLab, Stack Overflow | 10           |
| Package    | npm, pypi, dependency        | PyPI, NPM, DockerHub           | 8            |
| Academic   | research, paper, study       | Google Scholar, arXiv, PubMed  | 15           |
| News       | latest, today, breaking      | Google News, Bing News         | 5            |
| Local      | location, near, map          | OpenStreetMap, Google Maps     | 5            |

**Example Classifications**:

```go
// Technical query
"kubernetes networking error" → QueryTypeTechnical
  Engines: [Stack Overflow: 1.5, GitHub: 1.3, Google: 1.0]

// Code query
"golang context cancellation example" → QueryTypeCode
  Engines: [GitHub: 2.0, GitLab: 1.5, Stack Overflow: 1.3]

// Academic query
"machine learning attention mechanism research" → QueryTypeAcademic
  Engines: [Google Scholar: 1.8, arXiv: 1.6, PubMed: 1.5]
```

### 2. Parallel Searcher

**Location**: `pkg/webresearch/intelligent/parallel_searcher.go`

Orchestrates concurrent searches with intelligent result processing:

**Features**:
- Parallel execution across all configured providers
- Individual timeout management per provider
- Graceful handling of provider failures
- Result aggregation and deduplication
- Multi-factor scoring and ranking

**Scoring Algorithm**:

```
Final Score = (Source Count × 0.2) +
              (Engine Weight × 0.4) +
              (Content Quality × 0.3) +
              (Freshness × 0.1)

Where:
- Source Count: Number of engines that found this result
- Engine Weight: Average weight of engines based on query type
- Content Quality: Title length, snippet quality, URL cleanliness
- Freshness: Recency score (1.0 for <1 day, 0.8 for <7 days, etc.)
```

### 3. Search Adapter

**Location**: `pkg/webresearch/intelligent/adapter.go`

Provides a simple interface for integrating intelligent search:

```go
// Create adapter
adapter := intelligent.NewSearchAdapter(
    "http://searxng:8080/search",  // Primary endpoint
    "",                              // API key (optional)
    []string{},                      // Fallback endpoints
)

// Perform search
results, err := adapter.Search(ctx, query, webresearch.SearchOpts{})
```

### 4. SearxNG Configuration

**Location**: `deploy/compose/searxng/settings.yml`

Optimized configuration featuring:

- **Selected Engines**: Only high-quality engines enabled
- **Engine Weights**: Tuned for different categories
- **Parallel Processing**: HTTP/2 and connection pooling enabled
- **Timeout Configuration**: Balanced for speed and completeness
- **Category Mapping**: Intelligent routing based on query type

**Key Settings**:

```yaml
outgoing:
  request_timeout: 3.0
  max_request_timeout: 15.0
  enable_http2: true
  pool_connections: 100

search:
  engines:
    - name: stackoverflow
      weight: 1.2
      categories: [it, science]

    - name: github
      weight: 1.3
      categories: [it]

    - name: google scholar
      weight: 1.1
      categories: [science]
```

### 5. Open WebUI Integration

**Location**: `deploy/compose/docker-compose.yml` (open-webui service)

**Critical Configuration**:

```yaml
environment:
  # Enable RAG web search
  ENABLE_RAG_WEB_SEARCH: "true"
  RAG_WEB_SEARCH_ENGINE: "searxng"
  RAG_WEB_SEARCH_RESULT_COUNT: "10"
  RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
  SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>&format=json"

  # Context window (CRITICAL)
  OLLAMA_NUM_CTX: "16384"  # Minimum 8192, 16384+ recommended

  # RAG optimization
  CHUNK_SIZE: "500"
  CHUNK_OVERLAP: "100"
  ENABLE_RAG_HYBRID_SEARCH: "true"
  RAG_TOP_K: "5"
```

## Deployment

### Quick Start

1. **Ensure Prerequisites**:
   ```bash
   # SearxNG settings are configured
   ls deploy/compose/searxng/settings.yml

   # Docker compose is up to date
   docker compose version
   ```

2. **Start Services**:
   ```bash
   cd deploy/compose
   docker compose up -d searxng
   docker compose up -d open-webui
   ```

3. **Verify SearxNG**:
   ```bash
   # Test JSON format support
   curl -s "http://localhost:8888/search?q=test&format=json" | jq '.results | length'
   ```

4. **Configure Open WebUI**:
   - Navigate to Admin Panel → Settings → Documents
   - Verify "Enable Web Search" is enabled
   - Check SearxNG endpoint: `http://searxng:8080`
   - Set context length to 16384+ in Admin Panel → Models

### Production Deployment

#### Kubernetes (K3s)

1. **Deploy SearxNG**:
   ```bash
   helm install searxng deploy/k3s/searxng/ \
     --set ingress.enabled=true \
     --set ingress.hostname=searxng.yourdomain.com
   ```

2. **Configure Open WebUI**:
   ```bash
   kubectl set env deployment/open-webui \
     ENABLE_RAG_WEB_SEARCH=true \
     SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json \
     OLLAMA_NUM_CTX=16384
   ```

3. **Monitor**:
   ```bash
   # Check SearxNG logs
   kubectl logs -f deployment/searxng

   # Check search metrics
   kubectl port-forward svc/prometheus 9090:9090
   # Navigate to http://localhost:9090
   ```

#### Docker Swarm

```bash
# Deploy stack
docker stack deploy -c deploy/compose/docker-compose.yml fluxibri

# Scale SearxNG for redundancy
docker service scale fluxibri_searxng=3

# Monitor
docker service ls
docker service logs -f fluxibri_searxng
```

## Configuration

### Query Classification Tuning

Modify patterns in `pkg/webresearch/intelligent/query_classifier.go`:

```go
func NewQueryClassifier() *QueryClassifier {
    return &QueryClassifier{
        technicalPatterns: []*regexp.Regexp{
            regexp.MustCompile(`(?i)\b(error|exception|bug)\b`),
            // Add custom patterns here
        },
    }
}
```

### Engine Weight Adjustment

Tune weights based on your use case in `query_classifier.go`:

```go
func (qc *QueryClassifier) GetEngineWeights(queryType QueryType) map[string]float64 {
    switch queryType {
    case QueryTypeTechnical:
        return map[string]float64{
            "stackoverflow": 2.0,  // Increase for better technical results
            "github":        1.5,
            "google":        0.8,
        }
    }
}
```

### SearxNG Engine Selection

Edit `deploy/compose/searxng/settings.yml`:

```yaml
use_default_settings:
  engines:
    keep_only:
      - your_engine_1
      - your_engine_2
      # Remove engines you don't want
```

### Open WebUI RAG Settings

For technical documentation:
```yaml
CHUNK_SIZE: "800"           # Larger chunks preserve more context
CHUNK_OVERLAP: "200"        # More overlap for continuity
RAG_TOP_K: "10"             # More results for comprehensive answers
```

For general Q&A:
```yaml
CHUNK_SIZE: "500"           # Balanced
CHUNK_OVERLAP: "100"        # Standard
RAG_TOP_K: "5"              # Focused results
```

## Monitoring

### Metrics

Key metrics exposed by the intelligent search system:

| Metric                                | Description              | Labels                   |
| ------------------------------------- | ------------------------ | ------------------------ |
| `webresearch_search_total`            | Total searches performed | `query_type`, `provider` |
| `webresearch_search_duration_seconds` | Search duration          | `query_type`, `provider` |
| `webresearch_results_count`           | Number of results        | `query_type`, `provider` |
| `webresearch_deduplication_ratio`     | Duplicate removal rate   | `query_type`             |
| `searxng_provider_quota`              | SearxNG rate limits      | `provider`, `metric`     |

### Grafana Dashboard

Import the provided dashboard: `deploy/dashboards/intelligent_search.json`

**Key Panels**:
- Search volume by query type
- Average search duration
- Result quality metrics
- Engine performance comparison
- Deduplication effectiveness

### Logs

Structured logging with emoji markers for easy scanning:

```
🧠 [INTELLIGENT_SEARCH] Query classified: type=technical
🔗 [SEARXNG_HTTP] Sending HTTP request: url=http://searxng:8080...
✅ [SEARXNG_SUCCESS] Search succeeded: results=12
📊 [INTELLIGENT_SEARCH] Results ranked: top_score=8.4
🎯 [INTELLIGENT_SEARCH] Search completed: total_results=10 duration=2.3s
```

Filter logs by component:
```bash
# Query classification
docker logs fluxibri-orchestrator 2>&1 | grep "INTELLIGENT_SEARCH"

# SearxNG communication
docker logs fluxibri-orchestrator 2>&1 | grep "SEARXNG"

# Result processing
docker logs fluxibri-orchestrator 2>&1 | grep "Result"
```

## Troubleshooting

### No Search Results

**Symptoms**: Open WebUI web search returns no results

**Diagnosis**:
1. Check SearxNG is accessible:
   ```bash
   curl http://localhost:8888/search?q=test&format=json
   ```

2. Verify JSON format is enabled in `settings.yml`:
   ```yaml
   search:
     formats:
       - html
       - json  # Must be present
   ```

3. Check orchestrator can reach SearxNG:
   ```bash
   docker exec fluxibri-orchestrator curl http://searxng:8080/search?q=test&format=json
   ```

4. Review logs for errors:
   ```bash
   docker logs fluxibri-orchestrator 2>&1 | grep -i error
   ```

### Poor Result Quality

**Symptoms**: Irrelevant or low-quality results

**Solutions**:

1. **Increase result count**: More results → better deduplication
   ```yaml
   RAG_WEB_SEARCH_RESULT_COUNT: "15"  # Up from 10
   ```

2. **Tune engine weights**: Adjust weights in `query_classifier.go`

3. **Enable hybrid search**: Combines vector and keyword search
   ```yaml
   ENABLE_RAG_HYBRID_SEARCH: "true"
   ```

4. **Add reranking**: Use CrossEncoder for better relevance
   ```yaml
   RAG_RERANKING_MODEL: "cross-encoder/ms-marco-MiniLM-L-6-v2"
   ```

### Slow Search Performance

**Symptoms**: Searches take >5 seconds

**Diagnosis & Solutions**:

1. **Check SearxNG response times**:
   ```bash
   time curl "http://localhost:8888/search?q=test&format=json"
   ```
   Should be <3s. If not:
   - Reduce enabled engines
   - Adjust timeouts in settings.yml
   - Check network latency

2. **Enable parallel requests**:
   ```yaml
   RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
   ```

3. **Review timeout settings**:
   ```yaml
   outgoing:
     request_timeout: 3.0          # Faster engines
     max_request_timeout: 15.0     # Academic engines
   ```

4. **Check orchestrator performance**:
   ```bash
   docker stats fluxibri-orchestrator
   ```
   If CPU is high, consider scaling or optimization.

### Context Window Issues

**Symptoms**: Truncated responses, incomplete answers

**Solution**: Increase context window
```yaml
OLLAMA_NUM_CTX: "16384"  # Or higher: 32768, 65536
```

**Note**: Larger context = more memory usage. Monitor with:
```bash
docker stats fluxibri-ollama
```

## Best Practices

### 1. Query Optimization

**Good Queries** (specific, context-rich):
- ❌ "python error"
- ✅ "python TypeError: 'NoneType' object is not subscriptable"

- ❌ "how to deploy"
- ✅ "how to deploy kubernetes service with ingress nginx"

### 2. Context Window Management

- **Minimum**: 8192 tokens (basic web search)
- **Recommended**: 16384 tokens (standard use)
- **Optimal**: 32768+ tokens (complex research)

Trade-off: Higher context = better quality but slower inference

### 3. Result Count Tuning

- **General queries**: 5-8 results
- **Technical queries**: 10-15 results
- **Research queries**: 15-20 results

More results provide better coverage after deduplication.

### 4. Engine Selection

Enable engines relevant to your use case:
- **Developer tools**: GitHub, Stack Overflow, NPM, PyPI
- **Research**: Google Scholar, arXiv, PubMed
- **General**: Google, Bing, DuckDuckGo
- **Privacy**: Brave, Qwant

Disable engines you don't need for better performance.

### 5. Monitoring and Iteration

- Track search quality metrics
- Review user feedback
- Adjust engine weights based on results
- Monitor for degraded engines
- Update SearxNG settings quarterly

## System Prompts

For optimal results, use the research-backed prompts in:
`deploy/configs/system_prompts_rag.md`

Key prompt types:
- **General Web Search**: Balanced accuracy and completeness
- **Technical/Code**: Prioritizes accuracy and working examples
- **Academic**: Emphasizes citations and methodology
- **News**: Focus on recency and source diversity
- **Multi-Step**: Chain-of-thought for complex queries

Configure in Open WebUI Admin Panel → Models → System Prompt

## Performance Benchmarks

Typical performance on Raspberry Pi 5 (8GB):

| Query Type           | Search Time | Results  | Memory |
| -------------------- | ----------- | -------- | ------ |
| General              | 1-2s        | 5-8      | ~200MB |
| Technical            | 2-3s        | 10-12    | ~250MB |
| Academic             | 4-6s        | 12-15    | ~300MB |
| Parallel (3 engines) | 2-3s        | 20+ → 10 | ~350MB |

## Future Enhancements

### Planned Features

1. **ML-based Classification**: Replace regex with trained model
2. **Dynamic Weight Adjustment**: Learn from user feedback
3. **Advanced Deduplication**: Semantic similarity matching
4. **Result Caching**: Redis-based result cache
5. **Multi-language Support**: Automatic translation
6. **Query Expansion**: Synonym and related term expansion

### Research Areas

- **Hybrid Ranking**: Combine BM25, vector similarity, and LLM scoring
- **Personalization**: User-specific engine preferences
- **Federated Search**: Multiple SearxNG instances
- **Privacy Enhancements**: Query anonymization

## References

- [SearxNG Documentation](https://docs.searxng.org/)
- [Open WebUI RAG Guide](https://docs.openwebui.com/tutorials/tips/rag-tutorial/)
- [Prompt Engineering for RAG](https://www.promptingguide.ai/research/rag)
- [OpenAI GPT-4.1 Prompting Guide](https://cookbook.openai.com/examples/gpt4-1_prompting_guide)

## Support

For issues or questions:
- GitHub Issues: [fluxibri_core/issues](https://github.com/mfahsold/fluxibri_core/issues)
- Documentation: `docs/2_how-to/`
- Logs: `docker logs fluxibri-orchestrator`

---

Last Updated: 2025-11-04
