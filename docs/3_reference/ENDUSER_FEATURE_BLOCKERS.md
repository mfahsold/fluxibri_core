---
title: "Enduser Feature Blocker List - Was uns im Weg steht"
summary: "Technische Impedimenta, Priorität, und genaue Fixes für jedes Feature"
updated: 2026-03-14
---

# 🚫 Enduser Feature Blocker List

**Purpose:** Systematisch dokumentieren WAS Features blockt, WIE man sie fixt, und IN WELCHER ORDNUNG  
**Anti-Addition-Bias Ansatz:** NICHT neue Features addieren, sondern **Blockierungen subtrahieren**

> **Scope-Entscheidung:** Fuer die aktuelle Produktstufe ist das Ziel nicht, jede Cognee-Funktion sichtbar zu machen.
> Der produktreife Kern ist: Upload -> Docling Parsing -> Cognee Ingest -> quellenbasierte Q&A -> spaetere Erinnerung.
> Ein separater Knowledge-Graph-Arbeitsplatz bleibt optional und ist **kein** Release-Blocker fuer das Basis-Erlebnis.

---

## 📊 Blocker Status Matrix

| Feature | Blocker | Severity | Fix Time | Status |
|---------|---------|----------|----------|--------|
| Web Search | MCP_SERVERS env var missing | HIGH | 30min | ✅ RESOLVED 2026-03-06 |
| Memory/Recall | Cognee MCP not connected | HIGH | 1h | ✅ RESOLVED 2026-03-06 |
| Document Q&A | RAG backend disconnect | MEDIUM | 2h | ✅ RESOLVED 2026-03-06 |
| Knowledge Graph | Frontend not deployed | MEDIUM | 1h | 🔄 Planned |
| Image Generation | ComfyUI not deployed | LOW | 4h | 🔄 Planned |

---

## K3s Ingestion Reliability (Current Operational Blockers)

### Current Symptoms (March 2026)

- Large PDF ingestion can run for 20+ minutes and intermittently hit timeout/retry loops.
- During Docling long-runs, end users previously saw little live progress context ("processing" without deep phase detail).
- Retry behavior improved, but parse complexity for very large files is still workload-dependent.

### Root Causes

- **Synchronous conversion path bottleneck**: blocking `POST /v1/convert/file` requests made watcher-side visibility coarse and encouraged timeout-retry ambiguity.
- **High-variance document complexity**: page density, OCR/layout complexity, and rich media can drive nonlinear CPU/RAM behavior.
- **No hard ingest size boundary** (historically): large uploads were accepted into the same parse path as small docs.

### Mitigation State (Implemented)

- Watcher now supports **async Docling conversion** (`/v1/convert/file/async` + poll/result endpoints).
- Status heartbeats now include async task metadata (`task_id`, `task_status`, queue position, processing counters).
- Conservative conversion options are applied by default to reduce memory-heavy enrichment paths.
- Configurable max file size guard (`DOCLING_MAX_FILE_BYTES`) fails oversized files fast.
- Large PDFs now switch to **incremental Docling page windows** (`page_range`) once they cross a configurable size threshold; extracted text is merged window-by-window instead of relying on one monolithic parse.

### Remaining Structural Problems

- Async mode improves resilience and observability, but does not alone guarantee low memory on pathological documents.
- Incremental page-window parsing lowers peak pressure, but it is still serial inside one watcher job and can remain slow for very large/OCR-heavy documents.
- Parallel ingest throughput is still constrained by single watcher replica + single Docling pod model.
- Historical failed status files still produce stale UI failure toasts unless they are archived/cleaned up.
- Native Docling async progress is still shallow because `task_meta` is effectively empty in current runtime responses.

### Next Mitigation / Refactoring Track

1. Add bounded concurrent workers with per-job memory budget and queue backpressure.
2. Archive stale failed status files and teach the UI/API to distinguish historical failures from active regressions.
3. Persist phase-level SLO metrics (parse time, retry count, memory peak, window count) for regression detection.

---

## BLOCKER #1: Web Search Not Available in UI

### What's Broken
```
Enduser tries to search the web
  → No "Web Search" toggle in Open WebUI
  → No way to enable web search
  → SearXNG backend is ready, but unreachable from Open WebUI
```

### Root Cause
```
open-webui (docker-compose.yml)
  ├── Missing: MCP_SERVERS env variable
  ├── Missing: ENABLE_RAG_WEB_SEARCH=true
  ├── Missing: RAG_WEB_SEARCH_ENGINE=searxng
  └── Result: No MCP server discovery
      → No "Web Search" function in UI
```

### The Fix (EXACT LINES TO ADD)
```yaml
# File: deploy/compose/docker-compose.yml
open-webui:
  environment:
    # ... existing config ...
    
    # ADD THESE LINES:
    - MCP_SERVERS={"fluxibri-searxng":{"type":"sse","url":"http://mcp-searxng:8082/sse"}}
    - ENABLE_RAG_WEB_SEARCH=true
    - RAG_WEB_SEARCH_ENGINE=searxng
    - SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>
```

### Implementation Steps
```yaml
1. Edit: deploy/compose/docker-compose.yml
2. Add: MCP_SERVERS env var (above, line ~130)
3. Test: docker compose restart open-webui
4. Verify: 
   - Open WebUI UI shows "Web Search" button
   - MCP_SERVERS logged in container
5. Test: Ask "What's the latest AI news?" → should search web
```

### Expected Outcome (After Fix)
```
User: "What's new in AI?"
  ↓
Open WebUI sees MCP_SERVERS config
  ↓
Shows "Web Search" toggle
  ↓
User enables toggle
  ↓
LLM calls SearXNG via MCP
  ↓
Results included in answer
```

### Validation Command
```bash
# Check if Open WebUI picked up MCP config
docker compose logs open-webui | grep -i mcp

# Check if SearXNG MCP is accessible
curl -N http://localhost:8082/sse | head -5

# Test search directly (if curl supports SSE)
# (SSE streams, so curl will timeout - expected)
```

### Files to Modify
- `deploy/compose/docker-compose.yml` (lines ~125-135)

### Effort
- **Time**: 30 minutes
- **Risk**: Low (side-by-side config, no code changes)
- **Testing**: Simple UI verification

---

## BLOCKER #2: Memory & Recall Not Connected

### What's Broken
```
Enduser talks to AI in Conversation 1:
  "My name is Alice, I'm a designer"

Hours later, Conversation 2:
  Enduser: "What's my name?"
  AI: "I don't have access to previous conversations"
  
Expected: AI should remember from Cognee
```

### Root Cause
```
open-webui (docker-compose.yml)
  ├── Missing: Cognee MCP in MCP_SERVERS
  ├── Missing: MCP server configuration
  └── Result: No access to Cognee tools
      → No `remember()` / `recall()` functions
      → No long-term memory
```

### The Fix
```yaml
# File: deploy/compose/docker-compose.yml
open-webui:
  environment:
    # Update existing MCP_SERVERS (add Cognee):
    - MCP_SERVERS={
        "fluxibri-searxng": {
          "type": "sse",
          "url": "http://mcp-searxng:8082/sse"
        },
        "fluxibri-cognee": {
          "type": "sse",
          "url": "http://cognee-mcp:8000/sse"
        }
      }
```

### Implementation Steps
```yaml
1. Edit: deploy/compose/docker-compose.yml
2. Update: MCP_SERVERS JSON (add cognee-mcp entry)
3. Verify: cognee-mcp service is running
   - docker compose ps cognee-mcp
4. Restart: docker compose restart open-webui
5. Test:
   - Say "Remember: I like coffee"
   - Later ask "What do I like?"
   - Should answer from Cognee memory
```

### Expected Outcome
```
User: "I'm a software engineer"
  → Open WebUI recognizes intent
  → Calls Cognee `remember()` function
  → Stores in graph: User[name=alice, role=engineer]
  
(Later)

User: "What's my role?"
  → Open WebUI calls Cognee `recall()` function
  → Gets: "engineer"
  → LLM responds: "You're a software engineer"
```

### Validation Commands
```bash
# Check Cognee MCP accessibility
curl -N http://localhost:8000/sse | head -5

# Check if Open WebUI logs show Cognee connection
docker compose logs open-webui | grep -i cognee

# Test memory via Cognee API directly (if available)
curl http://localhost:8000/datasets/default/search \
  -X POST \
  -H "Content-Type: application/json" \
  -d '{"query": "Alice"}'
```

### Files to Modify
- `deploy/compose/docker-compose.yml` (update MCP_SERVERS line)

### Effort
- **Time**: 1 hour (testing memory flow)
- **Risk**: Low (MCP is designed for this)
- **Testing**: Conversation history memory test

---

## BLOCKER #3: Document Q&A (RAG) Not Working

### What's Broken
```
Enduser uploads PDF to Open WebUI
  → File accepted
  → But can't search/Q&A inside it
  
Expected: "Summary this PDF" → AI reads document
Actual: AI ignores uploaded document
```

### Root Causes (Multiple)
```
1. RAG Backend Not Configured
   ├── RAG_EMBEDDING_ENGINE not set
   ├── No vector DB configured
   └── Documents not indexed

2. Cognee MCP Not Connected (also needed for RAG)
   ├── MCP_SERVERS missing cognee-mcp entry
   └── No `search_documents()` function available

3. Document Processing Pipeline Missing
   ├── Warp-Core not deployed
   └── Document chunking/embedding not working
```

### The Quick Fix (Partial)
```yaml
# File: deploy/compose/docker-compose.yml
open-webui:
  environment:
    # Add Cognee MCP (enables `search_documents()`)
    - MCP_SERVERS={
        "fluxibri-cognee": {
          "type": "sse",
          "url": "http://cognee-mcp:8000/sse"
        }
      }
    
    # Configure RAG (enables document embedding)
    - ENABLE_RAG=true
    - RAG_EMBEDDING_ENGINE=cognitif  # Use Cognee for embeddings
    - RAG_EMBEDDING_MODEL=text-embedding-3-small  # via LiteLLM
    - RAG_DOCUMENT_CHUNK_SIZE=500
    - RAG_DOCUMENT_OVERLAP=100
```

### Implementation Steps
```yaml
1. Add: Cognee MCP to MCP_SERVERS (see BLOCKER #2)
2. Add: RAG_* env vars (above)
3. Verify: cognee service is running
   - docker compose ps cognee-mcp
4. Restart: docker compose restart open-webui
5. Test:
   - Upload small PDF
   - Ask question about PDF content
   - Check if AI references document
```

### Expected Outcome (AFTER COGNEE MCP WORKS)
```
User: [uploads "design-guide.pdf"]
  → Open WebUI sends to Cognee
  → Cognee chunks & embeds document
  → Stores in vector DB (Cognee)
  
User: "What's the color palette?"
  → Open WebUI calls Cognee `search_documents()`
  → Cognee searches vector DB
  → Returns relevant chunks
  → LLM includes in context & answers
```

### Deep Blockers (Full RAG Not Yet Available)
```
⚠️ Note: Full document Q&A requires:

1. ✅ Cognee configured ← We have this
2. ✅ Document chunking ← Cognee has this
3. ✅ Vector embeddings ← Cognee/LiteLLM provide
4. ❓ Document Upload Handler ← Open WebUI might need plugin
5. ❓ Search UI Toggle ← Need "Search Documents" button

Recommendation:
  - Implement BLOCKER #2 first (Memory basics)
  - Test simple recall works
  - Then add document upload plugin
```

### Files to Modify
- `deploy/compose/docker-compose.yml` (add MCP_SERVERS + RAG env vars)
- `integrations/applications/open-webui/README.md` (document configuration)

### Effort
- **Time**: 2-3 hours (needs testing with Cognee)
- **Risk**: Medium (RAG is complex, may need plugins)
- **Testing**: Upload → search flow validation

---

## BLOCKER #4: Knowledge Graph Visualization Missing

### What's Broken
```
Enduser wants to SEE the relationships Cognee discovered
  → No visualization available
  → Only JSON export possible
  
Expected: Visual graph with nodes/edges
Actual: Terminal output only
```

### Root Causes
```
1. No Frontend Deployed
   ├── Cognee official frontend not running
   ├── Open WebUI plugin not built
   └── Visualization tool not accessible

2. No Integration Point
   ├── No "View Knowledge Graph" button in Open WebUI
   ├── No embedded iframe for graph
   └── No way to navigate relationships in UI
```

### Solution Options (Pick One)

#### Option A: Deploy Cognee Official Frontend
```bash
# Cognee provides official visualization tool
docker compose up -d cognee-frontend

# Access at: http://localhost:5000
# Shows all knowledge graphs automatically
```

#### Option B: Add Open WebUI Plugin
```html
<!-- Create: integrations/applications/open-webui/plugins/knowledge-graph.html -->
<!-- Embeds Cognee graph visualization in Open WebUI sidebar -->
```

#### Option C: Use Cognee Graph Visualizer API
```python
# Python script to generate PNG/HTML of graph
POST /datasets/{dataset_id}/visualize
  → Returns interactive HTML graph
  → Can embed in Open WebUI
```

### Recommended Approach
```yaml
PHASE 1 (This Week):
  1. Deploy Cognee Frontend (easiest option)
  2. Test it displays graphs correctly
  3. Document URL for endusers
  
PHASE 2 (Next Week):
  1. Create Open WebUI plugin
  2. Add "View Graph" button in chat settings
  3. Embed visualization in sidebar
```

### Implementation (Option A - Easiest)
```yaml
# File: deploy/compose/docker-compose.yml
cognee-frontend:
  image: raiconnect/cognee:latest-frontend
  container_name: fluxibri-cognee-frontend
  restart: unless-stopped
  ports:
    - "${COGNEE_FRONTEND_PORT:-5433}:3000"
  environment:
    - COGNEE_API_URL=http://cognee-mcp:8000
    - COGNEE_GRAPH_DATABASE=kuzu
  depends_on:
    - cognee-mcp
  networks:
    - fluxibri-local

# Then restart compose
docker compose up -d cognee-frontend
```

### Validation
```bash
# Check if frontend is running
docker compose ps cognee-frontend

# Access: http://localhost:5433
# Should show Cognee dashboard with graphs
```

### Files to Modify
- `deploy/compose/docker-compose.yml` (add cognee-frontend service)

### Effort
- **Time**: 1 hour (simple deployment)
- **Risk**: Low (uses official tool)
- **Testing**: Just verify UI loads

---

## BLOCKER #5: Image Generation Not Deployed

### What's Broken
```
Enduser asks: "Generate an image of a sunset"
  → Open WebUI doesn't support image generation
  → ComfyUI service not running
  
Expected: AI generates image
Actual: No image generation possible
```

### Root Causes
```
1. ComfyUI Not Deployed
   ├── Service definition missing from docker-compose.yml
   ├── No image build available
   └── No integration with Open WebUI

2. No Integration Point
   ├── No `generate_image()` function in Open WebUI
   ├── No UI button for image gen
   └── No Stable Diffusion model loaded
```

### Solution
```yaml
# File: deploy/compose/docker-compose.yml
comfyui:
  image: ghcr.io/fluxibri/comfyui:latest
  container_name: fluxibri-comfyui-local
  restart: unless-stopped
  ports:
    - "${COMFYUI_PORT:-8188}:8188"
  volumes:
    - comfyui-models:/app/models
    - comfyui-outputs:/app/output
  environment:
    - GPU_DEVICE=auto  # Auto-detect GPU
  networks:
    - fluxibri-local
  healthcheck:
    test: ["CMD", "curl", "-f", "http://127.0.0.1:8188/api/config"]
    interval: 30s
    timeout: 10s
    retries: 3

# Then in open-webui environment:
open-webui:
  environment:
    - ENABLE_IMAGE_GENERATION=true
    - IMAGE_GENERATION_ENGINE=comfyui
    - COMFYUI_BASE_URL=http://comfyui:8188
```

### Implementation Steps
```yaml
1. Add: ComfyUI service to docker-compose.yml
2. Build: docker compose build comfyui
3. Start: docker compose up -d comfyui
4. Wait: Model download (~5-10GB, depends on GPU)
5. Test: 
   - curl http://localhost:8188/api/config
   - Should return config (ComfyUI ready)
6. Enable: Add env vars to Open WebUI (above)
7. Verify: Open WebUI UI shows "Generate Image" option
```

### Timeline
```yaml
- Build: 30 min
- Model Download: 5-15 min (5-10GB)
- Integration: 30 min
- Testing: 30 min
Total: ~2 hours (including download)
```

### Files to Modify
- `deploy/compose/docker-compose.yml` (add comfyui service + updates to open-webui env)

### Effort
- **Time**: 2-4 hours (depends on GPU speed)
- **Risk**: Medium (GPU VRAM requirements)
- **Testing**: Generate test image

---

## 🎯 IMPLEMENTATION PRIORITY

### CRITICAL (This Week)
```yaml
Must-Have for MVP:

1. ✅ [DONE] SearXNG MCP server fixed
2. ⏳ [30min] BLOCKER #1: MCP_SERVERS env var
3. ⏳ [1h] BLOCKER #2: Cognee MCP connection
4. ⏳ [1h] Document & test features work
   Total: ~2.5 hours
```

### HIGH (Next Week)
```yaml
Nice-to-Have for better UX:

5. ⏳ [2h] BLOCKER #3: Full RAG setup
6. ⏳ [1h] BLOCKER #4: Knowledge graph viz
   Total: ~3 hours
```

### MEDIUM (2-3 Weeks)
```yaml
Optional:

7. ⏳ [2-4h] BLOCKER #5: Image generation
```

---

## 📋 Quick Checklist: Fix Everything This Week

### Step 1: Web Search (30 min)
```bash
cd /home/codeai/fluxibri_core/deploy/compose
# Edit docker-compose.yml - add MCP_SERVERS env var
# See BLOCKER #1 above for exact lines

docker compose restart open-webui
# Verify: curl http://localhost:3000
# Check: "Web Search" button appears?
```

### Step 2: Memory System (1 hour)
```bash
# Edit docker-compose.yml - update MCP_SERVERS to include cognee-mcp
# See BLOCKER #2 above

docker compose restart open-webui
# Test: Tell AI something, ask it later in different conversation
# Verify: AI remembers
```

### Step 3: Document Q&A (1 hour)
```bash
# Edit docker-compose.yml - add RAG env vars
# See BLOCKER #3 above

docker compose restart open-webui
# Test: Upload small PDF
# Verify: Can ask questions about PDF content
```

### Step 4: Knowledge Graph (1 hour optional, nur fuer Power-User)
```bash
# Add cognee-frontend service to docker-compose.yml
# See BLOCKER #4 above

docker compose up -d cognee-frontend
# Access: http://localhost:5433
# Verify: Graphs display correctly
```

---

## 🚀 Success Criteria

### Enduser Should Be Able To:
```
✅ Chat with AI (works now)
✅ Select model tier (works now)

✅ [AFTER FIX] Search the web in chat
✅ [AFTER FIX] Have system remember them
✅ [AFTER FIX] Upload & ask questions about documents
⚪ [OPTIONAL] See knowledge graph visualization
```

### Each Feature Should:
```
✅ Have visible UI button/toggle
✅ Work end-to-end (no errors)
✅ Be documented for enduser
✅ Have clear error messages if broken
```

### Intentional Stop Line

Fuer die aktuelle Phase stoppen wir sinnvoll nach:

```
1. Datei kommt an
2. Docling extrahiert verstaendlichen Inhalt
3. Cognee kann daraus Wissen ablegen und wiederfinden
4. Enduser bekommt im Chat eine brauchbare, quellenbasierte Antwort
5. Memory funktioniert ueber Chat-Grenzen hinweg
```

Nicht Teil des Pflichtumfangs:

```
- graph-first Bedienkonzept
- separater Wissenseditor
- zusaetzliche Spezial-UIs fuer Parsing, Chunking oder Entity-Tuning
- neue Feature-Familien, bevor der Kernpfad stabil ist
```

---

## 📚 Related Files
- `deploy/compose/docker-compose.yml` (main config)
- `docs/1_tutorials/UI_Feature_Guide.md` (user guide)
- `docs/4_explanation/Cognee_Integration_Strategy.md` (architecture)
- `integrations/applications/open-webui/README.md` (setup guide)

---

## 🆘 If Something Breaks

```bash
# Check what went wrong
docker compose logs open-webui | tail -50

# Check if services are running
docker compose ps

# Verify network connectivity
docker compose exec open-webui curl http://mcp-searxng:8082/sse

# Restart cleanly
docker compose down -v
docker compose up -d
```

---

**Last Updated:** 2026-03-09  
**Status:** All blockers identified, fixes ready to implement
