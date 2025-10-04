---
title: "Web Research Configuration"
summary: How to configure and troubleshoot web research in Fluxibri
updated: 2025-10-04
---

# Web Research Configuration

## Overview

Fluxibri can augment local knowledge with real-time web searches when local context is insufficient. This happens automatically when the **Planner/Critic** detects low coverage.

## Problem: Public SearxNG Instances

**Symptom**: Logs show repeated `429 Too Many Requests` errors:
```
WARN searxng/client.go:70 webresearch searx attempt failed
"error": "searxng: unexpected status 429"
```

**Root Cause**: Public SearxNG instances (like searx.work, baresearch.org) are heavily rate-limited and often return 410/429 errors.

## Configuration Options

### Option 1: Disable Web Research (Recommended for Local-Only)

```bash
# In .env.local:
WEB_RESEARCH_ENABLED=0
```

- **Pros**: Fast, no rate limits, privacy-friendly
- **Cons**: Can't answer questions requiring current/external information

### Option 2: Self-Hosted SearxNG

```bash
# In .env.local:
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=searxng
SEARXNG_ENDPOINT=https://your-searxng-instance.com/search
SEARXNG_DISCOVER=0  # Disable auto-discovery of public instances
```

**Setup Guide**: https://docs.searxng.org/admin/installation.html

- **Pros**: Full control, no rate limits, privacy
- **Cons**: Requires hosting your own instance

### Option 3: Brave Search API

```bash
# In .env.local:
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave
BRAVE_API_KEY=your_api_key_here
```

**Get API Key**: https://brave.com/search/api/

- **Pros**: Reliable, fast, no hosting needed
- **Cons**: Requires API key, potential costs for high usage

### Option 4: Mixed Strategy (Fallback)

```bash
# Try local SearxNG first, fall back to Brave:
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=searxng,brave
SEARXNG_ENDPOINT=https://your-instance/search
BRAVE_API_KEY=your_api_key_here
```

## Start / Run

- `./fluxibri tools web-research --dry-run --query "status update"` — preview the assembled configuration without contacting any provider; use this after editing `.env` to confirm priorities and tokens.
- `./fluxibri tools web-research --query "fluxibri roadmap" --tier fresh` — run a live query (requires `WEB_RESEARCH_ENABLED=1`); exits with an error if tokens or endpoints are misconfigured.
- `./fluxibri tools web-research --dry-run --json --query "diagnostics"` — emit the dry-run payload as JSON, ideal for embedding into debugging tickets or sharing reproducible configs.

## Discovery Settings

```bash
SEARXNG_DISCOVER=0  # Disable auto-discovery (recommended)
```

When enabled, Fluxibri queries `searx.space` API for active public instances. **This almost always results in rate-limited endpoints.**

## Troubleshooting

### Check Current Configuration

```bash
cd /home/matthias/fluxibri_core
grep -E "WEB_RESEARCH|SEARXNG" .env .env.local
```

### Test Web Research

```bash
./fluxibri tools web-research --dry-run --query "test query"
```

### Stack Logs

```bash
# Check if web research is enabled:
grep "web research pipeline" logs/*.log

# Check for rate limit errors:
grep "429\|410" logs/*.log
```

### Restart After Config Changes

```bash
./fluxibri down
./fluxibri up
```

## When Web Research Triggers

Web research activates automatically when:
1. **Planner/Critic** detects coverage < `PLANNER_COVERAGE_STOP` (default: 0.75)
2. Local context is insufficient for the query
3. `WEB_RESEARCH_ENABLED=1`

You'll see this in logs:
```
INFO orchestrator/server.go:2263 Critic detected low coverage; web.research augmentation applied
```

## Performance Impact

- **With Rate Limits**: 5-10 second delays per query (trying multiple endpoints)
- **With Stable Endpoint**: ~2-3 seconds for web augmentation
- **Disabled**: No additional latency

## Privacy Considerations

- **Public SearxNG**: Query passes through third-party server
- **Self-Hosted SearxNG**: Full control over query logs
- **Brave API**: Queries sent to Brave (review their privacy policy)
- **Disabled**: All queries stay local ✅

## Current Status (2025-10-02)

- **Problem Identified**: `.env.local` had `WEB_RESEARCH_ENABLED=1` with rate-limited public endpoints
- **Fix Applied**: Disabled web research, commented out public fallbacks
- **Recommendation**: Set up self-hosted SearxNG or use Brave API if web research is needed

## References

- Web Research Service: `pkg/webresearch/service/service.go`
- SearxNG Client: `pkg/webresearch/searxng/client.go`
- Orchestrator Integration: `pkg/orchestrator/server.go:2070`
- Config Options: `pkg/config/config.go:340`
