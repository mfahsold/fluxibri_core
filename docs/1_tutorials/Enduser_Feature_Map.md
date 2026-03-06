---
title: "Enduser Feature Map - Was Sie nutzen können & wo es noch blockt"
summary: "Komplette Übersicht: Features, UI-Location, Komponenten, und bekannte Impedimenta"
updated: 2026-03-06
---

# Enduser Feature Map

**Zielgruppe:** Enduser die mit Fluxibri über Open WebUI arbeiten  
**Zweck:** Klare Kartierung dessen, WAS funktioniert, WO es zu finden ist, WELCHE Komponente es ermöglicht, WAS noch blockt

---

## 📊 Quick Reference: Feature-Status Grid

| Feature | Im UI? | Funktioniert? | Komponenten | Blockers |
|---------|--------|---------------|-------------|----------|
| **Chat** | ✅ Yes | ✅ Full | LiteLLM + llama-box | None |
| **Model Selection** | ✅ Yes | ✅ Full | LiteLLM Router | None |
| **Streaming** | ✅ Yes | ✅ Full | llama-box | None |
| **Web Search** | ❌ No UI | ⏳ Available | SearXNG MCP Server | UI Integration missing |
| **File Upload** | ✅ Yes | ⏳ Partial | Open WebUI | RAG Backend not connected |
| **Knowledge Graph** | ❌ No UI | ✅ Available | Cognee | No Frontend, No Open WebUI integration |
| **Memory/Recall** | ❌ No UI | ✅ Available | Cognee MCP | No Open WebUI integration |
| **Image Generation** | ❌ No | ❌ Not deployed | (ComfyUI) | Service not deployed |

---

## 1️⃣ FEATURE: Chat Interface (✅ FULLY WORKING)

### How Enduser Accesses It
```
Open Browser → http://localhost:3000
Click "Sign In" or create account
Chat!
```

### What Happens Under the Hood
```
User types message
  ↓
Open WebUI (port 3000)
  ↓
LiteLLM Router (port 4000) - decides which model to use
  ↓
llama-box Inference (port 8080) - actual LLM
  ↓
Response streams back to UI
```

### Which Components Power This
- **Open WebUI**: Chat interface (port 3000)
- **LiteLLM**: Model routing & OpenAI-compatible API (port 4000)
- **llama-box**: Local CPU inference (port 8080)

### Known Issues
- None. Chat works perfectly.

### Where to Find Help
- [Open WebUI Docs](https://docs.openwebui.com)
- `/docs/2_how-to/deploy/Open_WebUI_Deployment.md`

---

## 2️⃣ FEATURE: Model Selection (✅ WORKING)

### How Enduser Uses It
```
In Chat Interface
  → Click model dropdown (top of chat)
  → Select from:
     • "eco" (0.5B - Fast, low quality)
     • "perf" (2B Vision - Balanced)
     • "heavy" (32B RPC - Best quality, slow)
  → Start chatting
```

### What Model Should I Use?
| Task | Model | Time | Quality |
|------|-------|------|---------|
| Quick answers | `eco` | 1-2s | OK |
| Normal questions | `perf` | 5-10s | Good |
| Complex reasoning | `heavy` | 30-60s | Excellent |

### Which Components Power This
- **LiteLLM**: Model routing (decides where to send query)
- **llama-box**: Runs the actual models

### Known Issues
- Model list may take 10s to load on first startup
- "heavy" tier may timeout on low-RAM systems

### Where to Find Help
- `/docs/2_how-to/guides/Open_WebUI_Configuration_Guide.md` (Model Parameters)
- `deploy/compose/litellm-config.yaml` (Model definitions)

---

## 3️⃣ FEATURE: Web Search (⏳ PARTIALLY BLOCKED - UI Missing)

### Status
- ✅ Backend: SearXNG MCP server running (just fixed!)
- ✅ Service: Can search the web
- ❌ UI: **No button/toggle in Open WebUI yet**
- ❌ Integration: Open WebUI not configured to call web search

### How It Should Work (When Complete)
```
User types: "What are the latest AI news?"
  ↓
Open WebUI detects query needs web search
  ↓
Calls SearXNG MCP (port 8082)
  ↓
SearXNG fetches from multiple search engines
  ↓
Results included in LLM context
  ↓
LLM answers with latest information
```

### Which Components Can Do This
- **SearXNG**: Privacy-preserving search engine (port 8888)
- **mcp-searxng**: MCP wrapper (port 8082 via SSE)
- **MCP Protocol**: Allows Open WebUI to call tools

### Current Blocker
```
❌ Open WebUI IS NOT CONFIGURED to use MCP for web search
   - MCP_SERVERS env var not set in docker-compose.yml
   - No "Web Search" toggle in Open WebUI UI settings
```

### Timeline to Fix
- **Immediate**: Update docker-compose.yml to add MCP_SERVERS
- **Short-term**: Test web search in Open WebUI chat
- **Medium-term**: Add visual UI toggle for web search

### Where to Find Help
- `/docs/4_explanation/Cognee_Best_Practices_Analysis.md` (MCP integration)
- `/docs/2_how-to/integrate/MCP_Integration_Guide.md`

---

## 4️⃣ FEATURE: File Upload & Document Q&A (⏳ PARTIALLY BLOCKED)

### Available Features
- ✅ Upload PDFs, DOCX, TXT in Open WebUI
- ❌ RAG (Retrieval-Augmented Generation) not working
- ❌ Knowledge search not available

### What Should Happen
```
User uploads PDF
  ↓
Open WebUI sends to RAG backend
  ↓
Cognee indexes document
  ↓
User can ask questions about the document
  ↓
LLM searches Cognee knowledge graph + answers
```

### Which Components Can Do This
- **Open WebUI**: File upload interface
- **Cognee**: Document indexing + knowledge graph
- **Cognee MCP**: Tool connection to LLM

### Current Blockers
```
❌ BLOCKER 1: Open WebUI RAG not configured
   - RAG_EMBEDDING_ENGINE env var missing
   - WARP_CORE integration missing

❌ BLOCKER 2: Cognee MCP not connected to Open WebUI
   - MCP_SERVERS env var not set
   - No "Query Knowledge Graph" function in Open WebUI
```

### Timeline to Fix
- **Immediate**: Update docker-compose.yml - add Cognee MCP to MCP_SERVERS
- **Short-term**: Test document upload + search
- **Medium-term**: Add Cognee graph visualization UI

### Where to Find Help
- `/docs/4_explanation/Cognee_Best_Practices_Analysis.md`
- `/integrations/applications/open-webui/README.md` (configuration examples)

---

## 5️⃣ FEATURE: Memory & Conversation History (⏳ PARTIALLY BLOCKED)

### What Works
- ✅ Conversations saved in Open WebUI (SQLite)
- ✅ Can view chat history
- ❌ No persistent memory ACROSS conversations
- ❌ No knowledge retention between sessions

### What Should Happen (Cognee Integration)
```
User: "My name is Alice and I work in marketing"
  → Conversation 1
  
(days later)

User: "What was my job again?"
  → Conversation 2
  
Should answer: "You're in marketing" (from Conversation 1)
```

### Current Status
- Open WebUI stores chats locally
- Cognee CAN store long-term memory
- **But they're not connected!**

### Which Components Can Do This
- **Cognee**: Graph database for long-term memory
- **Cognee MCP**: Exposes memory tools (`remember`, `recall`, `search_semantic`)
- **Open WebUI**: Can integrate via MCP

### Current Blockers
```
❌ Open WebUI is NOT configured to use Cognee MCP
   - MCP_SERVERS env var not set
   - No "Remember" function exposed
```

### Timeline to Fix
- **Immediate**: Update docker-compose.yml - hook up Cognee MCP
- **Short-term**: Test recall across conversations
- **Medium-term**: Add visual indicator "Memory available" in UI

### Where to Find Help
- `/docs/2_how-to/integrate/Cognee_Persona_Validation.md` (integration examples)
- `/docs/4_explanation/Cognee_Integration_Strategy.md` (architecture)

---

## 6️⃣ FEATURE: Knowledge Graph Visualization (❌ NOT AVAILABLE YET)

### What It Is
A visual graph showing:
- Entities (people, concepts, etc.)
- Relationships (connections between them)
- How Cognee understands the knowledge

### Current Status
- ✅ Cognee builds graphs internally
- ✅ Can export as JSON
- ❌ No visualization frontend
- ❌ No embedded UI in Open WebUI

### Example Use Case
```
User uploads: "Alice works at ACME Corp. Bob is her manager."

Visual Graph:
  [Alice] --"works at"--> [ACME Corp]
  [Bob] --"manages"--> [Alice]
```

### Which Components Can Provide This
- **Cognee**: Graph database + query API
- **Cognee Frontend** (not deployed): Official visualization tool
- **Open WebUI Plugin**: Could embed graph in sidebar

### Timeline to Implement
- **Immediate**: Test Cognee API exports (prove graphs are built)
- **Short-term**: Deploy Cognee Frontend separately
- **Medium-term**: Integrate visualization into Open WebUI

### Where to Find Help
- `/docs/2_how-to/integrate/Cognee_Persona_Validation.md` (graph queries section)
- https://topoteretes.github.io/cognee/ (official Cognee docs)

---

## 🚫 FEATURES NOT YET DEPLOYED

### Image Generation (ComfyUI)
- **Status**: Service not deployed
- **Timeline**: Priority 2 (after web search & memory working)

### Voice Chat (TTS/STT)
- **Status**: Open WebUI supports it, backend not configured
- **Timeline**: Priority 3

### Workflow Automation (n8n)
- **Status**: Service available but not integrated with Open WebUI
- **Timeline**: Priority 3

---

## 🛣️ ROADMAP: How Features Get Enabled

### PHASE 1: Minimum Viable Features (This Week)
```
Goal: Enduser opens Open WebUI and ALL features are visible + working

1. ✅ [DONE] SearXNG MCP server fixed
2. ⏳ [TODAY] Add MCP_SERVERS to docker-compose.yml
3. ⏳ [TODAY] Test web search toggle appears in Open WebUI
4. ⏳ [TODAY] Document how enduser enables each feature
```

### PHASE 2: Memory & Knowledge (Next Week)
```
1. Connect Cognee MCP to Open WebUI
2. Enable "Remember this" function in chat
3. Test cross-conversation recall works
4. Document memory lifecycle for enduser
```

### PHASE 3: Visualization (2-3 Weeks)
```
1. Deploy Cognee Frontend (official tool)
2. Add "View Knowledge Graph" button in Open WebUI
3. Allow enduser to explore discovered relationships
```

---

## ❓ FAQ: For Endusers

### Q: How do I search the web?
**A (Today):** Not available in UI yet. Backend is ready.  
**A (This week):** Will see "Web Search" toggle in Open WebUI chat settings.

### Q: Can the system remember me?
**A (Today):** Only within one conversation.  
**A (This week):** Will remember across conversations via Cognee.

### Q: Can I use image generation?
**A:** Not deployed yet. Available in 2-3 weeks.

### Q: How do I upload documents?
**A (Today):** Can upload in Open WebUI, but search doesn't work yet.  
**A (This week):** Will be able to upload + search documents.

### Q: Can I see the knowledge graph?
**A (Today):** Only as JSON API.  
**A (3 weeks):** Will have visual graph explorer.

### Q: Which model should I use?
**A:** 
- Fast answers? Use "eco"
- Normal questions? Use "perf"  
- Complex reasoning? Use "heavy"

---

## 📋 Configuration Checklist: What's Missing

### In `docker-compose.yml`
```yaml
open-webui:
  environment:
    # ✅ Present and working:
    - OPENAI_API_BASE_URL=http://litellm:4000/v1
    - WEBUI_AUTH=true
    
    # ❌ MISSING - Need to add:
    - MCP_SERVERS={"fluxibri-searxng": {"type": "sse", "url": "http://mcp-searxng:8082/sse"}, ...}
    - ENABLE_RAG_WEB_SEARCH=true
    - RAG_WEB_SEARCH_ENGINE=searxng
```

### What Blocks Features
```
WEB SEARCH:
  ❌ MCP_SERVERS env var not set in Open WebUI
  ⏳ (Fix: 2 lines of config)

MEMORY:
  ❌ Cognee MCP not in MCP_SERVERS
  ⏳ (Fix: 2 lines of config)

DOCUMENT Q&A:
  ❌ Cognee MCP not connected
  ❌ RAG embedding backend not configured
  ⏳ (Fix: 5 lines of config)

IMAGE GENERATION:
  ❌ ComfyUI service not deployed
  ⏳ (Fix: Need docker-compose service definition)

KNOWLEDGE GRAPH VISUALIZATION:
  ❌ No frontend deployed
  ⏳ (Fix: Deploy cognee-frontend or Cognee official UI)
```

---

## 🎯 Summary: Next Steps

### For Endusers (This Week)
1. Open WebUI chat works now ✅
2. Model selection works now ✅
3. **Web search will work after config update** (24h)
4. **Memory will work after Cognee integration** (24h)
5. Document Q&A will work next week

### For Developers
See `/docs/3_reference/ENDUSER_BLOCKER_LIST.md` for technical implementation tasks.

---

## 📚 Related Documentation
- [Open WebUI Deployment Guide](/docs/2_how-to/deploy/Open_WebUI_Deployment.md)
- [Cognee Integration Strategy](/docs/4_explanation/Cognee_Integration_Strategy.md)
- [MCP Integration Guide](/docs/2_how-to/use/MCP_Integration_Guide.md)
- [Service Integration Troubleshooting](/docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md)
