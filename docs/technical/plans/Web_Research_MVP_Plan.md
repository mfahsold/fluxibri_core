---
title: "Web Research MVP Plan"
summary: "Blueprint for a robust, extensible web research pipeline"
updated: 2025-09-29
---
We start small and steady; every fetch must earn its keep.

## Objectives
- Deliver high-signal context packs for Fluxibri agents while keeping vendor lock-in low.
- Respect publisher policies (robots.txt, rate limits) and surface transparent citations.
- Create a foundation that graduates into agentic research without rework.

## Source Strategy
- **Primary**: Brave Search API (Web + News) for fresh, first-party results with `search_lang`, `country`, and `freshness` controls. [Brave API Documentation][brave-docs]
- **Fallback**: Self-hosted SearxNG instance for privacy-preserving aggregation and resilience against vendor shifts. [SearxNG Documentation][searxng]
- **Context**: Microsoft is shuttering the legacy Bing Search API in 2025; their Azure AI Agents replacement requires tighter Azure coupling, so we avoid it for independence. [The Verge][bing-eol]

## Architecture Overview
```mermaid
flowchart LR
  Q[Query] --> S[Search Provider<br/>Brave or SearxNG]
  S --> RSL[Top Results JSON]
  RSL -->|respect rate limits + robots| F[Fetcher]
  F --> P[Parser/Extractor]
  P --> IDX[Ranker (BM25) + Reranker (Cross-Encoder)]
  IDX --> FO[Focus Mode<br/>Sentence Selection]
  FO --> CTX[Context Pack + Citations]
  CTX --> LLM[Fluxibri LLM]
```

## Component Notes
- **Search**
  - Brave: implement client with query, pagination, freshness windows, and locale hints; expose News vertical switch.
  - SearxNG: simple JSON HTTP interface; treat as optional fallback when Brave quota is hit or vendor policies change.
- **Fetcher & Compliance**
  - Wrap `net/http` client with user-agent override, connection pooling, and exponential backoff for 429/503.
  - Preflight `robots.txt` using a Google-compatible parser (e.g., `temoto/robotstxt` or `jimsmart/grobotstxt`), honoring `crawl-delay` when present. [Google Robots Guide][robots-guide]
- **Extractor**
  - Integrate `go-shiori/go-readability` for boilerplate stripping.
  - Optional Python sidecar with `trafilatura` for pages that defeat Readability (trigger via MIME/content heuristics).
- **Ranking**
  - Baseline lexical ranking via BM25 (Bleve) tuned with per-language analyzers (German, English to start).
  - Neural rerank with ONNX-converted `cross-encoder/ms-marco-MiniLM-L6-v2`; batch candidates to keep GPU/CPU inference bounded. [Bleve][bleve]
- **Focus Mode**
  - Segment candidate documents into sentences, score with BM25, and confirm top sentences with the cross-encoder.
  - Include ±1 neighboring sentence to preserve context and mitigate fragmentary quotes. [Focus Mode Study][focus-mode]
- **Citations**
  - Parse OpenGraph and Schema.org metadata (title, authors, `datePublished`) during fetch, normalise canonical URLs, and propagate into the final context pack. [Open Graph Protocol][ogp]

## Go Interfaces
```go
// SearchProvider retrieves ranked links for a query under specific locale/freshness constraints.
type SearchProvider interface {
    Search(ctx context.Context, q string, opts SearchOpts) ([]SearchResult, error)
}

type SearchOpts struct {
    Lang     string
    Country  string
    Freshness string // e.g. "past_week"
    Count    int
    Offset   int
}

// Fetcher retrieves HTML while exposing the resolved URL and HTTP metadata.
type Fetcher interface {
    Fetch(ctx context.Context, url string) (rawHTML []byte, finalURL string, meta HTTPMeta, err error)
}

// Extractor reduces HTML to a cleaned document with structured metadata.
type Extractor interface {
    Extract(ctx context.Context, rawHTML []byte, baseURL string) (Doc, error)
}

// Ranker scores documents lexically; Reranker refines the shortlist with a neural model.
type Ranker interface {
    RankBM25(query string, docs []Doc) []ScoredDoc
}

type Reranker interface {
    Rerank(ctx context.Context, query string, docs []Doc, topN int) []ScoredDoc
}

// WebResearcher orchestrates the full pipeline and delivers a context pack.
type WebResearcher interface {
    Research(ctx context.Context, q string, k int) (ContextPack, error)
}
```

## Pipeline Skeleton
```go
func (wr *DefaultWebResearcher) Research(ctx context.Context, q string, k int) (ContextPack, error) {
    results, err := wr.search.Search(ctx, q, SearchOpts{Lang: "de", Country: "DE", Freshness: "past_month", Count: 20})
    if err != nil { return ContextPack{}, err }

    pages := parallelMap(results, func(r SearchResult) Page {
        if !wr.robots.Allowed(r.URL, wr.UserAgent) {
            return Page{Err: ErrRobots}
        }
        html, finalURL, meta, err := wr.fetcher.Fetch(ctx, r.URL)
        if err != nil {
            return Page{Err: err}
        }
        doc, err := wr.extractor.Extract(ctx, html, finalURL)
        return Page{Doc: doc, Meta: meta, Err: err}
    })

    candidates := filterValid(pages)
    bm25 := wr.ranker.RankBM25(q, docsOf(candidates))
    top := head(bm25, 12)
    reranked := wr.reranker.Rerank(ctx, q, docsOf(top), 6)
    focused := selectSentences(reranked, q)
    return toContextPack(focused), nil
}
```

## Integration Hooks
- Ship the researcher behind a planner tool entry (`web.research`) so Fluxibri agents can request context when confidence is low.
- Offer quality tiers:
  - `cheap`: BM25 only.
  - `balanced`: BM25 + reranker.
  - `max_fidelity`: reranker + focus mode + refetch on redirect/404.
- Cache focused snippets with a short TTL in Warp Store; key by domain and query hash to limit duplication.
- Surface metrics: Recall@k, fetch latency (p50/p95), robots denials, Brave/Searx quota burn, reranker latency distribution.

## Implementation Checklist
- [ ] Brave API client with env-configured key, Web + News endpoints, pagination, and tests.
- [ ] Optional SearxNG client with health probe and graceful degradation.
- [ ] Fetcher enforcing robots checks, crawl-delay, and resilient retries/backoff.
- [ ] Readability extraction + trafilatura sidecar for hard cases.
- [ ] Bleve BM25 index tuned for German/English stopwords.
- [ ] ONNX cross-encoder service scoring top ~12 passages down to final 6.
- [ ] Focus-mode sentence selector with neighborhood stitching.
- [ ] Citation collector extracting OpenGraph/Schema metadata into the response payload.
- [ ] Planner/LLM prompt scaffolding that calls `web.research` when needed and cites sources inline.

## Expansion Path
1. Parallel multi-vertical queries (Web + News + site scoped) with canonical URL deduplication.
2. Domain policy layer (e.g., prefer official gov docs for regulatory topics).
3. Freshness bias toggles for news mode (`freshness=day`) and locale-specific boosts. [Brave News API][brave-news]
4. Agentic research upgrade: LangGraph or CrewAI orchestration with guardrails and review gates. [LangGraph][langgraph]

## Compliance & Safety Notes
- Fetch only publicly accessible content; avoid collecting sensitive personal data unless a lawful basis exists. [IAPP Overview][iapp]
- Log decisions for robots denials and highlight blocked domains in telemetry to inform allowlists.
- Document user-agent string and contact channels in `robots.txt` interactions to aid site operators.

## References
- [Brave API Documentation][brave-docs]
- [SearxNG Documentation][searxng]
- [Microsoft Bing API Sunset][bing-eol]
- [Robots.txt Best Practices][robots-guide]
- [go-readability Package][readability]
- [Bleve Search Engine][bleve]
- [Focus Mode for RAG Study][focus-mode]
- [Open Graph Protocol][ogp]
- [Cross-Encoder ms-marco-MiniLM-L6-v2][cross-encoder]
- [IAPP Web Scraping Overview][iapp]
- [LangGraph Project][langgraph]
- [Brave News API][brave-news]

[brave-docs]: https://api-dashboard.search.brave.com/app/documentation?utm_source=chatgpt.com
[searxng]: https://searxng.org/?utm_source=chatgpt.com
[bing-eol]: https://www.theverge.com/news/667517/microsoft-bing-search-api-end-of-support-ai-replacement?utm_source=chatgpt.com
[robots-guide]: https://developers.google.com/search/docs/crawling-indexing/robots/intro?utm_source=chatgpt.com
[readability]: https://pkg.go.dev/github.com/go-shiori/go-readability?utm_source=chatgpt.com
[bleve]: https://blevesearch.com/?utm_source=chatgpt.com
[focus-mode]: https://aclanthology.org/2025.coling-main.449.pdf?utm_source=chatgpt.com
[ogp]: https://ogp.me/?utm_source=chatgpt.com
[cross-encoder]: https://huggingface.co/cross-encoder/ms-marco-MiniLM-L6-v2?utm_source=chatgpt.com
[iapp]: https://iapp.org/news/a/the-state-of-web-scraping-in-the-eu?utm_source=chatgpt.com
[langgraph]: https://langchain-ai.github.io/langgraph/?utm_source=chatgpt.com
[brave-news]: https://api-dashboard.search.brave.com/app/documentation/news-search?utm_source=chatgpt.com
