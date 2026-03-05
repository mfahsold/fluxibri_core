---
title: "Architecture Decision: Document Management & RAG Strategy"
summary: "Clarifying Open WebUI docs vs. Open Brain MCP for local multi-tenant RAG"
updated: 2026-03-05
---

# Architecture Decision: Document Management & RAG Strategy (March 2026)

## The Question
- **Open WebUI's native Chroma RAG:** Upload docs locally, embedded & searchable within the session.
- **Fluxibri Open Brain MCP:** Custom-built PostgreSQL + pgvector with strict Row-Level Security.
- **Which one should we use?** And what about Web Search?

---

## Architecture Recommendation (SOTA 2026)

### ✅ **Best Practice: Hybrid Approach**

| Use Case | System | Why |
|----------|--------|-----|
| **Personal/Admin RAG** (No multi-tenant concern) | Open WebUI Native Chroma | Zero setup, instant upload-to-search. Good for quick experimentation. |
| **Org-Wide Multi-Tenant RAG** (Alice vs Bob data separation) | Open Brain MCP + PostgreSQL | Bulletproof RLS via `WHERE org_id = X AND (is_public OR user_id = Y)`. Prompt-Injection safe. |
| **Web/External Search** | MCP searxng Server | Privacy-first local search (via SearXNG). No cloud API keys. |

---

## Deep Dive: Each System

### 1️⃣ Open WebUI Native Document Management

**How it works:**
1. User uploads a PDF/TXT file via Open WebUI UI.
2. File is stored in Open WebUI's SQLite database + embedded via LLM.
3. Chroma vector store created automatically.
4. Chat queries search the Chroma DB, LLM gets the context.

**Strengths:**
- ✅ Zero external dependencies.
- ✅ Works out-of-the-box.
- ✅ Fine for single-user/admin scenarios.
- ✅ Documents stored per-workspace, not per-user.

**Weaknesses:**
- ❌ **No Row-Level Security (RLS).** If Bob uploads a file, Alice can search it too.
- ❌ **All users in a workspace see all documents.**
- ❌ **Prompt Injection vector:** If embeddings/docs contain adversarial content, LLM is exposed.

**Current Status in fluxibri-compose:**
- ✅ Enabled: `RAG_EMBEDDING_ENGINE: "openai"` (via LiteLLM → local qwen model)
- ❌ BUT: No documents uploaded yet.

---

### 2️⃣ Fluxibri Open Brain MCP + PostgreSQL/pgvector

**How it works:**
1. Documents stored in `open_brain_chunks` table.
2. Each chunk has: `content`, `embedding`, `org_id`, `user_id`, `is_public_to_org`.
3. Native Python Tool intercepts `search_knowledge(query)` call.
4. Open WebUI injects `__user__` from JWT session → Python backend.
5. Backend executes: `SELECT ... WHERE org_id = %s AND (is_public_to_org = TRUE OR user_id = %s)`.
6. Results returned securely.

**Strengths:**
- ✅ **Strict Row-Level Security.** Alice's private docs hidden from Bob.
- ✅ **Prompt Injection resilient.** LLM never sees `org_id` or `user_id`.
- ✅ **Reciprocal Rank Fusion (RRF).** Semantic + keyword search merged intelligently.
- ✅ **Scalable.** pgvector optimized for 1M+ vectors.

**Weaknesses:**
- ❌ Requires separate Docker container (mcp-open-brain).
- ❌ Requires PostgreSQL knowledge.
- ❌ More setup overhead.

**Current Status in fluxibri-compose:**
- ✅ Deployed: `mcp-open-brain` running.
- ✅ Database: `open_brain_chunks` with test data (Acme Guidelines, Alice's diary, Bob's diary).
- ✅ Tool: `"Secure RAG RLS"` installed in Open WebUI via Native Python Tool.
- ⚠️ But: Not exposed as a convenient "Upload Document" button in Open WebUI yet.

---

### 3️⃣ Web Search (SearXNG MCP Server)

**Current Status:**
- ⚠️ `ENABLE_RAG_WEB_SEARCH: "false"` in docker-compose.yml.
- ❌ SearXNG MCP Server **not deployed** yet in compose.

**Option A: Use SearXNG (Local, Private)**
- Privacy-first, no external APIs.
- SearXNG aggregates results from multiple search engines.
- Can be added to MCP_SERVERS config.

**Option B: Disable (Current)**
- Recommended for fully offline/local-first development.
- Prevents accidental external API calls.

---

## 🎯 Recommendation for Fluxibri

### **For YOUR setup (March 2026):**

**✅ DO THIS:**
1. **Keep Open Brain MCP as primary RAG** for org-level multi-tenant docs.
   - Your test vectors (Alice's diary, Bob's diary) live here.
   - Use the `"Secure RAG RLS"` Native Python Tool in chats.
   - This is your **production-grade RAG**.

2. **Use Open WebUI native Chroma for personal notes/experiments.**
   - Upload quick PDFs for one-off Q&A.
   - Good for admin testing, no RLS needed.
   - Stored per-workspace, not synced to Open Brain.

3. **Skip Web Search for now** (or add SearXNG later).
   - Fully offline = predictable, fast, local-first.
   - If you need it: We can add SearXNG in 5 mins.

---

## Current Configuration Issues to Fix

### Problem 1: Unsafe System Prompt
The docker-compose.yml still has:
```bash
DEFAULT_SYSTEM_PROMPT: "You are the Fluxibri AI Assistant for organization Acme Corp. 
You are chatting with user {{USER_NAME}} (ID: {{USER_ID}}). An organization-wide memory..."
```

**Issue:** These template vars `{{USER_ID}}` are **not** replaced server-side anymore. They're shown literally to the LLM.

**Fix:** Remove this and rely solely on the **Native Python Tool's Server-Side Injection** via `__user__` dict.

### Problem 2: MCP Servers Not Wired
The `MCP_SERVERS` env var mentions "_open-brain" but may not be correctly formatted for Open WebUI's native MCP support.

**Fix:** We're already using the **Native Python Tool** approach (safer), so this is less critical. But we should document it.

---

## Action Items

- [ ] **Clean up docker-compose.yml** - Remove unsafe `DEFAULT_SYSTEM_PROMPT` variable injection.
- [ ] **Document the Secure RAG RLS tool usage** in Open WebUI.
- [ ] **Test:** Log in as Alice/Bob, invoke "Secure RAG RLS" tool, verify RLS works.
- [ ] **(Optional) Deploy SearXNG MCP** if you need web search.

---

## Summary Table

| Feature | Open WebUI Chroma | Open Brain MCP | Web Search (SearXNG) |
|---------|-------------------|-------------------|----------------------|
| **Multi-Tenant RLS** | ❌ No | ✅ Yes | N/A |
| **Privacy-First** | ⚠️ Workspace-level | ✅ User-level | ✅ Local |
| **Ease of Use** | ✅ Drag-drop | ⚠️ Via Native Tool | ⚠️ Need MCP deploy |
| **Current Status** | ✅ Ready | ✅ Ready | ❌ Not deployed |
| **Recommended** | Personal notes | Production RAG | Optional |

---

**Recommendation:** Use both! Open WebUI Chroma for quick personal RAG, Open Brain MCP for secure org-level knowledge management.
