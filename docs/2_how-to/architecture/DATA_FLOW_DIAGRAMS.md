---
title: "Data Flow Diagrams: OpenWebUI → Open Brain → PostgreSQL"
summary: "Visuelle Darstellung der Datenpfade mit Sequenz-Diagrammen"
updated: 2026-03-05
---

# 📊 Data Flow Diagrams

## Diagramm 1: Chat-Input Flow (Szenario A)

```
User tippt in OpenWebUI:
"Was sind meine Prioritäten?"
         │
         ▼
┌─────────────────────────────────────────┐
│  OpenWebUI (Port 3000)                  │
│  ✅ Healthy                             │
│                                         │
│  • Extracts: user_id, org_id            │
│  • Creates message entry in DB          │
│  • Sends to LiteLLM                     │
└────────────┬────────────────────────────┘
             │
      HTTP POST:
      /v1/chat/completions
      {
        model: "eco",
        messages: [{role: "user", content: "..."}]
      }
             │
             ▼
┌─────────────────────────────────────────┐
│  LiteLLM Proxy (Port 4000)              │
│  ✅ Healthy                             │
│                                         │
│  • Routes: eco → llama-box              │
│  • Injects MCP tools                    │
│  • Logging                              │
└────────────┬────────────────────────────┘
             │
      HTTP POST:
      /v1/chat/completions
      (with tools!)
             │
             ▼
┌─────────────────────────────────────────┐
│  llama-box Server (Port 8080)           │
│  ✅ Healthy                             │
│                                         │
│  • Model: Qwen2.5-0.5B (CPU)            │
│  • Inference                            │
│  • Decides: Call search_knowledge()?    │
│    YES!                                 │
└────────────┬────────────────────────────┘
             │
      JSON-RPC Tool Call:
      {
        tool: "search_knowledge",
        params: {
          query: "Prioritäten?",
          org_id: "acme-corp",
          user_id: "alice_dev"
        }
      }
             │
             ▼
┌─────────────────────────────────────────┐
│  MCP Open Brain (FastMCP, SSE)          │
│  ✅ Running                             │
│                                         │
│  • Receives tool call                   │
│  • Embeds query (1536-dim vector)       │
│  • Constructs SQL with RLS              │
│  • Queries PostgreSQL                   │
└────────────┬────────────────────────────┘
             │
      SQL Query:
      SELECT * FROM open_brain_chunks
      WHERE org_id = 'acme-corp'
        AND (is_public_to_org = TRUE
             OR user_id = 'alice_dev')
        AND (embedding <-> query_vector < 0.5
             OR content_tsvector @@ keywords)
      ORDER BY score DESC
      LIMIT 5
             │
             ▼
┌─────────────────────────────────────────┐
│  PostgreSQL + pgvector (Port 5432)      │
│  ✅ Healthy                             │
│                                         │
│  open_brain_chunks Table:               │
│  ├─ HNSW Index (vector search)          │
│  ├─ GIN Index (keyword search)          │
│  ├─ RLS (org_id, user_id)               │
│  └─ Metadata (JSONB)                    │
│                                         │
│  Returns:                               │
│  [                                      │
│    {doc: "alice_private", score: 0.95}, │
│    {doc: "org_public", score: 0.87}     │
│  ]                                      │
└────────────┬────────────────────────────┘
             │
      Tool Result:
      "Alice's priorities:
       1. FastMCP optimization
       2. RLS implementation
       3. Vector tuning"
             │
             ▼
┌─────────────────────────────────────────┐
│  llama-box (continues inference)        │
│  ✅ Using tool result                   │
│                                         │
│  Generates new response:                │
│  "Based on your notes:                  │
│   1. FastMCP optimization               │
│   2. RLS implementation                 │
│   3. Vector search tuning"              │
└────────────┬────────────────────────────┘
             │
      Response back
             │
             ▼
┌─────────────────────────────────────────┐
│  LiteLLM (forwards response)             │
└────────────┬────────────────────────────┘
             │
             ▼
┌─────────────────────────────────────────┐
│  OpenWebUI                              │
│                                         │
│  • Stores conversation in DB            │
│  • Renders response to user             │
│  • User sees: "Based on your notes..."  │
└─────────────────────────────────────────┘
```

---

## Diagramm 2: RLS-Security Check

```
SZENARIO 1: Alice greift auf ihre Daten zu ✅
────────────────────────────────────────────

  Alice Search:
  org_id = "acme-corp"
  user_id = "alice_dev"
  
  PostgreSQL Filter:
  ├─ Chunk 1: org_id='acme-corp', user_id='system', is_public=TRUE
  │           → INCLUDED ✅ (public to org)
  │
  ├─ Chunk 2: org_id='acme-corp', user_id='alice_dev', is_public=FALSE
  │           → INCLUDED ✅ (Alice's own data)
  │
  └─ Chunk 3: org_id='acme-corp', user_id='bob_sales', is_public=FALSE
              → EXCLUDED ❌ (not Alice, not public)
  
  Result: 2/3 chunks returned


SZENARIO 2: Bob greift auf Alice's Daten zu ❌
────────────────────────────────────────────

  Bob Search:
  org_id = "acme-corp"
  user_id = "bob_sales"
  
  PostgreSQL Filter:
  ├─ Chunk 1: org_id='acme-corp', user_id='system', is_public=TRUE
  │           → INCLUDED ✅ (public to org)
  │
  ├─ Chunk 2: org_id='acme-corp', user_id='alice_dev', is_public=FALSE
  │           → EXCLUDED ❌ (not Bob, not public)
  │
  └─ Chunk 3: org_id='acme-corp', user_id='bob_sales', is_public=FALSE
              → INCLUDED ✅ (Bob's own data)
  
  Result: 2/3 chunks returned (different ones!)
  
  IMPORTANT: Bob can NEVER see Alice's private chunks!
```

---

## Diagramm 3: Document Upload & Ingestion (Szenario B)

```
Alice lädt Datei hoch:
report.pdf (100 pages)
         │
         ▼
┌─────────────────────────────────────────┐
│  OpenWebUI Upload UI                    │
│                                         │
│  File: report.pdf                       │
│  Owner: alice_dev                       │
│  Sharing: [✓] Public to Org             │
└────────────┬────────────────────────────┘
             │
      HTTP POST /files/upload
             │
             ▼
┌─────────────────────────────────────────┐
│  Docling Server (Port 5000)             │
│  Status: ⏳ Optional (local compose)    │
│                                         │
│  Processing:                            │
│  • OCR (if scanned)                     │
│  • Layout detection                     │
│  • Table extraction                     │
│  • Heading hierarchy                    │
└────────────┬────────────────────────────┘
             │
      Structured JSON:
      {
        doc_items: [
          {type: "heading", text: "Q1 Results"},
          {type: "paragraph", text: "Revenue grew..."},
          {type: "table", rows: [...]}
        ]
      }
             │
             ▼
┌─────────────────────────────────────────┐
│  ingest_docling.py (Python Script)      │
│  Services: /services/open-brain/        │
│                                         │
│  1. Parse structure                     │
│  2. Chunk into segments                 │
│  3. Embed each chunk (1536-dim)         │
│  4. Insert into PostgreSQL              │
└────────────┬────────────────────────────┘
             │
      For each chunk:
      1. get_embedding(text)
         → [0.1, -0.2, 0.3, ...]
      
      2. INSERT INTO open_brain_chunks:
         document_id: "report.pdf"
         chunk_index: 0
         content: "Q1 Revenue Results"
         embedding: [0.1, -0.2, ...]
         org_id: "acme-corp"
         user_id: "alice_dev"
         is_public_to_org: true
             │
             ▼
┌─────────────────────────────────────────┐
│  PostgreSQL (port 5432)                 │
│                                         │
│  open_brain_chunks:                     │
│  ├─ id=42, document_id=report.pdf       │
│  ├─ chunk_index=0                       │
│  ├─ content="Q1 Revenue Results"        │
│  ├─ embedding=[0.1, -0.2, ...]          │
│  ├─ org_id="acme-corp"                  │
│  ├─ user_id="alice_dev"                 │
│  └─ is_public_to_org=true ✅            │
│                                         │
│  (100+ chunks stored, all indexed)      │
└────────────┬────────────────────────────┘
             │
      Now queryable via search_knowledge()
             │
             ▼
┌─────────────────────────────────────────┐
│  Any User in acme-corp can now:         │
│                                         │
│  1. Chat: "What was Q1 revenue?"        │
│  2. MCP search_knowledge()               │
│  3. Gets back: "Q1 Revenue Results..."  │
│     (because is_public_to_org=true)     │
│                                         │
│  Even Bob can now see Alice's report!   │
│  (because it's marked public_to_org)    │
│                                         │
│  Unless Alice sets:                     │
│  is_public_to_org=false → only Alice    │
└─────────────────────────────────────────┘
```

---

## Diagramm 4: Database Schema Visualization

```
┌──────────────────────────────────────────────────────────┐
│  PostgreSQL Database: open_brain                         │
├──────────────────────────────────────────────────────────┤
│                                                          │
│  TABLE: open_brain_chunks                               │
│  ┌────────────────────────────────────────────────────┐ │
│  │ Column          │ Type       │ Purpose             │ │
│  ├─────────────────┼────────────┼─────────────────────┤ │
│  │ id              │ SERIAL PK  │ Unique identifier   │ │
│  │ document_id     │ TEXT       │ Source document     │ │
│  │ chunk_index     │ INT        │ Position in doc     │ │
│  │ content         │ TEXT       │ Actual chunk text   │ │
│  │                 │            │                     │ │
│  │ embedding       │ vector(1536)│ Semantic vector    │ │
│  │ content_tsvector│ tsvector   │ BM25 keywords       │ │
│  │                 │            │ (generated)         │ │
│  │ org_id          │ TEXT       │ Multi-tenancy       │ │
│  │ user_id         │ TEXT       │ Data owner          │ │
│  │ is_public_to_org│ BOOLEAN    │ Sharing policy      │ │
│  │                 │            │                     │ │
│  │ metadata        │ JSONB      │ Extra data          │ │
│  │ created_at      │ TIMESTAMP  │ Created when        │ │
│  └────────────────────────────────────────────────────┘ │
│                                                          │
│  INDEXES:                                               │
│  ├─ HNSW(embedding)     → Fast vector search            │
│  ├─ GIN(content_tsvector) → Fast keyword search         │
│  ├─ (org_id)            → Fast org filtering            │
│  ├─ (user_id)           → Fast user filtering           │
│  └─ GIN(metadata)       → Fast metadata queries         │
│                                                          │
│  RLS POLICY:                                            │
│  ├─ WHERE org_id = $1                                   │
│  └─ AND (is_public_to_org = true OR user_id = $2)      │
│                                                          │
└──────────────────────────────────────────────────────────┘
```

---

## Diagramm 5: Request Sequence: User → DB

```
┌─────────────────────────────────────────────────────────┐
│  SEQUENCE DIAGRAM: User Input → Database Storage        │
└─────────────────────────────────────────────────────────┘

TIME  COMPONENT              ACTION
────  ─────────────────────  ───────────────────────────
T0    USER                   Writes "Was sind Prioritäten?"
      │
T1    OPENWEBUI              Receives chat message
      │                      Logs: user_id="alice_dev"
      │                      Logs: org_id="acme-corp"
      │
T2    LITELLM                Receives REST request
      │                      Routes: eco tier
      │                      Prepares tools injection
      │
T3    LLAMA-BOX              Receives inference request
      │                      Inference starts
      │                      Decision: use search_knowledge?
      │
T4    MCP OPENBRAIN          Tool call received
      │                      Embedding generation
      │                      (query → 1536-dim vector)
      │
T5    POSTGRESQL             RLS filter applied
      │                      WHERE org_id='acme-corp'
      │                      AND (is_public_to_org=TRUE
      │                           OR user_id='alice_dev')
      │
T6    POSTGRESQL             Vector search (HNSW)
      │                      embedding <-> query_vec
      │                      TOP 20 results
      │
T7    POSTGRESQL             Keyword search (GIN)
      │                      content_tsvector @@ keywords
      │                      TOP 20 results
      │
T8    MCP OPENBRAIN          RRF combines results
      │                      Ranks: (1/60+rank_semantic)
      │                            + (1/60+rank_keyword)
      │
T9    MCP OPENBRAIN          Formats response
      │                      Returns top 5 chunks
      │
T10   LLAMA-BOX              Continues inference
      │                      Uses tool result
      │                      Generates response
      │
T11   LITELLM                Forwards response
      │
T12   OPENWEBUI              Stores in conversation
      │                      DB entry created
      │
T13   USER                   Sees response on screen
```

---

## Diagramm 6: Multi-Tenancy RLS Visualization

```
┌─────────────────────────────────────────┐
│  ORGANIZATION: acme-corp                │
│  ├─ User: alice_dev                     │
│  ├─ User: bob_sales                     │
│  └─ User: charlie_exec                  │
└─────────────────────────────────────────┘
                  │
                  ▼
    ┌─────────────────────────────────┐
    │  open_brain_chunks TABLE        │
    ├─────────────────────────────────┤
    │ id │ content    │ user  │ public│
    ├────┼────────────┼───────┼───────┤
    │ 1  │ Org Wiki   │ sys   │ TRUE  │ ← All can see
    │ 2  │ Alice Dev  │ alice │ FALSE │ ← Alice only
    │ 3  │ Bob Sales  │ bob   │ FALSE │ ← Bob only
    │ 4  │ Company    │ sys   │ TRUE  │ ← All can see
    │    │ Guidelines │       │       │
    └────┴────────────┴───────┴───────┘
         │         │         │
         │         │         │
    ALICE→ │         │         │
    SEES:  │         │         │
            1,2,4 ✅ │         │
                     │         │
                  BOB→ │         │
                  SEES: │         │
                    1,3,4 ✅   │
                              │
                          CHARLIE→
                          SEES:
                          1,4 ✅
                          
ISOLATION GUARANTEED:
• Alice cannot see: Chunk 3 (Bob's data)
• Bob cannot see: Chunk 2 (Alice's data)
• Charlie cannot see: Chunk 2 OR 3
```

---

*Letzte Aktualisierung: 5. März 2026*
