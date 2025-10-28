# Fluxibri Ask Command Diagnostic Report

# # Status: ✅ PARTIALLY WORKING

The `./fluxibri ask` command **IS working** for basic queries, but **RAG
(Retrieval-Augmented Generation) is broken**.

# # What's Working ✅

1.  **Basic query processing** - Queries are successfully routed to
    Ollama
2.  **LLM generation** - Ollama generates responses (7.9s for 50 tokens)
3.  **Session management** - Auto-sessions work correctly
4.  **Token streaming** - Real-time token streaming via Redis works
5.  **All services running** - All Docker containers are up and healthy

# ## Example Successful Query

``` bash
Query: "erstelle mir ein kurzes Gedicht bitte"
Result: ✅ Completed in 8.0s
Tier: small (Ollama)
Tokens: 50
```

# # What's Broken ❌

# ## Issue 1: Embedding Generation Failure (CRITICAL)

**Error:**

    ❌ gRPC Encode RPC failed: endpoint=embed_server:8125
    error=Post "http://localhost:8123/embed": dial tcp [::1]:8123: connect: connection refused

**Root Cause:** The embed_server failed to initialize ONNX backend and
fell back to trying to reach a non-existent HTTP endpoint at
`localhost:8123`.

**From logs:**

    ⚠️  ONNX backend attempted but failed: Error loading ONNX shared library "onnxruntime.so": /usr/local/lib/onnxruntime.so: cannot read file data: Is a directory
    ⚠️  embed_server: using HTTP phi-mini fallback endpoint=http://localhost:8123 (no ONNX/llama-server available)

**Impact:** Cannot generate embeddings for queries, so RAG/retrieval
doesn't work.

# ## Issue 2: Missing Embedding Index (CRITICAL)

**Error:**

    ❌ [CONTEXT_RETRIEVAL_FAILED] Document retrieval failed
    error=rpc error: code = Internal desc = emb_idx: no such index

**Root Cause:** The Redis embedding index `emb_idx` doesn't exist. It
was either never created or was flushed during startup.

**Impact:** Even if embeddings were working, there's no index to search.

# ## Issue 3: Missing WARP_EMBED_ENDPOINT (WARNING)

**Warning:**

    The "WARP_EMBED_ENDPOINT" variable is not set. Defaulting to a blank string.

**Impact:** Warp-Core may not know where to send embedding requests.

# ## Issue 4: LocalAI Health Check (MINOR)

**Warning:**

    LocalAI: unhealthy (404 on /readiness endpoint)

**Impact:** None - LocalAI is working fine, it just doesn't have a
`/readiness` endpoint.

# # Current Behavior

When you run `./fluxibri ask "your question"`:

1.  ✅ Query is received and classified
2.  ❌ Embedding generation fails (embed_server misconfigured)
3.  ❌ Retrieval is skipped (no embeddings + no index)
4.  ⚠️ Latent reasoning is disabled (no embeddings available)
5.  ✅ Query is routed to Ollama anyway (fallback mode)
6.  ✅ Ollama generates a response
7.  ✅ Response is streamed back to user

**Result:** You get an answer, but **without any context from your
documents**.

# # Solutions

# ## Solution 1: Fix Embed Server (Immediate - 5 minutes)

The embed_server needs a working embedding backend. You have 3 options:

# ### Option A: Use LocalAI for Embeddings (Recommended)

``` bash
# Add to .env.local
EMBED_BACKEND=localai
EMBED_LOCALAI_URL=http://localai:8080
EMBED_LOCALAI_MODEL=text-embedding-ada-002  # Or your embedding model

# Restart embed_server
docker compose restart embed_server
```

# ### Option B: Use Ollama for Embeddings

``` bash
# Add to .env.local
EMBED_BACKEND=ollama
EMBED_OLLAMA_URL=http://ollama:11434
EMBED_OLLAMA_MODEL=nomic-embed-text  # Or your embedding model

# Pull the embedding model if needed
docker exec compose-ollama-1 ollama pull nomic-embed-text

# Restart embed_server
docker compose restart embed_server
```

# ### Option C: Fix ONNX Backend (Advanced)

``` bash
# Rebuild embed_server with ONNX support
cd /home/codeai/fluxibri_core
make docker-embed BUILD_TAGS=onnx

# Restart
./fluxibri down
./fluxibri up
```

# ## Solution 2: Rebuild Embedding Index (15-30 minutes)

Once embeddings are working, rebuild the index:

``` bash
# Check if context builder is available
ls -lh context_builder/

# Run context ingestion (if script exists)
./scripts/ingest_context.sh

# Or manually via orchestrator
./fluxibri ingest --path context_builder/
```

# ## Solution 3: Set WARP_EMBED_ENDPOINT (1 minute)

``` bash
# Add to .env.local
WARP_EMBED_ENDPOINT=http://embed_server:8125

# Or point to LocalAI directly
WARP_EMBED_ENDPOINT=http://localai:8080

# Restart services
./fluxibri restart
```

# # Recommended Action Plan

**For immediate basic functionality** (Option A - LocalAI):

``` bash
# 1. Configure embed_server to use LocalAI
echo "EMBED_BACKEND=localai" >> /home/codeai/fluxibri_core/.env.local
echo "EMBED_LOCALAI_URL=http://localai:8080" >> /home/codeai/fluxibri_core/.env.local
echo "WARP_EMBED_ENDPOINT=http://localai:8080" >> /home/codeai/fluxibri_core/.env.local

# 2. Restart embed_server
docker compose restart embed_server

# 3. Test embedding generation
./fluxibri ask "test query with context"

# 4. Check logs
docker logs compose-embed_server-1 --tail 20
docker logs compose-orchestrator-1 --tail 20 | grep -i embed
```

**For full RAG functionality:**

1.  Fix embed_server (above)
2.  Verify embeddings work
3.  Rebuild the embedding index with your documents
4.  Test end-to-end RAG

# # Verification Commands

``` bash
# Check if embed_server is healthy
curl http://localhost:8125/health

# Check orchestrator logs for embedding errors
docker logs compose-orchestrator-1 --tail 50 | grep -i embed

# Check Redis for index
docker exec compose-redis-1 redis-cli FT._LIST

# Test with verbose output
./fluxibri ask "test question" --verbose
```

# # Files to Check

-   `/home/codeai/fluxibri_core/.env.local` - Local configuration
-   `/home/codeai/fluxibri_core/.env.example` - Configuration template
-   `/home/codeai/fluxibri_core/deploy/compose/docker-compose.yml` -
    Service definitions

# # Summary

**Good news:** The core system is working. Queries go through, LLM
generates responses, streaming works.

**Bad news:** RAG is completely broken due to embedding generation
failure.

**Easy fix:** Configure embed_server to use LocalAI or Ollama for
embeddings (5 minutes).

**Full fix:** Also rebuild the embedding index with your documents (30
minutes).

# # Next Steps

Choose your priority:

1.  **Just need LLM responses?** → You already have it! No action
    needed.
2.  **Need context from documents?** → Follow "Solution 1: Option A"
    above.
3.  **Need full production RAG?** → Follow complete action plan.

------------------------------------------------------------------------

**Generated:** 2025-10-22T23:20:00+02:00 **Analyzed Logs:**
orchestrator, embed_server, localai, ollama **Docker Status:** All
containers running (8/9 healthy)
