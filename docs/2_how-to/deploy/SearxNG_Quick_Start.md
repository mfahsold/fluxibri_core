---
title: "SearxNG Quick Start Guide"
updated: 2026-01-09
---

# SearxNG Quick Start Guide

## Overview

This guide gets you up and running with SearxNG + Open WebUI intelligent search in under 10 minutes.

## Prerequisites

- Docker and Docker Compose installed
- 4GB+ RAM available
- Ports 8888 (SearxNG) and 3000 (Open WebUI) available

## Quick Start

### 1. Start Services

```bash
cd /home/codeai/fluxibri_core/deploy/compose

# Start SearxNG
docker compose up -d searxng

# Verify SearxNG is running
curl "http://localhost:8888/search?q=test&format=json"
```

You should see JSON output with search results.

### 2. Start Open WebUI

```bash
# Start Open WebUI with optimized configuration
docker compose up -d open-webui

# Check logs
docker compose logs -f open-webui
```

Wait for the message: "Application startup complete"

### 3. Configure Open WebUI

1. **Open Browser**: Navigate to http://localhost:3000

2. **Create Admin Account**:
   - Email: your@email.com
   - Password: (choose a secure password)

3. **Enable Web Search**:
   - Click your profile → Admin Panel
   - Navigate to Settings → Documents
   - Scroll to "Web Search"
   - Verify these settings:
     - ✅ Enable Web Search
     - Engine: `searxng`
     - SearxNG URL: `http://searxng:8080`
     - Result Count: `10`

4. **Configure Context Length** (CRITICAL):
   - Admin Panel → Models
   - Find your default model (e.g., `llmd-big`)
   - Click gear icon → Advanced Parameters
   - Set "Context Length" to `16384` or higher
   - Click Save

### 4. Test Web Search

Create a new chat and enable web search:

1. **Click the chat input box**
2. **Click the "+" button** → Enable "Web Search"
3. **Try a query**:
   ```
   What are the latest features in Kubernetes 1.30?
   ```

You should see:
- 🔍 "Searching the web..." indicator
- Search results being retrieved
- Answer with inline citations [Source: ...]

### 5. Verify Intelligent Search

Test different query types to see intelligent routing:

**Technical Query**:
```
How to fix "connection refused" error in Docker?
```
Should prioritize Stack Overflow and GitHub results.

**Academic Query**:
```
Latest research on transformer attention mechanisms
```
Should use Google Scholar and arXiv.

**News Query**:
```
Latest Kubernetes release announcement
```
Should use news engines with recent results.

**Code Query**:
```
Golang context cancellation example
```
Should prioritize GitHub and code repositories.

## Verification

### Check SearxNG Engines

```bash
# Test different categories
curl "http://localhost:8888/search?q=kubernetes&format=json&categories=it"
curl "http://localhost:8888/search?q=machine+learning&format=json&categories=science"
```

### Check Logs

```bash
# SearxNG logs
docker compose logs searxng | tail -20

# Open WebUI logs
docker compose logs open-webui | tail -20

# Orchestrator logs (if using Fluxibri orchestrator)
docker compose logs orchestrator | grep "INTELLIGENT_SEARCH"
```

### Check Metrics (Optional)

If monitoring is enabled:

```bash
# Start Prometheus and Grafana
docker compose --profile monitoring up -d

# Access Grafana
open http://localhost:3001
# Default: admin/admin

# Import dashboard: deploy/dashboards/intelligent_search.json
```

## Troubleshooting

### Web Search Not Working

**Symptom**: No search results appear

**Check 1**: SearxNG is accessible
```bash
curl http://localhost:8888/search?q=test&format=json
```

If this fails:
```bash
docker compose logs searxng
docker compose restart searxng
```

**Check 2**: JSON format enabled
```bash
# Should see "json" in formats list
docker compose exec searxng cat /etc/searxng/settings.yml | grep -A 3 "formats:"
```

If missing:
```bash
docker compose down searxng
docker compose up -d searxng
```

**Check 3**: Open WebUI configuration
```bash
docker compose exec open-webui env | grep SEARX
```

Should show:
```
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json
```

### Poor Result Quality

**Solution 1**: Increase result count
```bash
# Edit docker-compose.yml
# Change: RAG_WEB_SEARCH_RESULT_COUNT: "10"
# To: RAG_WEB_SEARCH_RESULT_COUNT: "15"

docker compose up -d open-webui
```

**Solution 2**: Enable hybrid search
```bash
# Edit docker-compose.yml
# Add: ENABLE_RAG_HYBRID_SEARCH: "true"

docker compose up -d open-webui
```

**Solution 3**: Increase context length
- Admin Panel → Models → Advanced Parameters
- Set Context Length to 32768 (if you have enough RAM)

### Slow Search

**Solution 1**: Enable parallel requests
```bash
# Edit docker-compose.yml
# Ensure: RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
```

**Solution 2**: Reduce enabled engines
```bash
# Edit deploy/compose/searxng/settings.yml
# Remove slow engines from keep_only list
```

**Solution 3**: Adjust timeouts
```bash
# Edit deploy/compose/searxng/settings.yml
outgoing:
  request_timeout: 2.0  # Faster timeout
  max_request_timeout: 10.0
```

## Configuration

### Environment Variables (.env)

Create/edit `.env` file in deploy/compose/:

```bash
# SearxNG
SEARXNG_IMAGE=searxng/searxng:latest
SEARXNG_HOST_PORT=8888
SEARXNG_BASE_URL=http://localhost:8888

# Open WebUI
OPEN_WEBUI_IMAGE=ghcr.io/open-webui/open-webui:main
OPEN_WEBUI_PORT=3000

# RAG Configuration
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
RAG_WEB_SEARCH_RESULT_COUNT=10
RAG_WEB_SEARCH_CONCURRENT_REQUESTS=10
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json

# Ollama Context
OLLAMA_NUM_CTX=16384

# RAG Settings
CHUNK_SIZE=500
CHUNK_OVERLAP=100
ENABLE_RAG_HYBRID_SEARCH=true
RAG_TOP_K=5
```

### SearxNG Engine Selection

Edit `deploy/compose/searxng/settings.yml`:

```yaml
use_default_settings:
  engines:
    keep_only:
      # For developers
      - google
      - stackoverflow
      - github
      - npm
      - pypi

      # For researchers
      - google scholar
      - arxiv
      - pubmed

      # General
      - wikipedia
      - duckduckgo
```

## Performance Tips

### For Limited RAM (4-8GB)

```yaml
# docker-compose.yml
services:
  open-webui:
    environment:
      OLLAMA_NUM_CTX: "8192"  # Reduce context
      RAG_WEB_SEARCH_RESULT_COUNT: "5"  # Fewer results
      CHUNK_SIZE: "400"  # Smaller chunks
```

### For Better Quality (16GB+)

```yaml
services:
  open-webui:
    environment:
      OLLAMA_NUM_CTX: "32768"  # Large context
      RAG_WEB_SEARCH_RESULT_COUNT: "15"  # More results
      CHUNK_SIZE: "800"  # Larger chunks
      ENABLE_RAG_HYBRID_SEARCH: "true"  # Better retrieval
```

### For Speed

```yaml
services:
  open-webui:
    environment:
      RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "15"  # More parallel
      CHUNK_SIZE: "300"  # Smaller chunks = faster
```

## Next Steps

1. **Read Full Documentation**: `docs/2_how-to/Intelligent_Search_Integration_Guide.md`

2. **Optimize System Prompts**: See `deploy/configs/system_prompts_rag.md`

3. **Setup Monitoring**: Enable Prometheus and Grafana
   ```bash
   docker compose --profile monitoring up -d
   ```

4. **Production Deployment**: See Kubernetes guides in `docs/2_how-to/deploy/`

5. **Customize Classification**: Edit `pkg/webresearch/intelligent/query_classifier.go`

## Support

- **Documentation**: `docs/2_how-to/`
- **Issues**: GitHub Issues
- **Logs**: `docker compose logs -f`

## Quick Reference

### Useful Commands

```bash
# Restart SearxNG
docker compose restart searxng

# View SearxNG settings
docker compose exec searxng cat /etc/searxng/settings.yml

# Test search
curl "http://localhost:8888/search?q=test&format=json" | jq '.results | length'

# Check Open WebUI env
docker compose exec open-webui env | grep -E "(SEARX|RAG|OLLAMA)"

# Follow logs
docker compose logs -f searxng open-webui

# Check resource usage
docker stats

# Update images
docker compose pull
docker compose up -d
```

### Port Reference

| Service    | Port  | URL                    |
| ---------- | ----- | ---------------------- |
| SearxNG    | 8888  | http://localhost:8888  |
| Open WebUI | 3000  | http://localhost:3000  |
| Ollama     | 11434 | http://localhost:11434 |
| Prometheus | 9090  | http://localhost:9090  |
| Grafana    | 3001  | http://localhost:3001  |

---

Last Updated: 2025-11-04
