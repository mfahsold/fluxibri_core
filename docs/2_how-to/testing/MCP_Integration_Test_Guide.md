---
title: "MCP Integration Test Guide - Open WebUI + Cognee + SearXNG"
summary: "Quick verification that all MCP servers are connected and working"
updated: 2026-03-06
est_time: "10 minutes"
---

# MCP Integration Test Guide

**Goal:** Verify that Open WebUI can access both Cognee and SearXNG MCP servers  
**Status:** ✅ Configuration deployed (2026-03-06)  
**Services:** Open WebUI + Cognee MCP + SearXNG MCP

---

## ✅ Configuration Status

### What Was Configured (2026-03-06)

```yaml
# deploy/compose/docker-compose.yml - open-webui service
environment:
  # Web Search Enabled
  ENABLE_RAG_WEB_SEARCH: "true"
  RAG_WEB_SEARCH_ENGINE: "searxng"
  SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>"
  
  # MCP Servers (2 servers connected)
  MCP_SERVERS: '{
    "cognee": {
      "url": "http://cognee-mcp-user-proxy:8010/sse"
    },
    "searxng-mcp": {
      "url": "http://mcp-searxng:8082/sse"
    }
  }'
```

**Services:**
- ✅ Open WebUI: Port 3000 (healthy)
- ✅ Cognee MCP: Port 8010/sse (via user-context proxy)
- ✅ SearXNG MCP: Port 8082/sse (direct connection)
- ✅ LiteLLM: Port 4000 (model routing)

---

## 🧪 Test 1: Verify Open WebUI is Running

```bash
# Check container status
docker compose ps open-webui
# Should show: "Up" and "(healthy)"

# Test HTTP endpoint
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3000/
# Should return: 200

# Check logs for errors
docker compose logs open-webui --tail 20 | grep -v "ollama-disabled"
# Should NOT see ERROR or CRITICAL (Ollama errors are expected)
```

**Expected:** Open WebUI responds on port 3000 without errors

---

## 🧪 Test 2: Verify MCP Servers Are Accessible

### 2.1 Check Cognee MCP
```bash
# Test SSE endpoint
curl -N http://localhost:8010/sse 2>&1 | head -3
# Should see: "data:" output (SSE stream)

# Check if container is running
docker compose ps cognee-mcp-user-proxy
# Should show: "Up"
```

### 2.2 Check SearXNG MCP
```bash
# Test SSE endpoint
curl -N http://localhost:8082/sse 2>&1 | head -3
# Should see: "data:" output (SSE stream)

# Check if container is running
docker compose ps mcp-searxng
# Should show: "Up" and "(healthy)"
```

**Expected:** Both MCP servers respond via SSE

---

## 🧪 Test 3: Open WebUI MCP Discovery

### Via Browser (Manual Test)

1. **Open browser:** http://localhost:3000

2. **Login/Signup:**
   - First user becomes admin
   - Create account if needed

3. **Check Settings → Functions:**
   - Should see MCP-discovered functions
   - Look for: "cognee", "searxng-mcp"

4. **Check for Web Search Toggle:**
   - Start a new chat
   - Look for "Web Search" button/toggle
   - Enable it

### Via Logs (Automated Check)

```bash
# Check if Open WebUI discovered MCP servers
docker compose logs open-webui 2>&1 | grep -i "mcp\|function"
# Should show MCP server initialization

# Check if web search engine is configured
docker compose exec open-webui env | grep SEARCH
# Should show:
#   ENABLE_RAG_WEB_SEARCH=true
#   RAG_WEB_SEARCH_ENGINE=searxng
#   SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>
```

**Expected:** Open WebUI discovers MCP functions

---

## 🧪 Test 4: End-to-End Web Search

### Manual Test (via Open WebUI)

1. Open http://localhost:3000
2. Start new chat
3. Enable "Web Search" (if toggle is visible)
4. Ask: **"What are the latest AI developments in 2026?"**
5. Check response:
   - Should include recent information
   - Should NOT say "I don't have access to current information"

### Fallback Test (if UI toggle missing)

```bash
# Test SearXNG directly
curl "http://localhost:8888/search?q=kubernetes+best+practices+2026&format=json" | jq '.results[0:3]'
# Should return: Array of search results
```

**Expected:** Web search returns current results

---

## 🧪 Test 5: Memory/Recall (Cognee)

### Manual Test

1. **Conversation 1:**
   - Say: "I'm Alice and I work as a software engineer"
   - LLM acknowledges

2. **Wait 30 seconds**

3. **Conversation 2 (New Chat):**
   - Click "+ New Chat"
   - Ask: "What's my job?"
   - Should answer: "You're a software engineer" (from Cognee memory)

### Fallback Test (if not working)

```bash
# Test Cognee API directly
curl -X POST http://localhost:8000/datasets/default/add_raw_data \
  -H "Content-Type: application/json" \
  -d '{"data": "Alice is a software engineer"}'

# Then search
curl -X POST http://localhost:8000/datasets/default/search \
  -H "Content-Type: application/json" \
  -d '{"query": "What is Alice job?"}'
# Should return: Reference to "software engineer"
```

**Expected:** System recalls information across conversations

---

## ❌ Known Issues & Workarounds

### Issue 1: "Web search not working"
**Symptom:** No toggle in UI, or web search disabled  
**Fix:**
```bash
# Verify env vars are set
docker compose config | grep -A5 "MCP_SERVERS"
# Should show both cognee and searxng-mcp

# Restart Open WebUI
docker compose restart open-webui
```

### Issue 2: "Cognee memory not working"
**Symptom:** System doesn't remember across chats  
**Fix:**
```bash
# Check if cognee-mcp-user-proxy is running
docker compose ps cognee-mcp-user-proxy

# Check logs
docker compose logs cognee-mcp-user-proxy --tail 20

# Restart stack
docker compose restart open-webui cognee-mcp-user-proxy
```

### Issue 3: "MCP servers not discovered"
**Symptom:** No functions visible in Open WebUI  
**Fix:**
```bash
# Check MCP_SERVERS format (must be valid JSON)
docker compose exec open-webui env | grep MCP_SERVERS

# Restart Open WebUI
docker compose restart open-webui

# Wait 30 seconds for discovery
sleep 30
```

---

## ✅ Success Criteria

**All Tests Passing:**
```
✅ Open WebUI running (port 3000, healthy)
✅ Cognee MCP accessible (port 8010/sse)
✅ SearXNG MCP accessible (port 8082/sse)
✅ Web search returns results
✅ Memory recalls across conversations
✅ No ERROR/CRITICAL in logs (except Ollama disabled)
```

**User Experience:**
```
✅ Enduser can search the web in chat
✅ Enduser's information is remembered
✅ No configuration needed in UI (works out-of-the-box)
```

---

## 📚 Related Documentation

- `/docs/1_tutorials/Enduser_Feature_Map.md` - What features are available
- `/docs/3_reference/ENDUSER_FEATURE_BLOCKERS.md` - Technical fixes for blockers
- `/docs/2_how-to/deploy/3-Hour-Feature-Quickstart.md` - Implementation guide

---

## 🔧 Debugging Commands

```bash
# Full stack status
docker compose ps

# Check all MCP endpoints
curl -N http://localhost:8010/sse 2>&1 | head -3  # Cognee
curl -N http://localhost:8082/sse 2>&1 | head -3  # SearXNG

# Check Open WebUI configuration
docker compose exec open-webui env | grep -E "MCP|SEARCH|RAG"

# View logs (all services)
docker compose logs --tail=50 open-webui
docker compose logs --tail=50 cognee-mcp-user-proxy
docker compose logs --tail=50 mcp-searxng

# Restart problematic service
docker compose restart open-webui
```

---

**Test Duration:** 10 minutes  
**Last Verified:** 2026-03-06  
**Status:** Configuration deployed, ready for testing ✅
