---
title: "MCP vs Embedded RAG: Architecture Decision"
summary: "Analysis of two knowledge storage approaches and recommendation for Fluxibri"
updated: 2026-03-05
---

# MCP vs Embedded RAG: Architecture Decision

> **Current State (März 2026):** Fluxibri has TWO competing knowledge systems. This document analyzes which approach is best and proposes a unified strategy.

---

## Current Architecture (Status Quo - PROBLEMATIC)

### System 1: OpenWebUI Embedded RAG (pgvector)

```
User Upload → OpenWebUI File Input
    ↓
ingest-watcher → Chunk text (200 char)
    ↓
LiteLLM /embeddings → Qwen 0.5B vectors
    ↓
PostgreSQL pgvector → Storage & Vector Search
    ↓
OpenWebUI RAG Tool → Context retrieval in chats
```

**Characteristics:**
- ✅ **Fast:** Local pgvector, no network overhead
- ✅ **Simple:** Integrated into OpenWebUI, no external tools
- ❌ **Limited:** Only accessible within OpenWebUI chats
- ❌ **Isolated:** Knowledge trapped in OpenWebUI database
- ❌ **Single-user:** No org-level knowledge sharing

### System 2: MCP Open Brain (PostgreSQL + pgvector)

```
Any MCP Client → mcp-open-brain via SSE/stdio
    ↓
remember(content) → Store memory
    ↓
recall(query) → Vector search
    ↓
PostgreSQL pgvector → Persistent storage
    ↓
Used by: LiteLLM + MCP Clients (Claude, GitHub Copilot, etc.)
```

**Characteristics:**
- ✅ **Universal:** Accessible to ALL MCP clients (not just OpenWebUI)
- ✅ **Persistent:** Eternal Memory across sessions
- ✅ **Org-aware:** Multi-user knowledge sharing (RLS)
- ✅ **Standardized:** MCP protocol (Anthropic standard)
- ❌ **Slower:** Network call required (8080 SSE)
- ❌ **Not integrated:** OpenWebUI doesn't naturally use it

### Problem: DUPLICATION & COMPLEXITY

```
┌─────────────────────────────────────────────────────────────┐
│ TWO SEPARATE EMBEDDINGS SYSTEMS                             │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│ OpenWebUI RAG            ┃  MCP Open Brain                  │
│ ├─ pgvector (local)      ┃  ├─ pgvector (local)             │
│ ├─ Document storage      ┃  ├─ Memory storage              │
│ ├─ Chunk + Embed         ┃  ├─ Remember/Recall            │
│ ├─ Search scope: Chat    ┃  ├─ Search scope: Global       │
│ └─ Users: Alice/Bob      ┃  └─ Users: Cross-system        │
│                          ┃                                  │
│ VIOLATES DRY:            ┃  VIOLATES KISS:                 │
│ - Same CPU embedding 2x  ┃  - Doubled complexity          │
│ - Same pgvector 2x       ┃  - Maintenance burden          │
│ - Separate vector DBs    ┃  - User confusion              │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

---

## Three Proposed Solutions

### Option 1: OpenWebUI-Native RAG (KEEP CURRENT)

**Approach:** Enhance pgvector RAG in OpenWebUI, abandon MCP Open Brain

```
User Upload 
  → ingest-watcher 
  → LiteLLM embeddings 
  → pgvector in OpenWebUI
  → Chat context
```

**Pros:**
- ✅ Fastest (local pgvector)
- ✅ Simplest (no external calls)
- ✅ Already implemented

**Cons:**
- ❌ Knowledge isolated in OpenWebUI
- ❌ No CLI/Copilot access to documents
- ❌ Not scalable to multi-app ecosystem
- ❌ Contradicts Fluxibri design (local-first, shared cluster)

**Recommendation:** ❌ **NOT RECOMMENDED** - Locks knowledge in one app

---

### Option 2: MCP-Centric RAG (RECOMMENDED)

**Approach:** Use mcp-open-brain as THE knowledge store, expose via OpenWebUI MCP tool integration

```
User Upload 
  → ingest-watcher 
  → LiteLLM embeddings 
  → mcp-open-brain remember(doc) ← MCP Call
  → PostgreSQL pgvector (single store)
  → Query via mcp-open-brain recall() ← from OpenWebUI & any MCP client
  → ALL apps access same knowledge
```

**Architecture:**

```
OpenWebUI
├─ Display UI
├─ Accept uploads
└─ MCP Tool: "Search Open Brain"  ← Call mcp-open-brain
    │
    ↓ MCP SSE Call
    
mcp-open-brain (Single Source of Truth)
├─ remember() - Store documents
├─ recall() - Vector search
└─ PostgreSQL pgvector (shared, one DB)
    
Available to:
├─ OpenWebUI (via MCP Tool)
├─ Claude CLI (via MCP)
├─ GitHub Copilot (via MCP)
├─ Custom scripts (via Python client)
└─ Any MCP-compatible client
```

**Pros:**
- ✅ **DRY:** Single knowledge store (one pgvector DB)
- ✅ **Universal:** All tools access same memory
- ✅ **Scalable:** Cluster-wide knowledge
- ✅ **Standard:** MCP protocol (future-proof)
- ✅ **Aligned:** Matches Fluxibri "shared cluster" vision

**Cons:**
- ⚠️ Need OpenWebUI MCP tool integration (new development)
- ⚠️ Network latency (SSE call, ~100ms overhead)
- ⚠️ Requires ingest-watcher refactoring

**Recommendation:** ✅ **STRONGLY RECOMMENDED** - Best long-term architecture

---

### Option 3: Hybrid (SHORT-TERM COMPROMISE)

**Approach:** Keep both systems, but disable pgvector RAG in OpenWebUI, fetch from MCP Open Brain only

```
Immediate Actions:
├─ Remove: RAG_EMBEDDING_ENGINE from OpenWebUI
├─ Remove: ingest-watcher writes to pgvector
├─ Add: OpenWebUI "Ask Documents" button → mcp-open-brain recall()
├─ Add: ingest-watcher calls mcp-open-brain remember()
└─ Keep: Both systems for gradual migration

Result:
├─ Single source of truth (mcp-open-brain)
├─ Minimal disruptive changes
├─ Can backfill historical documents later
└─ Smooth transition period
```

**Pros:**
- ✅ Quick implementation (1-2 hours)
- ✅ No current OpenWebUI MCP integration needed
- ✅ Incremental migration path

**Cons:**
- ⚠️ Still uses two DBs (temporary)
- ⚠️ Not ideal long-term

**Recommendation:** ✂️ **ACCEPTABLE FOR NOW** - Fast path to DRY principle

---

## Implementation Roadmap

### Phase 1 (THIS WEEK): Hybrid Approach
- [ ] Disable pgvector RAG in OpenWebUI (set `RAG_EMBEDDING_ENGINE: "disabled"`)
- [ ] Modify ingest-watcher to call `mcp-open-brain.remember()` instead of direct pgvector insert
- [ ] Test: Upload document → should reach mcp-open-brain
- [ ] Manual test: Recall knowledge via `mcp-open-brain.recall()`

### Phase 2 (NEXT WEEK): MCP Tool Integration
- [ ] Add MCP Tool: `search_documents` to mcp-open-brain
- [ ] Register tool in OpenWebUI via `MCP_SERVERS` env var
- [ ] Test: Chat "What is in my uploaded documents?"
- [ ] Verify: mcp-open-brain tool is called automatically

### Phase 3 (FUTURE): Full MCP-Centric
- [ ] Remove pgvector RAG from OpenWebUI entirely
- [ ] Migrate all clients to MCP Open Brain
- [ ] Archive old pgvector schema
- [ ] One knowledge store to rule them all 👑

---

## Configuration Examples

### Option 2A: Via ingest-watcher → mcp-open-brain (RECOMMENDED)

**Modified ingest-watcher.py:**

```python
# Instead of: INSERT INTO pgvector_chunks
# Do this:

import requests

def store_embedding(doc_name, chunk_text, embedding_vector):
    """Store in mcp-open-brain via remember()"""
    
    response = requests.post(
        "http://mcp-open-brain:8080/",
        json={
            "jsonrpc": "2.0",
            "id": "doc-ingestion",
            "method": "tools/call",
            "params": {
                "name": "remember",
                "arguments": {
                    "content": f"Document: {doc_name}\n{chunk_text}",
                    "tags": ["document", "openwebui"],
                    "org_id": "default_org"
                }
            }
        },
        timeout=30
    )
    
    if response.status_code == 200:
        logger.info(f"✅ Stored in Open Brain: {doc_name}")
    else:
        logger.error(f"❌ Failed to store: {response.text}")
```

### Option 2B: Via OpenWebUI MCP Tool

**OpenWebUI environment config:**

```yaml
environment:
  # Remove old RAG
  RAG_EMBEDDING_ENGINE: "disabled"
  RAG_OPENAI_API_BASE_URL: "disabled"
  
  # Add MCP Server registration
  MCP_SERVERS: |
    {
      "open-brain": {
        "url": "http://mcp-open-brain:8080/sse",
        "description": "Fluxibri shared knowledge store",
        "tools": [
          "remember",
          "recall",
          "search_semantic"
        ]
      }
    }
```

**OpenWebUI system prompt:**

```
You are the Fluxibri AI Assistant.

When users ask about uploaded documents, always use the "recall" tool 
from the Open Brain to search the knowledge store.

When users provide new information to remember, suggest using the 
"remember" tool to store it for future reference.

Example:
User: "What was in my document about sustainability?"
You: "Let me search Open Brain for that..."
  → calls recall(query="sustainability")
  → gets [matching chunks]
  → answers with context

All knowledge is stored in Fluxibri's shared Open Brain system.
```

---

## Decision Matrix

| Criterion | Option 1<br/>(pgvector) | Option 2<br/>(MCP-Centric) | Option 3<br/>(Hybrid) |
|-----------|:---:|:---:|:---:|
| **DRY Compliance** | ❌ Duplicated | ✅ Single source | ✅ Single source |
| **Implementation Effort** | ✅ Already done | ⚠️ Medium (MCP tool) | ✅ Quick (2h) |
| **Universal Access** | ❌ OpenWebUI only | ✅ All MCP clients | ✅ All MCP clients |
| **Performance** | ✅ Fast (local) | ⚠️ +100ms latency | ⚠️ +100ms latency |
| **Scalability** | ❌ Single app | ✅ Cluster-wide | ✅ Cluster-wide |
| **Maturity** | ✅ Stable | ⚠️ Under development | ✅ Stable |
| **Long-term Viability** | ❌ Dead-end | ✅ SOTA | ✅ Bridge |

---

## RECOMMENDATION

### For Fluxibri (March 2026)

**Best Path: Option 3 (Hybrid) → Option 2 (MCP-Centric)**

1. **TODAY:** Implement Hybrid approach
   - Stop pgvector writes in OpenWebUI
   - Wire ingest-watcher → mcp-open-brain
   - Timeline: 1-2 hours
   - Risk: Low

2. **NEXT SPRINT:** Complete MCP Tool integration
   - Register mcp-open-brain in OpenWebUI MCP_SERVERS
   - Add search_documents tool
   - Timeline: 3-5 hours
   - Risk: Medium (new feature)

3. **FUTURE:** Deprecate pgvector RAG
   - Archive old system
   - Full MCP-centric architecture
   - Timeline: When confidence is high

### Rationale

✅ **Aligns with SOTA 2026:**
- MCP is Anthropic standard (future-proof)
- Cluster-wide knowledge is Fluxibri vision
- Matches "shared cluster" architecture

✅ **DRY Principle:**
- One pgvector database
- One embedding service
- One knowledge API

✅ **Practical:**
- Quick win (Option 3)
- Progressive enhancement (Option 2)
- No breaking changes

---

## Next Steps

1. Implement Option 3 (Hybrid) - Start today
2. Create ticket: "OpenWebUI MCP Tool Integration"
3. Update AGENTS.md with this decision
4. Archive old pgvector RAG documentation

