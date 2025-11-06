# Fluxibri Quick Reference

**Production URL**: http://192.168.1.13:30080

## One-Command Operations

```bash
# Complete setup from scratch
make quick-start

# Start development
make dev

# Start production
docker compose --env-file deploy/compose/.env.production up -d

# Run all tests
./tests/api_integration_test.sh

# Check status
make status
```

## Service URLs (Production)

| Service | URL | Purpose |
|---------|-----|---------|
| **Open WebUI** | http://192.168.1.13:30080 | Chat interface |
| **SearxNG** | http://192.168.1.13:30088 | Search engine |
| **API Server** | http://192.168.1.13:8100 | OpenAI API |
| **Ollama** | http://192.168.1.13:11434 | LLM backend |
| **Prometheus** | http://192.168.1.13:9090 | Monitoring |
| **Grafana** | http://192.168.1.13:3001 | Dashboards |

## Key Features

### ✅ Infrastructure as Code
- Zero manual configuration
- All defaults optimized
- Production-ready out-of-the-box

### ✅ Intelligent Search
- 8 query types automatically classified
- 25+ curated search engines
- Parallel execution (10+ concurrent)
- Smart deduplication

### ✅ RAG Optimization
- Context: 16384 tokens (8× default)
- Hybrid search: BM25 + vector
- Iterative & adaptive retrieval

## Quick Tests

```bash
# Test SearxNG
curl "http://192.168.1.13:30088/search?q=test&format=json" | jq

# Test Open WebUI
curl "http://192.168.1.13:30080/health"

# Test API
curl "http://192.168.1.13:8100/v1/models" | jq

# Test Ollama
curl "http://192.168.1.13:11434/api/tags" | jq
```

## File Locations

```
Key Configuration Files:
├── .env.production            → Production settings
├── docker-compose.yml         → Service orchestration
├── deploy/compose/searxng/settings.yml → Search engines
├── deploy/configs/system_prompts_rag.md → Optimized prompts
└── Makefile                   → All commands

Key Documentation:
├── README.md                  → Start here
├── INFRASTRUCTURE_AS_CODE.md  → IaC guide
├── docs/README.md             → Documentation hub
└── docs/how-to/               → All guides
```

## Configuration Hierarchy

1. **Production**: `.env.production` (for deployment)
2. **Local**: `.env.local` (machine-specific, gitignored)
3. **Defaults**: `.env.example` (template)

## Common Issues

```bash
# Issue: Services won't start
make status                    # Check what's running
docker compose logs searxng    # View logs
docker compose restart         # Restart all

# Issue: Poor search quality
# Check: OLLAMA_NUM_CTX should be ≥16384
docker compose exec open-webui env | grep OLLAMA_NUM_CTX

# Issue: No search results
curl "http://192.168.1.13:30088/search?q=test&format=json"
# Should return JSON with results

# Issue: Slow performance
# Check: Concurrent requests should be 10+
docker compose exec open-webui env | grep CONCURRENT
```

## Performance Benchmarks

| Query Type | Time | Results | Quality |
|-----------|------|---------|---------|
| General | 1-2s | 5-8 | Good |
| Technical | 2-3s | 10-12 | Excellent |
| Academic | 4-6s | 12-15 | Excellent |

## Documentation

- **Quick Start**: `README.md`
- **Full Guide**: `docs/how-to/Intelligent_Search_Integration_Guide.md`
- **Production**: `docs/how-to/deploy/K3s_Production_Deployment_Guide.md`
- **IaC Setup**: `INFRASTRUCTURE_AS_CODE.md`
- **All Docs**: `docs/README.md`

## Support

- **Tests**: `./tests/api_integration_test.sh`
- **Troubleshooting**: `docs/technical/guides/Troubleshooting_Production.md`
- **Issues**: GitHub Issues
- **Discussions**: GitHub Discussions

---

**Version**: v0.0.1
**Updated**: 2025-11-04
**Status**: Production Ready
