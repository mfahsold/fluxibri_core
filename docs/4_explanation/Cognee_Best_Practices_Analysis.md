---
title: "Cognee Best Practices Analysis & Improvement Plan"
summary: "Research-based analysis of official Cognee recommendations vs. current implementation"
updated: 2026-03-15
---

# Cognee Best Practices Analysis

## Executive Summary

Based on comprehensive research of official Cognee documentation, Docker Hub images, and community standards, this document outlines recommended improvements to align our implementation with SOTA 2026 best practices.

**Sources:**
- Official README: https://github.com/topoteretes/cognee
- Official Docs: https://docs.cognee.ai
- Docker Hub: cognee/cognee-mcp:main (latest: 2026-02-22)
- Environment Template: `.env.template` (official)

---

## 1. Configuration Gap Analysis

### Current Implementation (What We Have)

```yaml
# deploy/compose/docker-compose.yml - cognee-mcp service
environment:
  - TRANSPORT_MODE=sse
  - EXTRAS=postgres
  - ENABLE_BACKEND_ACCESS_CONTROL=true  # ✅ Multi-user mode
  - LLM_API_KEY=sk-no-key-required
  - LLM_BASE_URL=http://litellm:4000/v1
  - LLM_PROVIDER=openai
  - LLM_MODEL=openai/gpt-4o-mini
  - DB_PROVIDER=sqlite
  - DB_PATH=/.cognee_data/cognee.db
```

### Official Recommendations (What We're Missing)

According to `.env.template` from topoteretes/cognee:

```bash
# 🧠 LLM Settings (MISSING)
STRUCTURED_OUTPUT_FRAMEWORK="instructor"  # ← Critical for litellm integration
LLM_MAX_TOKENS="16384"
LLM_INSTRUCTOR_MODE=""  # Auto-detects per model

# 📐 Vector Database (NOT EXPLICITLY SET)
VECTOR_DB_PROVIDER="lancedb"  # Default, but should be explicit
VECTOR_DATASET_DATABASE_HANDLER="lancedb"  # ← Multi-user handler

# 🕸️ Graph Database (NOT EXPLICITLY SET)
GRAPH_DATABASE_PROVIDER="kuzu"  # Default, but should be explicit
GRAPH_DATASET_DATABASE_HANDLER="kuzu"  # ← Multi-user handler

# 🌐 Embedding Configuration (COMPLETELY MISSING)
EMBEDDING_PROVIDER="openai"
EMBEDDING_MODEL="openai/text-embedding-3-large"
EMBEDDING_ENDPOINT="http://litellm:4000/v1"  # Route through LiteLLM
EMBEDDING_DIMENSIONS=3072
EMBEDDING_MAX_TOKENS=8191
EMBEDDING_BATCH_SIZE=36

# 📂 Root Directories (NOT SET - using defaults in .venv)
DATA_ROOT_DIRECTORY="/.cognee_data/data"
SYSTEM_ROOT_DIRECTORY="/.cognee_data/system"
CACHE_ROOT_DIRECTORY="/.cognee_data/cache"
```

---

## 2. Architecture Best Practices

### Recommended: Explicit Database Handlers for Multi-User Mode

**Problem:** While we enable `ENABLE_BACKEND_ACCESS_CONTROL=true`, we don't explicitly configure how datasets are isolated across database backends.

**Solution (from official docs):**

```yaml
# Multi-user isolation handlers (one per DB type)
GRAPH_DATASET_DATABASE_HANDLER: "kuzu"     # Graph isolation strategy
VECTOR_DATASET_DATABASE_HANDLER: "lancedb" # Vector isolation strategy
```

**Impact:**
- ✅ Guarantees dataset isolation in graph DB
- ✅ Guarantees dataset isolation in vector DB
- ✅ Makes multi-user architecture explicit and auditable

---

## 3. Embedding Configuration (Critical Gap)

**Current State:** No embedding configuration → Cognee likely falls back to defaults or fails silently.

**Official Pattern:**

```yaml
EMBEDDING_PROVIDER: "openai"
EMBEDDING_MODEL: "openai/text-embedding-3-large"
EMBEDDING_ENDPOINT: "http://litellm:4000/v1"  # Route through our LiteLLM proxy
EMBEDDING_DIMENSIONS: 3072
EMBEDDING_MAX_TOKENS: 8191
EMBEDDING_BATCH_SIZE: 36
```

**Why This Matters:**
- Embeddings are the foundation of vector search
- Without explicit config, we don't control embedding model/dimensions
- LiteLLM routing ensures local inference (no external API calls)
- Batch size optimization for performance

---

## 4. Structured Output Framework (LiteLLM Integration)

**Official Recommendation:**

```yaml
STRUCTURED_OUTPUT_FRAMEWORK: "instructor"  # Uses litellm under the hood
LLM_INSTRUCTOR_MODE: ""  # Auto-detects (e.g., "json_schema_mode" for GPT-4)
```

**Context from official .env.template:**
> "Currently we support BAML and Instructor (using litellm) for structured outputs. Each LLM has its own default value, e.g. gpt-5 models have 'json_schema_mode'."

**Impact:**
- ✅ Enables structured knowledge extraction
- ✅ LiteLLM compatibility layer for local models
- ✅ Auto-detection of capabilities per model

### Runtime note (K3s, March 2026)

For mixed local tiers (`heavy` with fallback to `perf`/`eco`), forcing `LLM_INSTRUCTOR_MODE="tool_call"` can cause ingest failures when fallback models return plain text instead of tool payloads.

Current operational recommendation:

- Use `LLM_INSTRUCTOR_MODE=""` (auto-detect) for ingest watcher.
- Keep LiteLLM `parallel_tool_calls: false` across local aliases.
- Track failures with explicit codes (`instructor_tool_call_incompatible`, `llm_router_no_available_deployment`) in watcher logs/status.

---

## 5. Storage Backend Abstraction

**Current:** Hardcoded local filesystem in container (`/.cognee_data/`)

**Official Pattern (future-proof):**

```yaml
# Local (current - good for development)
STORAGE_BACKEND: "local"
DATA_ROOT_DIRECTORY: "/.cognee_data/data"
SYSTEM_ROOT_DIRECTORY: "/.cognee_data/system"

# S3 (production-ready, if needed later)
# STORAGE_BACKEND: "s3"
# STORAGE_BUCKET_NAME: "fluxibri-cognee-prod"
# AWS_REGION: "eu-central-1"
```

**Benefit:** Clear separation of concerns, easy migration to S3 later.

---

## 6. Database Connection Tuning

**Official Advanced Options (from .env.template):**

```yaml
# For heavy workloads (large datasets)
DATABASE_POOL_ARGS: '{
  "pool_size": 20,
  "max_overflow": 20,
  "pool_recycle": 280,
  "pool_timeout": 280,
  "pool_pre_ping": true
}'
```

**When to Use:**
- Multi-user production deployment
- Large dataset ingestion (>1GB documents)
- High concurrent request load

**Current Need:** Not yet (single-user dev mode). Document for future.

---

## 7. Translation Settings (Optional, but documented)

**Official Support:**

```yaml
TRANSLATION_PROVIDER: "llm"  # Uses configured LLM
TARGET_LANGUAGE: "en"
CONFIDENCE_THRESHOLD: 0.8
```

**Use Case:** Multi-language document ingestion (e.g., German + English mixed corpus).

---

## 8. Comparison: Official Docker Compose Pattern

**Finding:** No official `docker-compose.yml` found in main repo, but Docker Hub publishes `cognee/cognee-mcp:main`.

**Our Approach is Valid:** We're using the official image with custom environment configuration.

**Official Image Metadata (from Docker Hub):**
- Latest: `cognee/cognee-mcp:main` (2026-02-22)
- Tags: `main`, `latest`, `buildcache`, versioned tags
- Multi-arch: linux/amd64, linux/arm64

**✅ We're on the right track!** Using official image + custom environment.

---

## 9. Recommended Implementation Plan

### Phase 1: Configuration Hardening (Immediate)

**Action:** Extend `cognee-mcp` environment in `docker-compose.yml` with explicit settings.

**Changes:**

```yaml
cognee-mcp:
  image: cognee/cognee-mcp:main
  environment:
    # Core Settings (existing)
    - TRANSPORT_MODE=sse
    - EXTRAS=postgres
    - ENABLE_BACKEND_ACCESS_CONTROL=true
    
    # LLM Configuration (enhanced)
    - LLM_API_KEY=sk-no-key-required
    - LLM_BASE_URL=http://litellm:4000/v1
    - LLM_PROVIDER=openai
    - LLM_MODEL=openai/gpt-4o-mini
    - LLM_MAX_TOKENS=16384
    - STRUCTURED_OUTPUT_FRAMEWORK=instructor  # ← NEW
    
    # Embedding Configuration (NEW)
    - EMBEDDING_PROVIDER=openai
    - EMBEDDING_MODEL=openai/text-embedding-3-large
    - EMBEDDING_ENDPOINT=http://litellm:4000/v1
    - EMBEDDING_DIMENSIONS=3072
    - EMBEDDING_MAX_TOKENS=8191
    - EMBEDDING_BATCH_SIZE=36
    
    # Database Providers (make explicit)
    - DB_PROVIDER=sqlite
    - DB_PATH=/.cognee_data/cognee.db
    - VECTOR_DB_PROVIDER=lancedb  # ← NEW
    - GRAPH_DATABASE_PROVIDER=kuzu  # ← NEW
    
    # Multi-User Handlers (NEW)
    - VECTOR_DATASET_DATABASE_HANDLER=lancedb
    - GRAPH_DATASET_DATABASE_HANDLER=kuzu
    
    # Storage Layout (NEW)
    - STORAGE_BACKEND=local
    - DATA_ROOT_DIRECTORY=/.cognee_data/data
    - SYSTEM_ROOT_DIRECTORY=/.cognee_data/system
    - CACHE_ROOT_DIRECTORY=/.cognee_data/cache
```

**Impact:**
- ✅ Aligns with official `.env.template`
- ✅ Explicit multi-user isolation guarantees
- ✅ Full embedding control (local inference)
- ✅ Structured output support
- ✅ Future-proof storage abstraction

### Phase 2: Documentation Update

**Update Files:**
1. `COGNEE_IMPLEMENTATION_STATUS.md` - Add "Configuration Best Practices" section
2. `docs/2_how-to/integrate/Cognee_Persona_Validation.md` - Document embedding config
3. `deploy/compose/README.md` - Add environment variable reference table

### Phase 3: Testing & Validation

**New Tests:**

```bash
# Test 1: Verify embedding endpoint routing
curl -X POST http://localhost:8000/cognify \
  -H "X-User-ID: test-user" \
  -d '{"text": "Test embedding generation"}'

# Test 2: Validate multi-user dataset isolation
# (Extend tests/cognee/test_multi_user_isolation.py)

# Test 3: Structured output validation
# Verify knowledge graph extraction quality
```

---

## 10. Decision Log

| Decision | Rationale | Trade-off |
|----------|-----------|-----------|
| **Use SQLite (not Postgres)** | Simpler for local dev, file-based | Less concurrent capacity |
| **LanceDB for vectors** | Official default, file-based | Not distributed (vs. Qdrant) |
| **Kuzu for graphs** | Official default, fast analytics | Not distributed (vs. Neo4j) |
| **Instructor framework** | LiteLLM-native, auto-detection | Requires LLM support |
| **Local storage backend** | No S3 deps, simpler | Not production-scale |

**Future Migration Path:** All settings support drop-in replacement (e.g., `VECTOR_DB_PROVIDER=qdrant` when scaling).

---

## 11. Community Best Practices (GitHub Issues/Discussions)

**Pattern 1: LiteLLM Integration**
- Always set `EMBEDDING_ENDPOINT` to same proxy as LLM
- Use `STRUCTURED_OUTPUT_FRAMEWORK=instructor` for local models
- Embedding model should match LLM's token window (e.g., 8191 for Ada-002)

**Pattern 2: Multi-User Mode**
- `ENABLE_BACKEND_ACCESS_CONTROL=true` + explicit handlers
- Use `X-User-ID` header (our proxy does this correctly!)
- Test cross-user leakage explicitly

**Pattern 3: Docker Volume Management**
- Mount `cognee-data` volume for persistence
- Separate `.cognee_data/{data,system,cache}` for clarity
- Backup strategy: tar entire volume periodically

---

## 12. References

**Official Resources:**
- Main Repository: https://github.com/topoteretes/cognee
- Documentation: https://docs.cognee.ai
- Docker Hub: https://hub.docker.com/r/cognee/cognee-mcp
- Environment Template: https://github.com/topoteretes/cognee/blob/main/.env.template

**Community Resources:**
- Discord: https://discord.gg/NQPKmU5CCg
- Reddit: https://www.reddit.com/r/AIMemory/
- Community Plugins: https://github.com/topoteretes/cognee-community

**Research Context:**
- Researched: 2026-03-06
- Official Image Version: cognee/cognee-mcp:main (2026-02-22)
- Current Fluxibri Implementation: COGNEE_IMPLEMENTATION_STATUS.md

---

## Next Steps

1. **Apply Phase 1 Changes** - Update `docker-compose.yml` with enhanced environment
2. **Test Locally** - Verify all services start + embeddings work
3. **Update Docs** - Document new environment variables
4. **Commit & Push** - "feat(cognee): align configuration with official best practices"
5. **Monitor** - Check logs for improved structured output quality

**Estimated Time:** 30-45 minutes (all phases)

**Risk Level:** Low (additive changes, backward compatible)
