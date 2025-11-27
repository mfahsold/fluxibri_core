# # Problem: 429 Too Many Requests

You see logs like:

    WARN  searxng/client.go:70  webresearch searx attempt failed
      {"provider": "searxng", "endpoint": "https://searx.work/search", "attempt": 1,
       "error": "searxng: unexpected status 429"}

# # Root Cause

**By default, Fluxibri tries to discover public SearxNG instances** from
`searx.space`. These public instances are: - ❌ Often rate-limited (429
errors) - ❌ Unreliable availability - ❌ May have different API
endpoints - ❌ Slow due to sequential fallback attempts

# # Solutions

# ## Option 1: Disable Web Research (Recommended for Local Development)

``` bash
# .env
WEB_RESEARCH_ENABLED=0
SEARXNG_DISCOVER=0  # Disable auto-discovery
```

This disables all web research. The system will only use your local
document store.

# ## Option 2: Use Self-Hosted SearxNG

**Best for production:**

``` bash
# .env
WEB_RESEARCH_ENABLED=1
SEARXNG_ENDPOINT=https://your-searxng.example.com/search
SEARXNG_DISCOVER=0  # Disable auto-discovery
```

**Self-hosting options:** - Docker:
`docker run -d -p 8080:8080 searxng/searxng` - Or use managed instances
(check `searx.space` for health status)

# ## Option 3: Use Brave Search API (Recommended for Production)

``` bash
# .env
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave  # Only Brave, no SearxNG
BRAVE_API_KEY=your_api_key_here  # Get from https://api.search.brave.com/
```

**Advantages:** - ✅ Reliable rate limits - ✅ High quality results - ✅
Official API support - ✅ No self-hosting needed

# ## Option 4: Controlled SearxNG Fallback List

``` bash
# .env
WEB_RESEARCH_ENABLED=1
SEARXNG_ENDPOINT=https://searx.be/search
SEARXNG_FALLBACKS=https://searx.tiekoetter.com/search,https://your-backup.com/search
SEARXNG_DISCOVER=0  # Important: disable auto-discovery!
```

# # Configuration Reference

  -------------------------------------------------------------------------------------------
  Variable                           Default                     Description
  ---------------------------------- --------------------------- ----------------------------
  `WEB_RESEARCH_ENABLED`             `0`                         Master switch for web
                                                                 research

  `SEARXNG_DISCOVER`                 `1`                         Auto-discover instances from
                                                                 searx.space

  `SEARXNG_ENDPOINT`                 `https://searx.be/search`   Primary SearxNG instance

  `SEARXNG_FALLBACKS`                (empty)                     Comma-separated backup
                                                                 endpoints

  `WEB_RESEARCH_PROVIDER_PRIORITY`   `brave,searxng`             Provider order
  -------------------------------------------------------------------------------------------

# # Discovery Behavior

When `SEARXNG_DISCOVER=1` (default): 1. Fetches up to 6 random instances
from `searx.space/data/instances.json` 2. Tries each endpoint
sequentially with 4s timeout 3. First successful instance is used 4.
Falls back to hardcoded defaults if all fail

**Problem:** Public instances are often rate-limited, causing: - Long
startup times (6 endpoints × 4s = 24s minimum) - Many 429 errors in
logs - Unreliable web research results

# # Recommended Configuration

**For development:**

``` bash
WEB_RESEARCH_ENABLED=0
SEARXNG_DISCOVER=0
```

**For production (self-hosted):**

``` bash
WEB_RESEARCH_ENABLED=1
SEARXNG_ENDPOINT=https://your-searxng.internal/search
SEARXNG_DISCOVER=0
```

**For production (Brave API):**

``` bash
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave
BRAVE_API_KEY=BSA...your_key...xyz
SEARXNG_DISCOVER=0
```

# # Verification

After changing `.env`, restart the stack:

``` bash
./fluxibri down
./fluxibri up
```

Check logs for successful initialization:

``` bash
# Should see:
✅ Web Research Test: https://your-endpoint/search

# Should NOT see:
WARN  searxng: unexpected status 429
```

# # Related Documentation

-   [Web Research
    Architecture](../technical/concepts/Web_Research_Pipeline.md)
-   [SearxNG Setup Guide](../deployment/SearxNG_Setup.md)
-   [Environment Variables
    Reference](../reference/Environment_Variables.md)
