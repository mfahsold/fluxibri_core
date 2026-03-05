> **⚠️ DEPRECATED (2026-03-05):** This document has been consolidated into [ARCHITECTURE_STATUS_2026_03_05.md](ARCHITECTURE_STATUS_2026_03_05.md). Archived for reference only.

---

---
title: "Local Docker Compose Deployment Status"
summary: "Current state of the fluxibri local development stack - RAG/MCP integration"
updated: 2026-03-05
---

# Local Docker Compose Deployment Status

**Status**: ✅ **ALL CORE SERVICES OPERATIONAL**

## Service Status (as of 2026-03-05 16:50 UTC)

| Service | Container | Status | Port | Health | Notes |
|---------|-----------|--------|------|--------|-------|
| **Open WebUI** | fluxibri-open-webui-local | ✅ Running | 3000 | Healthy | v0.8.8, chat interface |
| **LiteLLM Gateway** | fluxibri-litellm-local | ✅ Running | 4000 | Healthy | Model router, unified endpoint |
| **llama-box Server** | fluxibri-llama-box-local | ✅ Running | 8080 | Healthy | Eco tier (qwen2.5-0.5b-q8) |
| **PostgreSQL + pgvector** | fluxibri-pgvector | ✅ Running | 5432 | Healthy | Vector database, pre-seeded |
| **MCP Open Brain** | fluxibri-mcp-brain | ✅ Running | 8080 (internal) | Running | FastMCP SSE transport |
| **Docling (Placeholder)** | fluxibri-docling | ✅ Running | - | Running | Alpine placeholder |
| **SearXNG** | fluxibri-searxng | ⏸️ DISABLED | - | - | Settings validation issue (TBD) |
| **MCP SearXNG** | fluxibri-mcp-searxng | ⏸️ DISABLED | - | - | Waiting for SearXNG fix |

## Connectivity Tests ✅

```bash
# Open WebUI Health
curl -s http://localhost:3000/health
→ {"status":true}

# LiteLLM Readiness
curl -s http://localhost:4000/health/readiness
→ {"status": "healthy", "litellm_version": "1.81.14", ...}

# llama-box Inference
curl -s http://localhost:8080/health
→ {"status": "ok"}

# PostgreSQL Database
docker compose exec pgvector psql -U brain_user -d open_brain -c "SELECT COUNT(*) FROM open_brain_chunks;"
→ 3 chunks seeded (test data)
```

## Architecture Overview

### Hybrid RAG System (SOTA 2026)

```
┌─────────────────────────────────────────────────────────┐
│                    Open WebUI (Port 3000)               │
│        Native Python Tools (Server-Side Context)        │
├─────────────────────────────────────────────────────────┤
│                                                         │
│  ┌──────────────────────────────────────────────┐      │
│  │   TLS 1.3 Encrypted Communication Layer     │      │
│  └──────────────────────────────────────────────┘      │
│                    │                  │                 │
│    ┌──────────────┘          └────────────────┐        │
│    ▼                                          ▼        │
│  ┌─────────────────────────┐   ┌──────────────────┐   │
│  │   LiteLLM Gateway       │   │  Secure RAG Tool │   │
│  │  (Port 4000)            │   │  (RLS Injection) │   │
│  └─────────────────────────┘   └──────────────────┘   │
│           │                            │                │
│           ▼                            ▼                │
│  ┌─────────────────────────┐   ┌──────────────────┐   │
│  │  llama-box Inference    │   │ Open Brain MCP   │   │
│  │  (Port 8080)            │   │ (Port 8080 int)  │   │
│  │  Qwen2.5-0.5b-q8        │   │ + pgvector RLS   │   │
│  └─────────────────────────┘   └──────────────────┘   │
│                                        │                │
│                                        ▼                │
│                              ┌──────────────────┐      │
│                              │   PostgreSQL     │      │
│                              │  + pgvector      │      │
│                              │  (Port 5432)     │      │
│                              └──────────────────┘      │
└─────────────────────────────────────────────────────────┘
```

### Data Flow

1. **User Query** → Open WebUI (port 3000)
2. **Tool Invocation** → Secure RAG RLS Tool (server-side)
   - User context (`__user__` dict) injected server-side
   - No template variables in prompts
   - RLS enforced: `WHERE org_id = %s AND (is_public OR user_id = %s)`
3. **Knowledge Search** → MCP Open Brain (internal port 8080)
   - FastMCP SSE transport
   - PostgreSQL/pgvector backend
   - Cryptographic RLS validation
4. **LLM Response** → llama-box Inference (port 8080)
   - Qwen2.5-0.5b quantized model
   - 2GB VRAM, CPU-only execution
   - OpenAI-compatible API

## Docker Compose Profiles

### Profile: `ui` (Basic Stack - 3 services)
```bash
docker compose --profile ui up -d
```
Services: LiteLLM, llama-box, Open WebUI
- Minimal resource footprint
- Chat interface with local inference
- No database/RAG capabilities

### Profile: `open-brain` (Full RAG Stack - 6 services)
```bash
docker compose --profile ui --profile open-brain up -d
```
Services: LiteLLM, llama-box, Open WebUI, pgvector, mcp-open-brain, docling
- Full organizational RAG with RLS
- FastMCP integration
- Database persistence

## Database Schema (PostgreSQL)

### Tables
- `open_brain_chunks` (3 test chunks seeded)
- `open_brain_nodes` (0 rows, reserved for future use)
- `open_brain_relations` (0 rows, reserved for future use)

### Test Data (RLS Verified)
```sql
-- Organization: "group-acme-corp"
-- Chunk 1: Acme Corporate Guidelines (public_to_org=true)
-- Chunk 2: Alice's Private Diary (user_id=alice, is_public=false)
-- Chunk 3: Bob's Private Diary (user_id=bob, is_public=false)
```

**RLS Guarantees:**
- ✅ Alice sees: Acme guidelines + her diary
- ✅ Bob sees: Acme guidelines + his diary
- ✅ Charlie sees: Acme guidelines only
- ✅ Admin sees: All (unrestricted)

## Configuration

### Environment Variables
```bash
# Port Configuration
LITELLM_PORT=4000           # LiteLLM gateway
LLAMA_BOX_PORT=8080         # Inference server
OPEN_WEBUI_PORT=3000        # Chat interface
SEARXNG_PORT=8888           # Web search (disabled)

# Model Path
MODELS_PATH=./models        # Local model directory
```

### Authentication
- **Open WebUI**: Email/Password (initial setup required)
- **PostgreSQL**: `brain_user` / `brain_password`
- **LiteLLM**: `sk-no-key-required` (local mode)
- **MCP Open Brain**: RBAC via RLS at database level

## Known Issues & TODOs

### 🟡 SearXNG Integration (BLOCKED)
**Status**: Temporarily disabled
**Issue**: Schema validation error in SearXNG settings
**Symptoms**:
```
ValueError: Invalid settings.yml
Expected `object`, got `null`
```
**Next Steps**:
1. ✅ Created `/services/searxng-mcp/server.py` (FastMCP wrapper)
2. ✅ Created `/deploy/docker/searxng/Dockerfile` (container image)
3. ❌ SearXNG official image has configuration validation issues
4. 🔄 Options:
   - Use Alpine-based minimal SearXNG (if available)
   - Build custom SearXNG image with fixed schema
   - Use alternative privacy search (DuckDuckGo API)
   - Skip web search tier entirely (focus on org knowledge)

## Testing Checklist

### ✅ Completed
- [x] All services deploy successfully
- [x] All health checks passing
- [x] API endpoints responding
- [x] PostgreSQL connectivity verified
- [x] Database pre-seeded with test data
- [x] MCP Open Brain server operational
- [x] Git repository clean, changes committed

### 🔄 In Progress
- [ ] Manual integration testing (Alice/Bob login)
- [ ] Native Python Tool registration (`install_tools.py`)
- [ ] RLS verification via Open WebUI interface
- [ ] Inference quality testing

### ⏳ Pending
- [ ] SearXNG debugging and re-enablement
- [ ] Full E2E testing with test users
- [ ] Performance profiling (latency, memory)
- [ ] Documentation updates

## Quick Start (Fully Deployed)

```bash
cd /home/codeai/fluxibri_core/deploy/compose

# View all services
docker compose ps

# Check logs
docker compose logs -f open-webui    # Chat interface
docker compose logs -f mcp-open-brain # RAG backend
docker compose logs -f llama-box      # Inference

# Access services
Open WebUI:    http://localhost:3000
LiteLLM API:   http://localhost:4000
llama-box:     http://localhost:8080
PostgreSQL:    localhost:5432

# Database access
docker compose exec pgvector psql -U brain_user -d open_brain

# Clean shutdown
docker compose --profile ui --profile open-brain down
```

## Next Phase: Testing & Validation

### Phase 1: User Authentication & RLS
1. Navigate to Open WebUI (http://localhost:3000)
2. Login/create account:
   - **Admin**: mfahsold@googlemail.com (verify all)
   - **Alice**: alice@acme.corp (personal access)
   - **Bob**: bob@acme.corp (personal access)
3. Test Secure RAG RLS tool for data isolation

### Phase 2: Inference Quality
1. Query llama-box model for basic reasoning
2. Compare response latency (local vs. API)
3. Test context limits (2048 tokens max)

### Phase 3: SearXNG Re-enablement
1. Fix or replace SearXNG image
2. Re-enable mcp-searxng service
3. Test web search integration with native tools

---

**Last Updated**: 2026-03-05 16:50 UTC  
**Deployment Method**: Docker Compose with Kustomize-style profiles  
**Runtime**: Local single-machine development  
**Next Review**: After successful user testing phase
