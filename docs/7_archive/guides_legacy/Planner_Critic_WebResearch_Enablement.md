---
title: "Planner/Critic + Web Research Enablement"
updated: 2026-01-09
---

# Planner/Critic + Web Research Enablement

This guide walks you through enabling the Planner/Preprocessor by
default and wiring the critic-triggered, single-shot web research
augmentation into the Ask workflow. It includes provider setup
(Brave/SearxNG), safety guardrails, telemetry, and a step-by-step
end-to-end validation checklist.

The implementation is already present in the repository. You only need
to configure environment variables and run the stack.

# # 0) Prerequisites

-   Go 1.25+ installed
-   Redis Stack (or a Redis instance); `fluxibri up` can manage this in
    dev.
-   Optional: `llama-server` (for reranking) reachable at
    `LLAMA_SERVER_ENDPOINT` (defaults to `http://localhost:8081` if not
    set).
-   For Brave provider: a valid Brave Search API key.
-   For SearxNG provider: an accessible SearxNG endpoint (API key
    optional depending on your instance).

# # 1) Prepare environment

Create your local environment overrides if not already present:

``` bash
cp .env.example .env
# optional local overrides
touch .env.local
```

Load them in any shell you use to run commands:

``` bash
source .env
source .env.local
```

# # 2) Enable Planner/Preprocessor (default ON)

Planner/Preprocessor is enabled by default in the orchestrator. You can
keep it as is or explicitly set it:

``` bash
# default: enabled
echo 'PROMPT_PREPROCESSOR=1' >> .env.local
```

To temporarily opt-out (not recommended for this guide):

``` bash
echo 'PROMPT_PREPROCESSOR=0' >> .env.local
```

# # 3) Configure Web Research providers

Turn on the web research integration and pick at least one provider.

# ## Option A --- Brave

``` bash
echo 'WEB_RESEARCH_ENABLED=1' >> .env.local
echo 'WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng' >> .env.local
echo 'BRAVE_API_KEY=<your_brave_api_key>' >> .env.local
# Optional language/country hints
echo 'BRAVE_DEFAULT_LANGUAGE=en' >> .env.local
echo 'BRAVE_DEFAULT_COUNTRY=DE' >> .env.local
```

# ## Option B --- SearxNG

``` bash
echo 'WEB_RESEARCH_ENABLED=1' >> .env.local
echo 'WEB_RESEARCH_PROVIDER_PRIORITY=searxng,brave' >> .env.local
echo 'SEARXNG_ENDPOINT=https://searxng.example.org/search' >> .env.local
# echo 'SEARXNG_API_KEY=<if_required>' >> .env.local
```

# ## Common (recommended defaults)

``` bash
# cache, parallel fetches, result count
echo 'WEB_RESEARCH_CACHE_TTL=5m' >> .env.local
echo 'WEB_RESEARCH_MAX_PARALLEL_FETCHES=3' >> .env.local
echo 'WEB_RESEARCH_MAX_SNIPPETS=6' >> .env.local
echo 'WEB_RESEARCH_DEFAULT_TIER=balanced' >> .env.local
```

# # 4) (Optional) Archive & reranking

Archive results (for reuse) and enable cross-encoder reranking via
llama-server:

``` bash
# Use Redis and Warp archives
echo 'WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp' >> .env.local
# TTL for stored snippets (falls back to WEB_RESEARCH_CACHE_TTL if empty)
echo 'WEB_RESEARCH_ARCHIVE_TTL=24h' >> .env.local
# Optional explicit Warp path for archive metadata
# echo 'WEB_RESEARCH_WARP_PATH=/path/to/warp_archive' >> .env.local

# Reranking (pre-configured in .env.example)
echo 'RERANK_ENABLE=1' >> .env.local
echo 'RERANK_PROVIDER=llama-server' >> .env.local
# If llama-server runs elsewhere:
# echo 'LLAMA_SERVER_ENDPOINT=http://your-llama-server:8081' >> .env.local
```

# # 5) Safety guardrails (recommended)

Restrict or sanitize fetched content:

``` bash
# allow-only / deny domains (comma-separated)
# echo 'WEB_RESEARCH_DOMAIN_ALLOWLIST=example.com,docs.example.com' >> .env.local
# echo 'WEB_RESEARCH_DOMAIN_DENYLIST=bad.com,tracker.example' >> .env.local

# drop snippets with obvious PII or unsafe terms
echo 'WEB_RESEARCH_ENABLE_PII_FILTER=1' >> .env.local
echo 'WEB_RESEARCH_ENABLE_MODERATION=1' >> .env.local
```

Keep `WEB_RESEARCH_ALLOW_ROBOTS_BYPASS=0` in normal environments to
respect robots rules.

# # 6) Critic thresholds and verification

By default, the critic performs a single pre-generation augmentation
when evidence is thin. Tune thresholds:

``` bash
# If planner coverage < 0.75, run one web.research augmentation before generation
echo 'PLANNER_COVERAGE_STOP=0.75' >> .env.local

# Post-answer verification knobs (synchronous retry is OFF by default)
echo 'SELF_VERIFY_SYNC_RETRY=0' >> .env.local
echo 'SELF_VERIFY_TOPK=3' >> .env.local
echo 'SELF_VERIFY_MIN_RESULTS=1' >> .env.local
```

Notes: - Augmentation runs **once** per Ask flow if: - planner coverage
\< `PLANNER_COVERAGE_STOP`, OR - retrieved docs \<
`SELF_VERIFY_MIN_RESULTS`. - If providers are not healthy/available,
augmentation is skipped.

# # 7) Start the stack

Use two terminals.

Terminal A --- start services:

``` bash
source .env
source .env.local
./fluxibri up --non-interactive
```

Terminal B --- run queries:

``` bash
source .env
source .env.local
# A simple warm-up prompt
./fluxibri prompt "Hello, Fluxibri!" --translate=false
```

# # 8) Validate web research augmentation

Pick a prompt that likely needs fresh web context:

``` bash
./fluxibri ask "Summarize today's {your_topic} updates from credible sources." --docs
```

Expected behavior: - For low-coverage prompts, the orchestrator runs a
single web research augmentation before generation. - CLI HUD/Status
will show a `WEB_RESEARCH` event with provider and doc counts. - The
final answer includes additional snippets/sources from the web
(citations are appended inline and a "Sources:" line is added).

# # 9) Observe telemetry and events

CLI status:

``` bash
# Replace <job_id> with printed ID
./fluxibri status <job_id>
```

Look for: - `CONTEXT` --- doc counts, tokens - `WEB_RESEARCH` ---
provider, docs = single augmentation - `ESCALATED` --- when applicable

Prometheus: - Open `http://localhost:${PROM_PORT:-8000}/metrics` -
Observe counters such as: - `planner_critic_revisions` (increments on
augmentation or critic feedback) - `planner_*` family (steps, hints,
duration, coverage, confidence)

# # 10) Troubleshooting

-   No `WEB_RESEARCH` event appears:
    - Check providers:
        - Brave: verify `BRAVE_API_KEY` and quotas.
        - SearxNG: `SEARXNG_ENDPOINT` reachable; add `SEARXNG_API_KEY`
            if required.
    - Coverage threshold too low: try `PLANNER_COVERAGE_STOP=0.9`
        temporarily.
    - Verified hits not thin enough: test with a rarer, time-sensitive
        query.
-   Reranker not active:
    - Ensure `RERANK_ENABLE=1`.
    - Confirm `LLAMA_SERVER_ENDPOINT` (or `LLAMA_RERANK_ENDPOINT`)
        points to a running llama-server with `/v1/rerank`.
-   Safety filters blocking everything:
    - Temporarily clear allow/deny lists and disable PII/moderation:
        - `WEB_RESEARCH_DOMAIN_ALLOWLIST=`
        - `WEB_RESEARCH_DOMAIN_DENYLIST=`
        - `WEB_RESEARCH_ENABLE_PII_FILTER=0`
        - `WEB_RESEARCH_ENABLE_MODERATION=0`
-   Performance/latency:
    - Increase cache TTL, lower `WEB_RESEARCH_MAX_PARALLEL_FETCHES` if
        providers rate-limit.
    - Reduce `WEB_RESEARCH_MAX_SNIPPETS` from 6 to 4.

# # 11) Rollbacks & opt-outs

-   Disable planner path:

    ``` bash
    echo 'PROMPT_PREPROCESSOR=0' >> .env.local
    ```

-   Disable web research:

    ``` bash
    echo 'WEB_RESEARCH_ENABLED=0' >> .env.local
    ```

-   Keep post-answer verification unchanged; `SELF_VERIFY_SYNC_RETRY`
    controls the single blocking retry (default `0` = off).

# # 12) What changed under the hood (for operators)

-   Planner/Preprocessor defaults to ON. Critic uses planner coverage
    and evidence count to decide a **single** pre-generation
    augmentation.
-   The orchestration publishes `WEB_RESEARCH` events and increments
    `planner_critic_revisions` when augmentation occurs.
-   Web research providers, guardrails, and archives are constructed
    from `WEB_RESEARCH_*` config (see `.env.example` and `pkg/config`).
-   Reranking path supports a llama-server `/v1/rerank` endpoint and
    falls back to overlap on error.

# # Appendix --- Minimal .env.local example

``` dotenv
# Planner/Critic defaults
PROMPT_PREPROCESSOR=1
PLANNER_COVERAGE_STOP=0.75
SELF_VERIFY_SYNC_RETRY=0
SELF_VERIFY_TOPK=3
SELF_VERIFY_MIN_RESULTS=1

# Web research
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng
BRAVE_API_KEY=your_key_here
WEB_RESEARCH_CACHE_TTL=5m
WEB_RESEARCH_MAX_PARALLEL_FETCHES=3
WEB_RESEARCH_MAX_SNIPPETS=6
WEB_RESEARCH_DEFAULT_TIER=balanced
WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp
WEB_RESEARCH_ARCHIVE_TTL=24h

# Reranker (llama-server)
RERANK_ENABLE=1
RERANK_PROVIDER=llama-server
LLAMA_SERVER_ENDPOINT=http://localhost:8081
```

Takeaway: With these steps, the Planner/Critic loop is the default path,
and thin-evidence prompts automatically trigger one web research
augmentation before generation, with built-in safety and observability.
