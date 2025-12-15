# Infrastructure as Code Setup Guide

## Overview

Fluxibri implements **complete Infrastructure as Code** - after cloning the repository, **no manual configuration is required**. All services are automatically configured with optimal settings.

## Quick Start (3 Commands)

```bash
# 1. Clone repository
git clone <repository-url>
cd fluxibri_core

# 2. One-command setup
make quick-start

# 3. Open browser
open http://localhost:3000
```

That's it! Everything is configured automatically.

## What Gets Configured Automatically

### ✅ No Manual Steps Required

| Component              | Configuration                                   | Location                                                                                            |
| ---------------------- | ----------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| **SearxNG**            | Optimized engines, weights, parallel processing | `deploy/compose/searxng/settings.yml`                                                               |
| **Open WebUI**         | RAG, web search, context length, chunking       | `deploy/k3s/bases/openwebui/openwebui-config-seed.json` (Kustomize) + `docker-compose.yml` (legacy) |
| **Intelligent Search** | Query classification, parallel execution        | Go code + Docker env                                                                                |
| **System Prompts**     | Research-backed templates                       | `deploy/configs/system_prompts_rag.md`                                                              |
| **Environment**        | All optimal defaults                            | `.env.example` → `.env`                                                                             |

### 🎯 Zero Configuration Features

- **Context Window**: Automatically set to 16384 (not 2048)
- **Search Engines**: Pre-selected high-quality engines only
- **Chunk Size**: Optimized at 500 tokens (not too small/large)
- **Parallel Search**: 10 concurrent requests enabled
- **Hybrid Search**: BM25 + vector search activated
- **Deduplication**: Automatic URL normalization

## Architecture

```
┌────────────────────────────────────────────────────────────┐
│                   Infrastructure as Code                    │
├────────────────────────────────────────────────────────────┤
│                                                            │
│  .env.example         → Optimal defaults for all services │
│  docker-compose.yml   → Complete service configuration    │
│  Makefile             → One-command operations            │
│  searxng/settings.yml → Engine selection + weights        │
│  system_prompts_rag.md→ Research-backed prompts           │
│  init-open-webui.sh   → Automatic verification           │
│                                                            │
└────────────────────────────────────────────────────────────┘
```

## Makefile Commands

### Setup & Initialization

```bash
# Complete setup (checks prereqs, creates .env, initializes configs)
make setup

# Quick start (setup + start + init)
make quick-start
```

### Development

```bash
# Start core services (Redis, Orchestrator, SearxNG, Open WebUI, Ollama)
make dev

# Start all services
make dev-full

# Initialize Open WebUI with optimal settings
make init-webui

# View logs
make dev-logs

# Stop services
make dev-stop
```

### Production

```bash
# Start production stack
make prod

# View production logs
make prod-logs

# Stop production
make prod-stop

# Restart all
make prod-restart
```

### Monitoring & Automation

```bash
# Start monitoring (Prometheus + Grafana)
make monitoring

# Start automation (n8n)
make automation
```

### Testing

```bash
# Run all tests
make test

# Test SearxNG
make test-search

# Test Open WebUI
make test-webui

# Run benchmarks
make bench
```

### Maintenance

```bash
# Pull latest images
make update

# Clean containers and volumes
make clean

# Clean everything including .env
make clean-all

# Restart services
make restart

# Show status
make status

# Show resource usage
make stats
```

### Kubernetes

```bash
# Deploy to K8s
make k8s-deploy

# Delete from K8s
make k8s-delete

# Show K8s status
make k8s-status
```

## File Structure

### Core Configuration Files

```
fluxibri_core/
├── .env.example                    # All environment variables with defaults
├── Makefile                        # One-command operations
├── docker-compose.yml              # Service orchestration
├── deploy/
│   ├── configs/
│   │   ├── open-webui-config.json # Legacy Compose template (kept for reference)
│   │   └── system_prompts_rag.md  # Optimized system prompts
│   ├── compose/
│   │   ├── searxng/
│   │   │   └── settings.yml       # SearxNG engine configuration
│   │   └── scripts/
│   │       └── init-open-webui.sh # Auto-initialization script
│   └── k3s/
│       ├── bases/
│       │   └── openwebui/
│       │       ├── openwebui-config-seed.json # Declarative DB seed
│       │       └── open-webui-config-seed-job.yaml # Seeder Job + PVC wiring
│       └── searxng/                # Helm chart for K8s
└── pkg/webresearch/intelligent/   # Intelligent search code
```

### Generated Files (Auto-Created)

```
fluxibri_core/
├── .env                            # Created from .env.example
├── .env.local                      # Machine-specific overrides
├── logs/                           # Application logs
├── certs/                          # TLS certificates
└── ~/.ollama/                      # Ollama models (external)
```

## Environment Variables

### Complete Defaults in .env.example

All services have sensible defaults. **No manual editing required** for quick start.

#### Key Variables (Auto-Configured)

```bash
# SearxNG
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json

# Open WebUI RAG
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_RESULT_COUNT=10
RAG_WEB_SEARCH_CONCURRENT_REQUESTS=10
OLLAMA_NUM_CTX=16384              # CRITICAL: 16K context

# Chunking
CHUNK_SIZE=500
CHUNK_OVERLAP=100

# Search
ENABLE_RAG_HYBRID_SEARCH=true
RAG_TOP_K=5
```

### Customization (Optional)

To override defaults:

1. **Development**: Edit `.env.local`
   ```bash
   echo "OLLAMA_NUM_CTX=32768" >> .env.local
   ```

2. **Production**: Set environment variables
   ```bash
   export OLLAMA_NUM_CTX=32768
   docker compose up -d
   ```

## Docker Compose Configuration

### Service Dependency Graph

```
┌─────────────┐
│   Redis     │ (Required by: orchestrator, open-webui)
└──────┬──────┘
       │
       ▼
┌─────────────┐     ┌──────────────┐
│ Orchestrator│────▶│   SearxNG    │
└──────┬──────┘     └──────────────┘
       │
       ▼
┌─────────────┐     ┌──────────────┐
│ API Server  │────▶│    Ollama    │
└──────┬──────┘     └──────────────┘
       │
       ▼
┌─────────────┐
│ Open WebUI  │
└─────────────┘
```

### Automatic Configuration Injection

Docker Compose automatically injects optimal settings:

```yaml
open-webui:
  environment:
    # Automatically configured by docker-compose.yml
    ENABLE_RAG_WEB_SEARCH: "true"
    RAG_WEB_SEARCH_ENGINE: "searxng"
    SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>&format=json"
    OLLAMA_NUM_CTX: "16384"
    # ... 50+ more optimized settings
```

## Initialization Scripts

### init-open-webui.sh

Automatically runs after `make quick-start`:

1. **Waits** for Open WebUI to be ready
2. **Verifies** SearxNG connectivity
3. **Checks** Ollama is accessible
4. **Tests** JSON format support
5. **Prints** configuration summary

### Usage

```bash
# Manual run
bash deploy/compose/scripts/init-open-webui.sh

# Docker run
docker compose exec orchestrator \
  /app/deploy/compose/scripts/init-open-webui.sh
```

### Output Example

```
[INFO] Waiting for Open WebUI to be ready at http://localhost:3000...
[SUCCESS] Open WebUI is ready!

[INFO] Verifying SearxNG connectivity...
[SUCCESS] SearxNG is accessible and responding
[SUCCESS] SearxNG JSON format is working correctly

[INFO] Verifying Ollama connectivity...
[SUCCESS] Ollama is accessible and responding

=== Open WebUI Configuration Summary ===

Web UI URL:         http://localhost:3000
Ollama URL:         http://ollama:11434
SearxNG URL:        http://searxng:8080/search?q=<query>&format=json

RAG Configuration:
  Web Search:       true
  Search Engine:    searxng
  Result Count:     10
  Concurrent Req:   10
  Context Length:   16384

[SUCCESS] Initialization complete!
```

## Verification

### Automatic Health Checks

```bash
# Check all services
make status

# Output:
  Redis:      ✅
  SearxNG:    ✅
  Open WebUI: ✅
  Ollama:     ✅
```

### Manual Verification

```bash
# Test SearxNG
curl "http://localhost:8888/search?q=test&format=json" | jq '.results | length'

# Test Open WebUI
curl "http://localhost:3000/health"

# Test Ollama
curl "http://localhost:11434/api/tags"
```

## Customization Patterns

### Pattern 1: Override Single Variable

```bash
# In .env.local
CHUNK_SIZE=800
```

### Pattern 2: Override Multiple Variables

```bash
# Create custom env file
cat > .env.custom <<EOF
OLLAMA_NUM_CTX=32768
RAG_WEB_SEARCH_RESULT_COUNT=15
CHUNK_SIZE=800
EOF

# Use it
docker compose --env-file .env.custom up -d
```

### Pattern 3: Per-Environment Configuration

```bash
# Development
cp .env.example .env
echo "OLLAMA_NUM_CTX=8192" >> .env.local

# Production
export OLLAMA_NUM_CTX=32768
export RAG_WEB_SEARCH_RESULT_COUNT=15
docker compose up -d
```

## Kubernetes Deployment

### Helm Chart (Fully Configured)

```bash
# Deploy SearxNG with optimal settings
helm install searxng deploy/k3s/searxng/ \
  --set ingress.enabled=true

# All settings from docker-compose are in values.yaml
```

### ConfigMaps (Auto-Generated)

```yaml
# searxng-settings ConfigMap
apiVersion: v1
kind: ConfigMap
metadata:
  name: searxng-settings
data:
  settings.yml: |
    # Auto-loaded from deploy/compose/searxng/settings.yml
    use_default_settings:
      engines:
        keep_only:
          - google
          - stackoverflow
          # ... all optimal engines
```

## Troubleshooting

### Issue: Services won't start

**Solution**: Check prerequisites

```bash
make check-prerequisites
```

### Issue: SearxNG returns no results

**Solution**: Verify JSON format

```bash
# Should return results
curl "http://localhost:8888/search?q=test&format=json" | jq

# If not, restart SearxNG
docker compose restart searxng
```

### Issue: Poor search quality

**Solution**: Check configuration was applied

```bash
# View applied config
docker compose exec searxng cat /etc/searxng/settings.yml

# Should show optimized engines
```

### Issue: Open WebUI context too small

**Solution**: Verify OLLAMA_NUM_CTX

```bash
# Check environment
docker compose exec open-webui env | grep OLLAMA_NUM_CTX

# Should show: OLLAMA_NUM_CTX=16384
```

## Best Practices

### 1. Never Edit .env Directly

```bash
# ❌ Bad: Edit .env (gets overwritten)
nano .env

# ✅ Good: Use .env.local for overrides
echo "MY_VAR=value" >> .env.local
```

### 2. Use Make Commands

```bash
# ❌ Bad: Manual docker commands
docker compose up -d
docker compose logs -f

# ✅ Good: Use Make targets
make dev
make dev-logs
```

### 3. Version Control

```bash
# Tracked in git:
.env.example
docker-compose.yml
Makefile
deploy/configs/
deploy/compose/searxng/settings.yml

# Ignored (.gitignore):
.env
.env.local
.env.runtime
```

### 4. Test Before Deploying

```bash
# Run tests
make test

# Verify all services
make verify

# Check status
make status
```

## Advanced Configuration

### Custom Search Engines

Edit `deploy/compose/searxng/settings.yml`:

```yaml
use_default_settings:
  engines:
    keep_only:
      - your_custom_engine
      - another_engine
```

### Custom System Prompts

Edit `deploy/configs/system_prompts_rag.md` and rebuild.

### Custom Query Classification

Edit `pkg/webresearch/intelligent/query_classifier.go` and rebuild.

## Migration from Manual Setup

### Old Way (Manual)

```bash
# 1. Clone repo
git clone ...

# 2. Edit configs manually
nano deploy/compose/searxng/settings.yml
nano docker-compose.yml

# 3. Start services
docker compose up -d

# 4. Configure Open WebUI in browser
# - Navigate to Admin Panel
# - Set context length to 16384
# - Configure SearxNG URL
# - Enable web search
# - Set chunk size
# - ... 20+ more steps
```

### New Way (IaC)

```bash
# 1. Clone and start
git clone ...
make quick-start

# Done! Everything configured automatically
```

## Summary

### What You Get Out-of-the-Box

- ✅ **SearxNG**: 25+ high-quality engines selected
- ✅ **Context Length**: 16384 tokens (not 2048)
- ✅ **Intelligent Search**: Query classification + parallel execution
- ✅ **Optimal Chunking**: 500 tokens with 100 overlap
- ✅ **Hybrid Search**: BM25 + vector search enabled
- ✅ **System Prompts**: Research-backed templates
- ✅ **Monitoring**: Prometheus + Grafana ready
- ✅ **Automation**: n8n integration ready

### What Requires Manual Steps

- ❌ **Nothing** for quick start
- ⚙️ **Optional**: Custom engine selection
- ⚙️ **Optional**: Production secrets (API keys, passwords)
- ⚙️ **Optional**: GPU configuration

## References

- **Quick Start**: `docs/2_how-to/deploy/SearxNG_Quick_Start.md`
- **Full Guide**: `docs/2_how-to/Intelligent_Search_Integration_Guide.md`
- **System Prompts**: `deploy/configs/system_prompts_rag.md`
- **Environment Variables**: `.env.example`

---

**Last Updated**: 2025-11-04
**Infrastructure as Code**: ✅ Complete
**Manual Steps Required**: 0
