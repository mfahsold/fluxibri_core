---
title: "Enable All Features - 3-Hour Quick Start"
summary: "Step-by-step guide to enable Web Search, Memory, and Document Q&A TODAY"
updated: 2026-03-06
est_time: "3 hours"
---

# ⚡ Enable All Features - 3-Hour Implementation Guide

**Goal:** In 3 hours, endusers should see all features working in Open WebUI  
**Approach:** Simple config changes + verification  
**No Code Changes Required**

---

## 📋 Pre-Flight Checklist

```bash
# Make sure you're in the right directory
cd /home/codeai/fluxibri_core/deploy/compose

# Check all services are running
docker compose ps | grep -E "open-webui|litellm|llama-box|cognee|searxng|mcp-searxng"
# Should see 6 services, all "Up" and "Healthy"

# If any are missing, start them:
docker compose up -d
```

---

## ✅ TASK 1: Web Search (30 minutes)

### What We're Doing
Adding SearXNG MCP to Open WebUI so endusers can search the web

### Steps

**1.1 Edit docker-compose.yml**
```bash
# Open the file
nano docker-compose.yml

# Or use VS Code
code docker-compose.yml
```

**1.2 Find the open-webui environment section**
```
Look for: 
  open-webui:
    environment:
      - OPENAI_API_BASE_URL=http://litellm:4000/v1
      - WEBUI_AUTH=true
      ...
```

**1.3 Add these 4 lines after existing environment variables:**
```yaml
    - MCP_SERVERS={"fluxibri-searxng":{"type":"sse","url":"http://mcp-searxng:8082/sse"}}
    - ENABLE_RAG_WEB_SEARCH=true
    - RAG_WEB_SEARCH_ENGINE=searxng
    - SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>
```

**1.4 Restart Open WebUI**
```bash
docker compose restart open-webui

# Wait for it to start (check logs)
docker compose logs -f open-webui | head -20
# Should see: "Application startup complete"
# Press Ctrl+C to exit
```

**1.5 Verify in UI**
```
1. Open browser: http://localhost:3000
2. Start a new chat
3. Look for: "Web Search" button (top of chat)
4. Click it
5. Ask: "What's the latest AI news?"
6. Should get web search results in context
```

**1.6 Test It Works**
```bash
# In terminal, test the MCP endpoint directly:
curl -N http://localhost:8082/sse 2>&1 | head -3
# Should see: "data:" output (SSE stream)
# This means SearXNG MCP is responding

# In Open WebUI:
# Ask a question that requires current info, e.g., "What happened in the news today?"
# If web search works, it will mention recent events
```

### Success Criteria
```
✅ Web Search button visible in Open WebUI
✅ Can enable/disable web search in chat
✅ Questions answered with latest web results
✅ No errors in docker logs
```

---

## ✅ TASK 2: Memory System (60 minutes)

### What We're Doing
Connecting Cognee MCP to Open WebUI so system remembers users across conversations

### Steps

**2.1 Update docker-compose.yml (add Cognee to MCP_SERVERS)**
```yaml
# Find the MCP_SERVERS line you just added (should look like):
    - MCP_SERVERS={"fluxibri-searxng":{...}}

# Replace it with (to include both SearXNG AND Cognee):
    - MCP_SERVERS={"fluxibri-searxng":{"type":"sse","url":"http://mcp-searxng:8082/sse"},"fluxibri-cognee":{"type":"sse","url":"http://cognee-mcp:8000/sse"}}
```

**2.2 Verify Cognee MCP is running**
```bash
docker compose ps cognee-mcp
# Should show: "Up" and "Healthy"

# If not running:
docker compose up -d cognee-mcp
```

**2.3 Restart Open WebUI**
```bash
docker compose restart open-webui

# Wait for startup
docker compose logs -f open-webui | grep "Application startup"
# Press Ctrl+C
```

**2.4 Verify Cognee MCP is accessible**
```bash
# Test SSE endpoint
curl -N http://localhost:8000/sse 2>&1 | head -3
# Should see "data:" output
```

**2.5 Test Memory Feature**
```
Conversation 1:
  1. Open http://localhost:3000
  2. Chat: "I'm Alice and I work as a software engineer"
  3. LLM responds
  
(Leave Open WebUI open for 2-3 minutes)

Conversation 2 (New Chat):
  1. Click "+ New Chat"
  2. Ask: "What's my job?"
  3. Check if LLM answers: "You're a software engineer"
     (from Cognee memory, not in current conversation)
```

### Success Criteria
```
✅ Cognee MCP connects without errors
✅ System recalls information across conversations
✅ "Remember" functionality visible/available
✅ No errors in docker logs
```

---

## ✅ TASK 3: Document Q&A (RAG) (90 minutes)

### What We're Doing
Enabling file upload + search so endusers can ask questions about PDFs

### Steps

**3.1 Update docker-compose.yml (add RAG configuration)**
```yaml
# In open-webui environment, add:
    - ENABLE_RAG=true
    - RAG_EMBEDDING_ENGINE=cognitif
    - RAG_EMBEDDING_MODEL=text-embedding-3-small
    - RAG_DOCUMENT_CHUNK_SIZE=500
    - RAG_DOCUMENT_OVERLAP=100
```

**3.2 Verify Cognee is running (needed for embeddings)**
```bash
docker compose ps cognee-mcp
# Should show: "Up" and "Healthy"
```

**3.3 Restart Open WebUI**
```bash
docker compose restart open-webui
docker compose logs -f open-webui | grep "Application startup"
# Press Ctrl+C
```

**3.4 Test Document Q&A**
```
1. Find a small PDF (< 5MB, < 10 pages)
   Example: Any research paper, whitepaper, or product docs

2. Open http://localhost:3000
3. Upload PDF:
   - Look for "+" button or "Upload" in chat
   - Click and select your PDF
   - Wait for upload to complete

4. Ask question:
   - Type: "Summarize this document"
   - Or: "What's the main finding?"
   - Or: "What's mentioned about X?"

5. Check result:
   - LLM should reference the document
   - Should cite specific sections
   - Should NOT say "I don't know" or "No document found"
```

### Expected Behavior
```
Good Response:
  "Based on the document, the main finding is..."
  "As mentioned on page 3, the process involves..."

Bad Response (means something's broken):
  "I don't have access to documents"
  "No document provided"
  "I can't see the file"
```

### Success Criteria
```
✅ File upload button visible
✅ Can upload PDF without errors
✅ Q&A uses document content
✅ Results reference source material
✅ No "I don't have access" errors
```

### Troubleshooting (If RAG Not Working)
```bash
# Check if embedding model is working
docker compose logs cognee-mcp | grep -i "embed"

# Test Cognee API directly
curl -X POST http://localhost:8000/datasets/alice/add_raw_data \
  -H "Content-Type: application/json" \
  -d '{"data":"test text"}'

# If that fails, Cognee embedding backend has issue
# Solution: Ensure LiteLLM is routing embeddings correctly
docker compose logs litellm | grep -i "text-embed"
```

---

## ✅ TASK 4: Verify Everything (Optional, 30 min)

### Run Full Feature Test
```bash
# 1. Web Search Test
#    Ask: "What's the latest in AI?" → should search web

# 2. Memory Test
#    Say: "Remember: I like Python"
#    Later ask: "What programming language do I like?"
#    Should answer: "Python"

# 3. Document Test
#    Upload a PDF
#    Ask questions about it
#    Should cite the document

# 4. Model Selection Test
#    Change model to "eco" → should be fast
#    Change model to "heavy" → should be slow but accurate
```

### Logs Check
```bash
# Everything should be clean (no ERROR, no CRITICAL)
docker compose logs --tail=100 | grep -i "error\|critical\|exception"
# If output is empty ✅ = good
# If output has lines ❌ = investigate

# Check specific services
docker compose logs open-webui | tail -20
docker compose logs cognee-mcp | tail -20
docker compose logs mcp-searxng | tail -20
docker compose logs litellm | tail -20
```

---

## 🚨 If Something Goes Wrong

### symptom: "Web Search not appearing"
```
1. Check MCP_SERVERS was added correctly:
   docker compose config | grep MCP_SERVERS

2. Check mcp-searxng is running:
   docker compose ps mcp-searxng
   
3. Check SSE endpoint:
   curl -N http://localhost:8082/sse

4. Restart:
   docker compose restart open-webui
   # Wait 10 seconds
```

### Symptom: "Memory not working"
```
1. Check Cognee is running:
   docker compose ps cognee-mcp
   
2. Check both MCP services in MCP_SERVERS:
   docker compose config | grep MCP_SERVERS
   
3. Verify SSE endpoints:
   curl -N http://localhost:8000/sse
   curl -N http://localhost:8082/sse

4. Restart:
   docker compose restart open-webui
```

### symptom: "Document upload fails"
```
1. Check file size (< 50MB)
2. Check file format (PDF, TXT, DOCX only)
3. Check Cognee is running:
   docker compose ps cognee-mcp

4. Check embedding model:
   docker compose logs litellm | grep "text-embed"

5. Restart:
   docker compose restart open-webui cognee-mcp litellm
```

### If Still Broken: Get Detailed Logs
```bash
# Capture 100 lines of logs for each service
docker compose logs --tail=100 open-webui > logs_webui.txt
docker compose logs --tail=100 cognee-mcp > logs_cognee.txt
docker compose logs --tail=100 mcp-searxng > logs_searxng.txt
docker compose logs --tail=100 litellm > logs_litellm.txt

# Share these files with team for debugging
cat logs_webui.txt | grep -i "error\|exception" | head -10
```

---

## ✅ Completion Checklist

```
Timeline Target: 3 Hours

Task 1: Web Search      [ ] 30 min
  ✅ MCP_SERVERS added
  ✅ SearXNG env vars added
  ✅ Web search button visible
  ✅ Test search works

Task 2: Memory          [ ] 60 min
  ✅ Cognee added to MCP_SERVERS
  ✅ Memory functions visible
  ✅ Cross-conversation recall works
  ✅ No "I don't know you" between chats

Task 3: Document Q&A    [ ] 90 min
  ✅ RAG env vars added
  ✅ Upload button visible
  ✅ Can upload PDF
  ✅ Q&A works on document
  ✅ Results cite document

Overall Validation      [ ] Optional 30 min
  ✅ All features visible in Open WebUI
  ✅ No ERROR in any docker logs
  ✅ All services healthy
  ✅ Cross-feature interaction works
  
DONE! ✅
```

---

## 📊 What Changed

### Before This Work
```
❌ Web search available but hidden
❌ Memory system built but disconnected
❌ Document Q&A broken
❌ Enduser sees only chat interface
```

### After This Work
```
✅ Web search visible + working
✅ Memory visible + working
✅ Document Q&A visible + working
✅ Enduser can use all features
```

---

## 🎯 For Endusers (After This Work)

**Tell them:**
```
"You now have:"
✅ Chat with AI (local, fast)
✅ Web search (for current info)
✅ Memory (system remembers you)
✅ Document Q&A (ask questions about files)

"Try this:"
1. Ask a question about today's news (uses web search)
2. Tell the system about yourself
3. Ask it to recall (it will remember)
4. Upload a PDF and ask questions about it
```

---

## 📚 If You Need Help

**Docs:**
- `/docs/1_tutorials/Enduser_Feature_Map.md` - What features exist
- `/docs/3_reference/ENDUSER_FEATURE_BLOCKERS.md` - What's broken & how to fix it
- `/docs/2_how-to/deploy/Open_WebUI_Deployment.md` - Full setup guide

**Community:**
- GitHub Issues: Use tags `[open-webui]` `[mcp]` 
- Discussions: Feature requests & questions

---

**Estimated Completion:** 3 hours  
**Difficulty:** Easy (config only, no coding)  
**Impact:** 100% feature visibility for endusers  
**Status:** Ready to implement today ✅
