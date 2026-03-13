---
title: "Cognee Environment Variables Reference"
summary: "Complete reference for all Cognee configuration options aligned with official best practices"
updated: 2026-03-13
---

# Cognee Environment Variables Reference

This document provides a complete reference for configuring Cognee in the Fluxibri stack, aligned with official recommendations from [topoteretes/cognee](https://github.com/topoteretes/cognee).

## Quick Reference Table

| Category | Variable | Current Value | Purpose |
|----------|----------|---------------|---------|
| **Transport** | `TRANSPORT_MODE` | `sse` | Server-Sent Events for MCP |
| **Multi-User** | `ENABLE_BACKEND_ACCESS_CONTROL` | `true` | Dataset-level isolation |
| **LLM** | `LLM_PROVIDER` | `openai` | Via LiteLLM proxy |
| **LLM** | `LLM_MODEL` | `heavy` (runtime → `openai/heavy`) | Routed via LiteLLM alias normalization |
| **LLM** | `LLM_BASE_URL` | `http://litellm:4000/v1` | Local inference |
| **LLM** | `LLM_MAX_TOKENS` | `16384` | Token window |
| **LLM** | `STRUCTURED_OUTPUT_FRAMEWORK` | `instructor` | LiteLLM-native extraction |
| **Embedding** | `EMBEDDING_PROVIDER` | `openai` | Via LiteLLM |
| **Embedding** | `EMBEDDING_MODEL` | `text-embedding-3-small` | 1024 dimensions |
| **Embedding** | `EMBEDDING_ENDPOINT` | `http://litellm:4000/v1` | Local routing |
| **Embedding** | `EMBEDDING_DIMENSIONS` | `1024` | Vector size |
| **Embedding** | `EMBEDDING_BATCH_SIZE` | `36` | Batch optimization |
| **Vector DB** | `VECTOR_DB_PROVIDER` | `lancedb` | File-based vector store |
| **Vector DB** | `VECTOR_DATASET_DATABASE_HANDLER` | `lancedb` | Multi-user isolation |
| **Graph DB** | `GRAPH_DATABASE_PROVIDER` | `kuzu` | Analytics-optimized graph |
| **Graph DB** | `GRAPH_DATASET_DATABASE_HANDLER` | `kuzu` | Multi-user isolation |
| **Relational DB** | `DB_PROVIDER` | `sqlite` | Metadata storage |
| **Storage** | `STORAGE_BACKEND` | `local` | Filesystem backend |
| **Storage** | `DATA_ROOT_DIRECTORY` | `/.cognee_data/data` | User data |
| **Storage** | `SYSTEM_ROOT_DIRECTORY` | `/.cognee_data/system` | System files |
| **Storage** | `CACHE_ROOT_DIRECTORY` | `/.cognee_data/cache` | Temporary cache |

---

## Core Configuration Sections

### 1. Transport & MCP Settings

```yaml
TRANSPORT_MODE: sse  # Server-Sent Events (required for MCP SSE endpoint)
EXTRAS: postgres     # Optional modules (not used with sqlite)
```

**Usage:** Enables the `/sse` endpoint for Model Context Protocol integration.

---

### 2. Multi-User Mode

```yaml
ENABLE_BACKEND_ACCESS_CONTROL: true  # Enforce dataset-level isolation
```

**How It Works:**
1. User ID extracted from `X-User-ID` header (via `cognee-mcp-user-proxy`)
2. Separate datasets created per user in vector/graph databases
3. Cross-user queries are prevented at the database handler level

**Handlers:**
```yaml
VECTOR_DATASET_DATABASE_HANDLER: lancedb  # Isolates vector datasets
GRAPH_DATASET_DATABASE_HANDLER: kuzu      # Isolates graph datasets
```

**See Also:** MCP_User_Context_Integration.md

---

### 3. LLM Configuration

```yaml
# Provider Settings
LLM_PROVIDER: openai               # Compatible with LiteLLM proxy
LLM_BASE_URL: http://litellm:4000/v1  # Local inference endpoint
LLM_API_KEY: sk-no-key-required    # No auth required for local
LLM_MODEL: heavy                   # Alias normalized to openai/heavy at runtime

# Generation Settings
LLM_MAX_TOKENS: 16384              # Maximum output tokens
STRUCTURED_OUTPUT_FRAMEWORK: instructor  # Enables structured extraction
```

**Why `instructor`?**
- LiteLLM-native framework for structured outputs
- Auto-detects JSON schema mode for GPT-4+ models
- Required for knowledge graph extraction

**Model Routing:**
- `eco` / `perf` / `heavy` → Routed to local llama-box tiers via LiteLLM
- `ingest-watcher` normalizes bare aliases to provider-qualified IDs (`openai/<alias>`) for reliable LiteLLM provider resolution
- No external API calls (fully local)

---

### 4. Embedding Configuration

```yaml
# Provider Settings
EMBEDDING_PROVIDER: openai
EMBEDDING_MODEL: text-embedding-3-small
EMBEDDING_ENDPOINT: http://embedding-server.default.svc.cluster.local:8000/v1

# Vector Settings
EMBEDDING_DIMENSIONS: 1024         # text-embedding-3-small dimension
EMBEDDING_MAX_TOKENS: 8191         # Input token limit
EMBEDDING_BATCH_SIZE: 36           # Batch processing optimization
```

**Why This Matters:**
- **Vector search quality:** Higher dimensions = better semantic matching
- **Local inference:** Embedding endpoint routes through LiteLLM
- **Performance:** Batch size optimized for document ingestion

**Dimension Options:**
- `1536` - text-embedding-ada-002 (older, smaller)
- `3072` - text-embedding-3-large (recommended)
- `3072` - text-embedding-3-small (faster, slightly lower quality)

---

### 5. Vector Database

```yaml
VECTOR_DB_PROVIDER: lancedb
VECTOR_DATASET_DATABASE_HANDLER: lancedb
```

**LanceDB Features:**
- File-based (no separate server)
- Columnar storage (Parquet-based)
- Fast ANN (Approximate Nearest Neighbor) search
- Multi-user capable via dataset isolation

**Alternative Providers (future):**
- `pgvector` - Postgres extension (requires DB setup)
- `qdrant` - Distributed vector search (requires Qdrant server)
- `weaviate` - Hybrid search capable (cloud/self-hosted)

---

### 6. Graph Database

```yaml
GRAPH_DATABASE_PROVIDER: kuzu
GRAPH_DATASET_DATABASE_HANDLER: kuzu
```

**Kuzu Features:**
- Embedded graph database (no separate server)
- Optimized for analytics workloads
- Cypher-like query language
- Multi-user dataset isolation

**Alternative Providers (future):**
- `neo4j` - Industry-standard graph DB (requires Neo4j server)
- `falkordb` - Redis-based graph (community plugin)

---

### 7. Relational Database

```yaml
DB_PROVIDER: sqlite
DB_PATH: /.cognee_data/cognee.db
```

**Purpose:** Stores metadata (user datasets, pipeline state, task queues).

**Migration Path:**
```yaml
# For production (multi-user, concurrent access)
DB_PROVIDER: postgres
DB_HOST: postgres
DB_PORT: 5432
DB_NAME: cognee_db
DB_USERNAME: cognee
DB_PASSWORD: <secret>
```

**Connection Pool Tuning (advanced):**
```yaml
DATABASE_POOL_ARGS: '{
  "pool_size": 20,
  "max_overflow": 20,
  "pool_recycle": 280,
  "pool_timeout": 280,
  "pool_pre_ping": true
}'
```

---

### 8. Storage Backend

```yaml
STORAGE_BACKEND: local
DATA_ROOT_DIRECTORY: /.cognee_data/data
SYSTEM_ROOT_DIRECTORY: /.cognee_data/system
CACHE_ROOT_DIRECTORY: /.cognee_data/cache
```

**Directory Structure:**
```
/.cognee_data/
├── cognee.db           # SQLite metadata (if DB_PROVIDER=sqlite)
├── data/               # User datasets (documents, vectors)
├── system/             # System configuration, pipelines
└── cache/              # Temporary processing cache
```

**S3 Backend (future production):**
```yaml
STORAGE_BACKEND: s3
STORAGE_BUCKET_NAME: fluxibri-cognee-prod
AWS_REGION: eu-central-1
AWS_ACCESS_KEY_ID: <key>
AWS_SECRET_ACCESS_KEY: <secret>
```

---

## Advanced Configuration

### Translation Settings (Optional)

```yaml
TRANSLATION_PROVIDER: llm     # Uses configured LLM for translation
TARGET_LANGUAGE: en           # Default output language
CONFIDENCE_THRESHOLD: 0.8     # Language detection threshold
```

**Use Case:** Multi-language document corpus (e.g., German + English mixed).

---

### Ontology Resolver (Experimental)

```yaml
ONTOLOGY_RESOLVER: rdflib     # RDF-based ontology mapping
MATCHING_STRATEGY: fuzzy      # 80% similarity threshold
ONTOLOGY_FILE_PATH: /path/to/ontology.owl
```

**Purpose:** Map domain-specific entities to knowledge graph (e.g., medical ontologies).

---

## Environment-Specific Configurations

## Ingestion Stability Semantics

`ingest-watcher` differentiates full graph success from vector-only success:

- **Full success**: Status is `ingested` and graph extraction completed.
- **Vector-only success**: Status is `ingested` with `details.graph_status=failed_vector_only` when `cognee.add()` succeeds but `cognify()` fails on strict `KnowledgeGraph` schema validation.

This keeps semantic/vector retrieval available even when local graph extraction produces transient schema mismatches.

### Development (Current)

```yaml
# Optimized for local testing, single-user
DB_PROVIDER: sqlite
VECTOR_DB_PROVIDER: lancedb
GRAPH_DATABASE_PROVIDER: kuzu
STORAGE_BACKEND: local
EMBEDDING_BATCH_SIZE: 36
```

### Production (Future)

```yaml
# Optimized for multi-user, high availability
DB_PROVIDER: postgres
VECTOR_DB_PROVIDER: pgvector  # Or qdrant for distributed
GRAPH_DATABASE_PROVIDER: neo4j
STORAGE_BACKEND: s3
EMBEDDING_BATCH_SIZE: 100
DATABASE_POOL_ARGS: '{"pool_size": 20, "max_overflow": 20}'
```

---

## Testing Configuration

### Verify Environment

```bash
# Check active configuration
docker exec fluxibri-cognee-mcp env | grep -E "LLM_|EMBEDDING_|DB_|VECTOR_|GRAPH_" | sort

# Expected output includes:
# DB_PROVIDER=sqlite
# EMBEDDING_DIMENSIONS=1024
# EMBEDDING_PROVIDER=openai
# GRAPH_DATABASE_PROVIDER=kuzu
# LLM_MODEL=heavy
# STRUCTURED_OUTPUT_FRAMEWORK=instructor
# VECTOR_DB_PROVIDER=lancedb
```

### Test Embedding Generation

```bash
# Via MCP proxy
curl -X POST http://localhost:8010/cognify \
  -H "X-User-ID: test-user" \
  -H "Content-Type: application/json" \
  -d '{"text": "Test document for embedding"}'

# Should return: {"status": "success", "dataset_id": "test-user_<uuid>"}
```

### Validate Multi-User Isolation

See [tests/cognee/test_multi_user_isolation.py](../../tests/cognee/test_multi_user_isolation.py)

---

## References

**Official Sources:**
- Main Repository: https://github.com/topoteretes/cognee
- Environment Template: [.env.template](https://github.com/topoteretes/cognee/blob/main/.env.template)
- Documentation: https://docs.cognee.ai

**Fluxibri Context:**
- Best Practices Analysis: [Cognee_Best_Practices_Analysis.md](../4_explanation/Cognee_Best_Practices_Analysis.md)
- Implementation Status: COGNEE_IMPLEMENTATION_STATUS.md
- Docker Compose: [deploy/compose/docker-compose.yml](../../deploy/compose/docker-compose.yml)

---

**Last Updated:** 2026-03-13  
**Cognee Version:** cognee/cognee-mcp:main (2026-02-22)
