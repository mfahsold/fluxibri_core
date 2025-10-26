# Fluxibri + Open WebUI Quick Start Guide

**Date:** 2025-10-26
**Stack:** Fluxibri (orchestrator) + LocalAI/Ollama (LLM backends) + Open WebUI (frontend)

## Overview

This guide shows how to spin up the complete Fluxibri stack with Open WebUI as a ChatGPT-like frontend interface.

### Architecture

```
┌─────────────────┐
│   Open WebUI    │  ← User interface (http://localhost:3000)
│ (Port 3000)     │
└────────┬────────┘
         │ OpenAI API calls
         ↓
┌─────────────────┐
│  Fluxibri API   │  ← OpenAI-compatible endpoint
│  (Port 8100)    │  ← /v1/chat/completions
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│  Orchestrator   │  ← Intelligent routing + energy-aware selection
│  (Port 9000)    │  ← RAG, cascade, web research
└────────┬────────┘
         │
         ├──────────┬──────────┐
         ↓          ↓          ↓
┌──────────┐  ┌──────────┐  ┌──────────┐
│ LocalAI  │  │  Ollama  │  │ SearxNG  │  ← LLM backends + search
│ (8080)   │  │ (11434)  │  │ (8080)   │
└──────────┘  └──────────┘  └──────────┘
         ↓          ↓          ↓
    ┌─────────────────────┐
    │  Redis (Job Queue)  │
    │     (Port 6379)     │
    └─────────────────────┘
```

### Key Features

✅ **OpenAI-Compatible API** - Plug any OpenAI client into Fluxibri
✅ **Energy-Aware Orchestration** - Intelligent backend selection based on energy signals
✅ **RFC 7807 Error Handling** - Production-ready error responses
✅ **RAG + Web Research** - Retrieval-augmented generation with SearxNG integration
✅ **Multiple LLM Backends** - LocalAI (GPU-capable) and Ollama (CPU-optimized)
✅ **Cascade Fallback** - Automatic tier selection (micro → small → big)

---

## Prerequisites

### System Requirements

- **Docker** 20.10+ with Docker Compose V2
- **RAM**: 8GB minimum (16GB recommended)
- **CPU**: 2+ cores (4+ cores recommended)
- **Disk**: 10GB free space for models

### Optional: GPU Support

For GPU acceleration with LocalAI:
- NVIDIA GPU with 8GB+ VRAM
- NVIDIA Container Toolkit installed
- Uncomment GPU sections in `docker-compose.yml`

---

## Quick Start (Single Node)

### Step 1: Clone & Configure

```bash
cd /home/codeai/fluxibri_core

# Copy environment template
cp .env.example .env.local

# Edit configuration (optional)
nano .env.local
```

**Key Environment Variables:**

```bash
# Backend selection (choose one)
FLUXIBRI_BACKEND=localai    # Default: LocalAI (GPU-capable)
# FLUXIBRI_BACKEND=ollama   # Alternative: Ollama (CPU-optimized)

# Open WebUI configuration
OPEN_WEBUI_PORT=3000
WEBUI_NAME="Fluxibri AI"
WEBUI_SECRET_KEY=your-secret-key-here  # CHANGE THIS!

# Energy telemetry (optional)
ENERGY_TELEMETRY_ENABLED=true
ENERGY_TELEMETRY_INTERVAL=5s
```

### Step 2: Pull Models

**Option A: LocalAI (recommended for GPU)**

```bash
# Download a small model (e.g., Qwen 0.6B)
mkdir -p ~/fluxibri-models
cd ~/fluxibri-models

# LocalAI uses GGUF format models
wget https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/main/qwen3-0.6b-q4_0.gguf
```

**Option B: Ollama (recommended for CPU)**

```bash
# Ollama will auto-pull models on first use
# Or pre-pull manually:
docker run --rm ollama/ollama pull qwen2.5:0.5b
```

### Step 3: Start the Stack

```bash
# From repository root
cd /home/codeai/fluxibri_core

# Start all services
docker compose up -d

# Watch logs
docker compose logs -f
```

**Services Started:**
- ✅ Redis (job queue) - `redis:6379`
- ✅ SearxNG (search) - `searxng:8080`
- ✅ Retriever (RAG) - `retriever:9001`
- ✅ Embed Server (embeddings) - `embed_server:8125`
- ✅ Orchestrator (routing) - `orchestrator:9000`
- ✅ API Server (OpenAI API) - `api_server:8100`
- ✅ LocalAI (LLM) - `localai:8080`
- ✅ Ollama (LLM) - `ollama:11434`
- ✅ Open WebUI (frontend) - `open-webui:3000`

### Step 4: Access Open WebUI

1. **Open browser:** http://localhost:3000
2. **Create account:** First user becomes admin
3. **Configure connection:**
   - Open WebUI automatically connects to `http://api_server:8100/v1`
   - No manual configuration needed!

### Step 5: Test Chat

1. **Start a new chat** in Open WebUI
2. **Send a message:** "Explain quantum computing"
3. **Watch the flow:**
   - Open WebUI → Fluxibri API Server
   - API Server → Orchestrator (energy-aware selection)
   - Orchestrator → LocalAI or Ollama (backend)
   - Response streams back through the stack

---

## Advanced Configuration

### Energy-Aware Backend Selection

Send energy signals via HTTP headers:

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Battery: 15.0" \
  -H "X-Energy-Mode: eco" \
  -d '{
    "messages": [{"role": "user", "content": "Hello"}],
    "model": "gpt-3.5-turbo"
  }'
```

**Energy Headers:**
- `X-Energy-Solar`: Solar generation in watts (upscale if ≥800W)
- `X-Energy-Battery`: Battery percent (downscale if ≤20%)
- `X-Energy-Price`: Electricity price EUR/kWh (downscale if ≥0.45)
- `X-Energy-Mode`: `eco` | `balanced` | `performance`
- `X-Energy-Budget`: Energy budget in mWs

**Backend Selection Rules:**

| Condition | Backend | Reasoning |
|-----------|---------|-----------|
| High solar (≥800W) | GPU (LocalAI) | Use renewable energy |
| High battery (≥80%) | GPU (LocalAI) | Abundant power |
| Performance mode | GPU (LocalAI) | User requests speed |
| Low battery (≤20%) | CPU (Ollama) | Conserve power |
| High price (≥0.45 EUR/kWh) | CPU (Ollama) | Reduce costs |
| Eco mode | CPU (Ollama) | Energy efficiency |

### RAG (Retrieval-Augmented Generation)

Fluxibri automatically uses RAG when needed:

```bash
# Ask a question about your documents
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "What is Fluxibri?"}],
    "model": "gpt-3.5-turbo"
  }'
```

**RAG Process:**
1. Orchestrator detects factual query
2. Retriever searches Warp-Core vector store
3. Relevant docs retrieved & ranked
4. LLM generates answer with citations
5. Response includes `sources` field

### Web Research

Enable interactive web research:

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Latest AI news"}],
    "interactive_web_research": true,
    "model": "gpt-3.5-turbo"
  }'
```

**Flow:**
1. Stage 1: Preview answer from local docs
2. User confirmation prompt (10s timeout)
3. Stage 2: Web search via SearxNG (if approved)
4. Enhanced answer with web sources

---

## Monitoring & Debugging

### Health Checks

```bash
# Check all services
docker compose ps

# Check API server health
curl http://localhost:8100/health

# Check orchestrator metrics
curl http://localhost:9000/metrics

# Check energy telemetry
curl http://localhost:8100/api/v1/energy/status
```

### View Logs

```bash
# All services
docker compose logs -f

# Specific service
docker compose logs -f api_server
docker compose logs -f orchestrator
docker compose logs -f localai
docker compose logs -f ollama
docker compose logs -f open-webui
```

### Energy Telemetry Stream

```bash
# Real-time energy signals (SSE)
curl -N http://localhost:8100/api/v1/energy/stream
```

**Example Output:**
```
data: {"solar_generation_w":650.5,"battery_percent":45.2,"electricity_price_eur_kwh":0.32,"current_mode":"balanced","timestamp":"2025-10-26T22:30:00Z"}
data: {"solar_generation_w":820.0,"battery_percent":45.1,"electricity_price_eur_kwh":0.32,"current_mode":"balanced","timestamp":"2025-10-26T22:30:05Z"}
```

### Debug Mode

Enable verbose logging:

```bash
# Edit .env.local
LOG_LEVEL=debug
LOCALAI_DEBUG=true
OLLAMA_DEBUG=true

# Restart services
docker compose restart
```

---

## Troubleshooting

### Issue: Open WebUI can't connect to Fluxibri

**Solution:**

```bash
# Check API server is running
docker compose ps api_server

# Check network connectivity
docker compose exec open-webui curl http://api_server:8100/health

# Check logs
docker compose logs api_server
```

### Issue: Models not loading

**LocalAI:**
```bash
# Check models directory
ls ~/fluxibri-models

# Check LocalAI logs
docker compose logs localai | grep -i "model"

# Verify model path in .env.local
LOCALAI_MODEL=qwen3-0.6b
```

**Ollama:**
```bash
# Pull model manually
docker compose exec ollama ollama pull qwen2.5:0.5b

# List available models
docker compose exec ollama ollama list
```

### Issue: Out of Memory (OOM)

**Symptoms:**
- Containers crashing
- "Killed" in logs
- Slow performance

**Solution:**

```bash
# Reduce memory limits in docker-compose.yml
LOCALAI_MEMORY_LIMIT=4G    # Was 6G
OLLAMA_MEMORY_LIMIT=2G     # Was 4G

# Use smaller models
LOCALAI_MODEL=qwen3-0.6b   # 600M parameters
OLLAMA_MODEL=qwen2.5:0.5b  # 500M parameters

# Restart stack
docker compose down && docker compose up -d
```

### Issue: Slow responses

**CPU-only systems:**

```bash
# Switch to Ollama (faster on CPU)
FLUXIBRI_BACKEND=ollama

# Reduce threads
LOCALAI_THREADS=2
OLLAMA_NUM_THREAD=2

# Use smaller models
OLLAMA_MODEL=qwen2.5:0.5b  # Fastest
```

**GPU systems:**

```bash
# Enable GPU in LocalAI
LOCALAI_GPU_LAYERS=32  # Offload to GPU

# Uncomment GPU section in docker-compose.yml
# deploy:
#   resources:
#     reservations:
#       devices:
#         - driver: nvidia
#           count: 1
#           capabilities: [gpu]
```

---

## Stopping the Stack

```bash
# Stop all services (keeps data)
docker compose stop

# Stop and remove containers (keeps data)
docker compose down

# Stop and remove everything (including data)
docker compose down -v  # ⚠️ DESTROYS DATA!
```

---

## Next Steps

### Multi-Node Setup (Raspberry Pi 5 Integration)

Coming soon! The architecture supports distributed nodes:

```
┌─────────────────────────────────────┐
│          Main Node (x86)            │
│  Orchestrator + API + Retriever     │
└───────────┬─────────────────────────┘
            │
            ├─────────────┬─────────────┐
            ↓             ↓             ↓
    ┌──────────────┐ ┌──────────────┐ ┌──────────────┐
    │ RPi 5 Node 1 │ │ RPi 5 Node 2 │ │ RPi 5 Node 3 │
    │ (CPU worker) │ │ (CPU worker) │ │ (CPU worker) │
    └──────────────┘ └──────────────┘ └──────────────┘
```

**Benefits:**
- Distributed inference across cheap ARM devices
- Load balancing across nodes
- Energy-efficient edge computing
- Failover and redundancy

**See:** `docker-compose.multinode.yml` for multi-node configuration

### Production Deployment

**Security Hardening:**
```bash
# Generate strong secrets
WEBUI_SECRET_KEY=$(openssl rand -hex 32)
OPENAI_API_KEY=$(openssl rand -hex 32)

# Enable TLS
# See: docs/technical/guides/TLS_Configuration.md

# Set up reverse proxy (Nginx/Caddy)
# See: docs/deployment/Production_Deployment_Guide.md
```

**Monitoring:**
```bash
# Enable Prometheus metrics
PROMETHEUS_ENABLED=true
PROMETHEUS_PORT=9090

# Add Grafana dashboard
# See: deploy/monitoring/grafana-dashboard.json
```

---

## Resources

**Documentation:**
- `ENERGY_ORCHESTRATION_STATUS.md` - Energy-aware backend selection
- `CHANGELOG.md` - Recent changes and RFC 7807 implementation
- `docs/technical/guides/Energy_API_Headers.md` - Energy header specification
- `docs/technical/architecture/Multi_Backend_Strategy.md` - Backend selection strategy

**Configuration:**
- `.env.example` - All environment variables
- `deploy/config/backends.yaml` - Backend configuration
- `docker-compose.yml` - Service definitions

**Support:**
- GitHub Issues: https://github.com/mfahsold/fluxibri_core/issues
- Documentation: `docs/`

---

## FAQ

**Q: Can I use other frontends besides Open WebUI?**
A: Yes! Any OpenAI-compatible client works. Point it to `http://localhost:8100/v1`

**Q: Does Fluxibri replace LocalAI/Ollama?**
A: No. Fluxibri orchestrates them. It adds intelligent routing, RAG, web research, and energy optimization.

**Q: Can I use both LocalAI and Ollama simultaneously?**
A: Yes! Fluxibri automatically selects the best backend based on query complexity, energy signals, and load.

**Q: How do I add my own documents for RAG?**
A: Use the context builder tool:
```bash
./fluxibri context add /path/to/docs
```

**Q: Does streaming work?**
A: Yes! Streaming is delegated to LocalAI/Ollama. Fluxibri passes through SSE events.

**Q: What models are supported?**
A: Any GGUF model for LocalAI, any Ollama-compatible model. See model compatibility list.

---

**Author:** Fluxibri Team
**Last Updated:** 2025-10-26
**Version:** v0.1.0 MVP
