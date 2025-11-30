---
title: "Local Search Endpoint"
summary: Minimal HTTP endpoint used by Dev Up to print a short news summary without public rate limits.
updated: 2025-10-01
---

This service provides a tiny, SearxNG‑like `/search` endpoint to support the Dev Up startup demo (“Fluxibri News”). It avoids relying on public SearxNG instances, which are often rate‑limited.

Key properties:

- Route: `/search`
- Response: JSON with `query`, `results[]` (fields: `title`, `url`, `content`, `engine`)
- Source: DuckDuckGo Lite HTML parsed via `goquery` (fast and simple)
- Usage: Started automatically by Dev Up when `WEB_RESEARCH_LOCAL=1` (default)

Environment variables:

- `SEARCH_ENDPOINT_PORT` — port to bind (default `8077`)
- `WEB_RESEARCH_LOCAL` — set `0` to disable starting this service from Dev Up

Manual run:

```bash
go build -o fluxsearch ./cmd/search_endpoint
SEARCH_ENDPOINT_PORT=8077 ./fluxsearch
# In another terminal:
curl 'http://127.0.0.1:8077/search?q=Fluxibri%20AI%20news'
```

Notes:

- This endpoint is for development UX only. The full web research pipeline continues to use proper providers (SearxNG/Brave) for real queries via `pkg/webresearch`.
- Content extraction/reranking/archiving are not performed here; the startup demo prints a 2–3 item summary for quick feedback.

