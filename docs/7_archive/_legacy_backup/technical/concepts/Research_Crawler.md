Like a hummingbird darting between blossoms, the Research Crawler seeks
the sweetest bits of knowledge on the web.

# # Overview

The crawler runs in several stages so it stays lightweight and
respectful:

1.  **Seeded discovery** -- Start with a list of vetted technical sites.
    Respect `robots.txt` and keep request rates low. The [Robots
    Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309) defines
    how sites may guide crawlers «6d30af†L13-L20».
2.  **Topic expansion** -- Gradually add related domains through a
    whitelist. This stage can fetch API documentation or specialist
    blogs.
3.  **Free exploration** -- When explicitly allowed, the crawler may
    follow links more broadly for deeper research. Long-running jobs can
    offload to a Raspberry Pi 5 to save energy. Public archives like
    [Common Crawl](https://commoncrawl.org/) show how nonprofit efforts
    crawl the web at scale and release monthly datasets
    «c85f71†L16-L26».

An ethics workshop will define default limits and review automation
policies before full rollout.

# # Components

-   **URL queue** -- A prioritised frontier stored in Redis Streams.
    This keeps crawl state restartable.
-   **APIFetcher integration** -- All HTTP requests go through the
    existing gRPC service. Rate limits and headers remain centralised.
-   **Parser** -- Convert HTML to plain text via `lynx -dump` or
    `goquery` and normalise encoding.
-   **Framework** -- Established tools like
    [Scrapy](https://scrapy.org/) simplify structured extraction and are
    maintained by Zyte and many contributors «af7ea5†L42-L44».
-   **Summariser** -- Use small LLMs such as **Phi‑3 Mini** for quick
    classification. Larger models like **Mistral 7B** handle
    summarisation and cross-checking when resources allow.
-   **Document store** -- Place cleaned text under `CTX_DOC_DIR` so the
    retriever indexes it. Optional Memvid storage can keep video
    transcripts or binary extras.
-   **Scheduler** -- Run as a background job via the orchestrator.
    Energy Manager hooks can defer heavy stages until renewable power is
    available. Cutting-edge projects such as
    [Crawl4AI](https://www.marktechpost.com/2024/09/28/crawl4ai/)
    highlight efficient, scalable crawling pipelines for LLM datasets
    «63f7ec†L114-L139».

# # Takeaway

This crawler lets Fluxibri build its own knowledge base from public
sources while staying polite and energy-aware.

# ## References

-   [RFC 9309: Robots Exclusion
    Protocol](https://www.rfc-editor.org/rfc/rfc9309) «6d30af†L13-L20»
-   [Scrapy README](https://github.com/scrapy/scrapy) «af7ea5†L42-L44»
-   [Wikipedia: Common
    Crawl](https://en.wikipedia.org/wiki/Common_Crawl) «c85f71†L16-L26»
-   [MarkTechPost:
    Crawl4AI](https://www.marktechpost.com/2024/09/28/crawl4ai/)
    «63f7ec†L114-L139»
