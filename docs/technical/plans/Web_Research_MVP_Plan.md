---
title: "Web Research MVP Plan"
summary: "Blueprint for a robust, extensible web research pipeline"
updated: 2025-10-02
---
We start small and steady; every fetch must earn its keep.

## Objectives
- Deliver high-signal context packs for Fluxibri agents while keeping vendor lock-in low.
- Respect publisher policies (robots.txt, rate limits) and surface transparent citations.
- Create a foundation that graduates into agentic research without rework.

## Immediate Next Steps
- Build the Brave Search client (query builder, response DTOs, quota guard) with fixture-driven unit tests.
- Add the SearxNG fallback client plus a lightweight health probe so Phase 1 handles provider failover.
- Implement the HTTP fetcher with robots.txt enforcement, retry/backoff, and cache integration driven by the new config knobs.
- Expose a thin `DefaultResearcher` that wires providers, fetcher, extractor, and ranking stubs so orchestrator tests can execute against fakes.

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
  - Stream raw HTML snapshots that pass robots checks into a Warp Core ingest topic so offline reruns and audit tooling can reuse the material.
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
  - Deliver cleaned documents + metadata to the Warp Store via the micro worker queue (`jobs.micro`) so each research run enriches the retrieval corpus.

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

## Integration Roadmap

| Phase | Target | Scope | Exit Criteria |
| ----- | ------ | ----- | ------------- |
| **0 – Foundations** | Sprint 1 | Config flags (`WEB_RESEARCH_ENABLED`, provider env), feature flag plumbing, CLI stub (`fluxibri tools web-research --dry-run`) | Config toggles merged, dry-run returns mock payload, no production traffic |
| **1 – MVP Fetch & Focus** | Sprint 2–3 | Brave + SearxNG clients, fetcher/robots compliance, Readability extraction, BM25 ranking, focus-mode snippets, citations | `web.research` tool returns ≤6 cited snippets with latency < 5 s p95 on baseline queries |
| **2 – Quality & Metrics** | Sprint 4 | Cross-encoder reranker service, metrics pipeline (`metrics/webresearch/*.jsonl`), Prometheus counters (`webresearch_fetch_seconds`, `webresearch_robots_denied_total`), CLI/Orchestrator logs | Dashboard in Grafana shows success/latency/robots metrics; reranker improves success rate ≥10% on evaluation set |
| **3 – Agent Orchestration** | Sprint 5 | Planner integration (confidence gating), tool selection heuristics, critic citation checks, adaptive quality tiers, cached snippet reuse | `AGENT_CRITIC_ENABLED` path uses `web.research` in ≤25% of turns with critic-verified citations; fallback & escalation policies documented |
| **4 – Hardening** | Sprint 6+ | WASP prompt-injection tests, domain allow/deny lists, preflight heuristics (freshness bias, locale hints), cache invalidation, documentation | WASP suite passes, docs updated, backlog stories closed |

Dependencies:
- Phase 0 depends on configuration schema review with the orchestrator team.
- Phase 2 metrics require the shared telemetry library from `pkg/metrics` to expose counters/histograms.
- Phase 3 uses the agent evaluation harness (`AGNT-01`) for regression tracking before rollout.

## Interfaces & Configuration

- **Orchestrator Tooling**: expose `web.research` via the planner registry with options `{quality_tier, freshness, max_results}`. Feature flag defaults to `false` until Phase 2 completes.
- **Orchestrator integration (Phase 1)**: the orchestrator now appends live web research snippets when `WEB_RESEARCH_ENABLED=1` and internal retrieval is sparse. CLI (`fluxibri tools web-research`) can run live queries for manual validation.
- **Environment Variables**:
  - `WEB_RESEARCH_ENABLED` (bool) – master toggle.
  - `WEB_RESEARCH_PROVIDER_PRIORITY` (comma list) – e.g. `brave,searxng`.
  - `BRAVE_API_KEY`, `BRAVE_DEFAULT_COUNTRY`, `BRAVE_DEFAULT_LANGUAGE`, `BRAVE_FRESHNESS_DEFAULT`.
  - `SEARXNG_ENDPOINT`, `SEARXNG_TIMEOUT`, `SEARXNG_USER`.
  - `WEB_RESEARCH_CACHE_TTL`, `WEB_RESEARCH_USER_AGENT`, `WEB_RESEARCH_MAX_PARALLEL_FETCHES`.
- **CLI / API Surfaces**:
  - CLI: `fluxibri tools web-research --query "<q>" --tier balanced --lang de-DE` for manual checks.
  - REST: optional `/v1/tools/web-research` endpoint mirroring CLI contract (Phase 3) so external callers can fetch context packs.

## Observability & Metrics

- Prometheus counters/histograms: `webresearch_requests_total{provider,tier}`, `webresearch_fetch_seconds_bucket{provider}`, `webresearch_rerank_seconds_bucket`, `webresearch_cache_hits_total`, `webresearch_robots_denied_total`.
- JSONL audit trail per request under `metrics/agents/webresearch/` capturing query, provider, latency, snippets returned, citations, and errors.
- Dashboards: integrate with `Agent Reliability & Evaluation` board for success vs. citation coverage, plus energy metrics (tokens/Joule) when the reranker is GPU backed.
- Alerts: trigger warning if robots denials spike (>30% in 5 mins) or Brave quota usage exceeds 80% of daily allocation.

## Testing Strategy

- Unit tests for search clients, robots enforcement, extractor fallbacks, and ranking.
- Integration tests running against mocked Brave/SearxNG fixtures and local HTML snapshots.
- End-to-end scenario tests through the orchestrator, executed via the agent evaluation harness (WebArena tasks flagged `web_research`).
- Compliance tests: run WASP prompt-injection suites with `web.research` enabled and ensure no unsafe actions are executed; verify robots compliance using curated allow/deny fixtures.
- Load tests: simulate burst queries (e.g. 50 req/min) to validate rate limiting, caching, and backoff.

## Implementation Checklist
- **Phase 0**
  - [x] Config toggles (`WEB_RESEARCH_*`), CLI dry-run, env documentation.
  - [x] Provider priority parser + validation.
- **Phase 1**
  - [x] Brave API client with pagination, freshness, locale filters, tests.
  - [x] Optional SearxNG client with health probe and graceful degradation.
  - [x] Fetcher enforcing robots checks, crawl-delay, resilient retries/backoff.
  - [x] Readability extraction + trafilatura sidecar for hard cases.
  - [ ] Bleve BM25 index tuned for German/English analyzers.
  - [ ] Focus-mode sentence selector with neighborhood stitching.
  - [ ] Citation collector extracting OpenGraph/Schema metadata into the response payload.
  - [ ] Warp Core ingestion path that streams cleaned docs + citations to the micro worker queue for indexing.
- **Phase 2**
  - [ ] ONNX cross-encoder reranker service (CPU/GPU configs) scoring top ~12 passages down to final 6.
  - [ ] Prometheus + JSONL metrics wiring.
  - [ ] Grafana dashboard panels + alerts.
- **Phase 3**
  - [ ] Planner/LLM prompt scaffolding calling `web.research` with quality tiers.
  - [ ] Cache integration with Warp Store + TTL invalidation.
  - [ ] Critic citation verification + fallback policies.
- **Phase 4**
  - [ ] WASP regression suite for tool usage.
  - [ ] Domain policy allow/deny lists + audit trail.
  - [ ] Documentation updates (API, Quickstart, operator guide).

## Expansion Path
1. Parallel multi-vertical queries (Web + News + site scoped) with canonical URL deduplication.
2. Domain policy layer (e.g., prefer official gov docs for regulatory topics).
3. Freshness bias toggles for news mode (`freshness=day`) and locale-specific boosts. [Brave News API][brave-news]
4. Agentic research upgrade: LangGraph or CrewAI orchestration with guardrails and review gates. [LangGraph][langgraph]

## Compliance & Safety Notes
- Fetch only publicly accessible content; avoid collecting sensitive personal data unless a lawful basis exists. [IAPP Overview][iapp]
- Log decisions for robots denials and highlight blocked domains in telemetry to inform allowlists.
- Document user-agent string and contact channels in `robots.txt` interactions to aid site operators.
- Align with OWASP LLM Top 10: treat fetched HTML as untrusted input, sanitise prompts before passing into the LLM, and ensure tool responses flow through the critic before final answers.

## Risks & Mitigations

| Risk | Impact | Mitigation |
| ---- | ------ | ---------- |
| Brave quota exhaustion | No fresh results | Automatic fallback to SearxNG; alert on quota >80%; cache heated queries |
| Robots non-compliance | Legal exposure, blocklisting | Preflight robots check with caching; audit log of denials; manual allowlist overrides |
| Prompt injection via fetched content | Hallucinations, unsafe actions | Critic verifies citations; strip scripts/forms; run WASP suite; blocklist high-risk domains |
| Latency regressions from reranker | Poor UX | Tiered quality; asynchronous reranker fallback to BM25; observe tokens/Joule budget |
| Content licensing concerns | Distribution risk | Record source licensing metadata; provide configuration to skip paywalled domains; legal review for stored caches |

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
